package deadlock

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestMain keeps what the package logs out of the tests' output, and shortens the waits between
// streams.
func TestMain(m *testing.M) {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	retryWait, maxRetryWait = 10*time.Millisecond, 20*time.Millisecond
	os.Exit(m.Run())
}

func TestBroadcastURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/matches/154493121/live/url":
			if r.Header.Get("User-Agent") != "30rock/test" {
				t.Errorf("User-Agent %q", r.Header.Get("User-Agent"))
			}
			// Match 154493121's answer.
			w.Write([]byte(`{"broadcast_url":"http://dist1-ord1.steamcontent.com/tv/154493121_1254841229","lobby_id":102211077441349084}`))
		case "/v1/matches/1/live/url":
			w.Header().Set("Retry-After", "120")
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer server.Close()
	c := newClient(server.URL, "30rock/test")
	url, err := c.BroadcastURL(context.Background(), 154493121)
	if err != nil || url != "http://dist1-ord1.steamcontent.com/tv/154493121_1254841229" {
		t.Errorf("BroadcastURL = %q, %v", url, err)
	}
	_, err = c.BroadcastURL(context.Background(), 1)
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) || httpErr.Status != 429 || httpErr.RetryAfter != 2*time.Minute {
		t.Errorf("a 429: %v", err)
	}
	if _, err := c.BroadcastURL(context.Background(), 2); !errors.As(err, &httpErr) || httpErr.Status != 500 {
		t.Errorf("a 500: %v", err)
	}
	// An error without an answer doesn't name the match, as its URL would.
	server.Close()
	if _, err := c.BroadcastURL(context.Background(), 154493121); err == nil || strings.Contains(err.Error(), "154493121") {
		t.Errorf("no answer: %v", err)
	}
}

func gzipped(t *testing.T, s string) []byte {
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	w.Write([]byte(s))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// A /sync answer of match 154493121's.
const syncBody = `{"tick":1285,"endtick":1381,"maxtick":2053,"rtdelay":21.22,"rcvage":0.232,"fragment":1,` +
	`"signup_fragment":0,"tps":32,"keyframe_interval":3,"map":"start","protocol":5}`

func TestSync(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tv/encoded/sync":
			w.Header().Set("Content-Encoding", "gzip")
			w.Write(gzipped(t, syncBody))
		case "/tv/raw/sync":
			// gzip that the answer doesn't say is.
			w.Write(gzipped(t, syncBody))
		case "/tv/ready/sync":
			w.Write([]byte(syncBody))
		case "/tv/early/sync":
			w.WriteHeader(http.StatusMethodNotAllowed)
			w.Write([]byte(`{"statusCode":405,"message":"Broadcast not ready"}`))
		default:
			// The relay's 404 says gzip over a body that isn't.
			w.Header().Set("Content-Encoding", "gzip")
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte("not gzip, not gzip, not gzip, not gzip, not gzip!"))
		}
	}))
	defer server.Close()
	c := newClient(server.URL, "30rock/test")
	for _, b := range []string{"encoded", "raw", "ready"} {
		before := time.Now()
		s, received, err := c.Sync(context.Background(), server.URL+"/tv/"+b)
		if err != nil || s.MaxTick != 2053 || s.RcvAge != 0.232 || s.TPS != 32 || s.Fragment != 1 || s.KeyframeInterval != 3 {
			t.Errorf("Sync of %s = %+v, %v", b, s, err)
		}
		if received.Before(before) || time.Since(received) > time.Minute {
			t.Errorf("Sync of %s arrived at %v", b, received)
		}
	}
	for _, b := range []string{"early", "gone"} {
		if _, _, err := c.Sync(context.Background(), server.URL+"/tv/"+b); !errors.Is(err, ErrNotReady) {
			t.Errorf("Sync of %s: %v", b, err)
		}
	}
}

// liveQuery serves the live query, giving each stream the events that streams gives it in turn,
// and the last one again once they run out.
type liveQuery struct {
	t       *testing.T
	streams []string
	opened  atomic.Int32
}

func (q *liveQuery) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/v1/matches/demo/live/query" {
		http.NotFound(w, r)
		return
	}
	if r.URL.Query().Get("match_id") != "" || r.URL.Query().Get("broadcast_url") != "http://relay/tv/1" ||
		r.URL.Query().Get("query") != "SELECT tick FROM CCitadelGameRulesProxy" {
		q.t.Errorf("the query %q", r.URL.RawQuery)
	}
	if r.Header.Get("Accept") != "text/event-stream" {
		q.t.Errorf("Accept %q", r.Header.Get("Accept"))
	}
	i := int(q.opened.Add(1)) - 1
	w.Header().Set("Content-Type", "text/event-stream")
	io.WriteString(w, q.streams[min(i, len(q.streams)-1)])
}

func TestQuery(t *testing.T) {
	for _, c := range []struct {
		stream string
		rows   []string
		err    error
	}{
		// A status event as the relay spins up, a ping comment, rows of both kinds, then the end.
		{"event: status\ndata: {\"message\":\"waiting for the broadcast\"}\n\n: ping\n\n" +
			"event: message\ndata: {\"tick\":1285}\n\ndata: {\"tick\":1344}\n\nevent: end\ndata: \n\n",
			[]string{`{"tick":1285}`, `{"tick":1344}`}, ErrEnded},
		// A stream that closes.
		{"data: {\"tick\":1}\n\n", []string{`{"tick":1}`}, nil},
		// An error event, and a row that a blank line never ends, which isn't given.
		{"event: error\ndata: {\"status\":409}\n\ndata: {\"tick\":2}\n", nil, &StreamError{`{"status":409}`}},
	} {
		server := httptest.NewServer(&liveQuery{t: t, streams: []string{c.stream}})
		client := newClient(server.URL, "30rock/test")
		var rows []string
		err := client.Query(context.Background(), "http://relay/tv/1", "SELECT tick FROM CCitadelGameRulesProxy",
			func(b []byte) { rows = append(rows, string(b)) })
		server.Close()
		if fmt.Sprint(rows) != fmt.Sprint(c.rows) || fmt.Sprint(err) != fmt.Sprint(c.err) {
			t.Errorf("Query of %q gave %q, %v; want %q, %v", c.stream, rows, err, c.rows, c.err)
		}
	}
}

func TestQueryStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()
	err := newClient(server.URL, "30rock/test").Query(context.Background(), "http://relay/tv/1", "SELECT 1", func([]byte) {})
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) || httpErr.Status != http.StatusBadGateway {
		t.Errorf("a 502: %v", err)
	}
}

func TestFollow(t *testing.T) {
	q := &liveQuery{t: t, streams: []string{
		"data: {\"tick\":1}\n\ndata: {\"tick\":2}\n\n",
		"event: error\ndata: failed\n\n",
		"data: {\"tick\":2}\n\ndata: {\"tick\":3}\n\nevent: end\ndata: \n\n",
	}}
	server := httptest.NewServer(q)
	defer server.Close()
	var mu sync.Mutex
	var rows []string
	var stream Stream
	newClient(server.URL, "30rock/test").Follow(context.Background(), "http://relay/tv/1",
		"SELECT tick FROM CCitadelGameRulesProxy", "rules", func(b []byte) {
			mu.Lock()
			rows = append(rows, string(b))
			mu.Unlock()
		}, &stream)
	// The rows repeat across streams: telling them apart is the caller's.
	if got := strings.Join(rows, " "); got != `{"tick":1} {"tick":2} {"tick":2} {"tick":3}` {
		t.Errorf("rows %s", got)
	}
	s := stream.Status()
	if s.Open || !s.Ended || s.Opens != 3 || s.Rows != 4 || !errors.Is(s.Err, ErrEnded) {
		t.Errorf("status %+v", s)
	}
}

func TestFollowStops(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte("data: {\"tick\":1}\n\n"))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	var stream Stream
	done := make(chan struct{})
	go func() {
		defer close(done)
		newClient(server.URL, "30rock/test").Follow(ctx, "http://relay/tv/1", "SELECT 1", "test", func([]byte) { cancel() }, &stream)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Follow didn't stop")
	}
	if s := stream.Status(); s.Open || s.Ended || s.Opens != 1 {
		t.Errorf("status %+v", s)
	}
}
