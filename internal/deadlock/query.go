package deadlock

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tmaxmax/go-sse"
)

// ErrEnded is the broadcast's end, which a live query's end event marks.
var ErrEnded = errors.New("the broadcast ended")

// StreamError is a live query's error event, such as the 409 that ends a client's oldest stream
// once it opens one past its limit (AGENTS.md, "The broadcast, parsed").
type StreamError struct{ Data string }

func (e *StreamError) Error() string { return "the live query failed: " + e.Data }

// errIdle is why a stream that gave nothing for idleTimeout was closed.
var errIdle = errors.New("the live query gave nothing for too long")

// idleTimeout is how long a stream may give nothing, not even a ping comment, before it's closed
// and opened again: a query that gave no rows still gave a `: ping` comment within 100 s
// (AGENTS.md, "The broadcast, parsed").
const idleTimeout = 3 * time.Minute

// Query runs sql over the broadcast at broadcast, once, giving each row to row as its stream
// gives it, a JSON object, until the stream closes, which gives nil, it fails, the broadcast ends,
// which gives ErrEnded, or ctx is done. The query is given the broadcast's URL, never the match's
// ID, so it spectates nothing (AGENTS.md, "The broadcast, parsed").
func (c *Client) Query(ctx context.Context, broadcast, sql string, row func([]byte)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	query := url.Values{"query": {sql}, "broadcast_url": {broadcast}}
	resp, err := c.get(ctx, c.stream, c.api+"/v1/matches/demo/live/query?"+query.Encode(), "text/event-stream")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body := &idleReader{r: resp.Body}
	body.timer = time.AfterFunc(idleTimeout, func() {
		body.idle.Store(true)
		cancel()
	})
	defer body.timer.Stop()
	for e, err := range sse.Read(body, nil) {
		if err != nil {
			if body.idle.Load() {
				return errIdle
			}
			return err
		}
		switch e.Type {
		// go-sse leaves the type of an event that names none blank.
		case "", "message":
			row([]byte(e.Data))
		case "end":
			return ErrEnded
		case "error":
			return &StreamError{Data: e.Data}
		}
		// A status event says how the relay's spinning up goes.
	}
	if body.idle.Load() {
		return errIdle
	}
	return ctx.Err()
}

// idleReader reads r, putting timer off by idleTimeout at each read that gives anything.
type idleReader struct {
	r     io.Reader
	timer *time.Timer
	idle  atomic.Bool
}

func (r *idleReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	if n > 0 {
		r.timer.Reset(idleTimeout)
	}
	return n, err
}

// Stream is how a query that Follow runs is doing.
type Stream struct {
	mu sync.Mutex
	s  StreamStatus
}

// StreamStatus is how a query that Follow runs is doing.
type StreamStatus struct {
	// Open is whether a stream is open, Since when it last opened or closed, and Opens how many
	// streams have opened.
	Open  bool
	Since time.Time
	Opens int
	// Rows is how many rows the streams gave, repeats included.
	Rows int64
	// Err is why the last stream ended, while none is open.
	Err error
	// Ended is whether the broadcast ended.
	Ended bool
}

// Status is how the query is doing.
func (s *Stream) Status() StreamStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.s
}

func (s *Stream) update(f func(*StreamStatus)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(&s.s)
}

// The waits before a query opens again, as test/measure/record-live.ps1's: at once, nearly, after
// a stream that lasted, since a new one starts 8 fragments behind the live edge and so loses no
// row (AGENTS.md, "The broadcast, parsed"); and longer after each one that didn't, up to
// maxRetryWait, which keeps 30rock's three queries under the 20 starts a minute an IP gets.
var (
	retryWait    = 2 * time.Second
	maxRetryWait = 30 * time.Second
	lasted       = 30 * time.Second
)

// Follow runs the query as Query does, opening it again each time its stream closes or fails,
// until the broadcast ends or ctx is done, and keeps status up to date. what names the query in
// the log. A stream opened again gives some rows again, which row is left to tell apart.
func (c *Client) Follow(ctx context.Context, broadcast, sql, what string, row func([]byte), status *Stream) {
	wait := retryWait
	for {
		opened := time.Now()
		status.update(func(s *StreamStatus) { s.Open, s.Since, s.Err = true, opened, nil; s.Opens++ })
		var rows int64
		err := c.Query(ctx, broadcast, sql, func(b []byte) {
			rows++
			row(b)
		})
		closed := time.Now()
		status.update(func(s *StreamStatus) {
			s.Open, s.Since, s.Err, s.Ended = false, closed, err, errors.Is(err, ErrEnded)
			s.Rows += rows
		})
		if errors.Is(err, ErrEnded) || ctx.Err() != nil {
			return
		}
		if closed.Sub(opened) >= lasted {
			wait = retryWait
		}
		pause := wait
		var httpErr *HTTPError
		if errors.As(err, &httpErr) && httpErr.RetryAfter > pause {
			pause = httpErr.RetryAfter
		}
		slog.Info("the live query's stream closed", "query", what, "rows", rows,
			"lasted", closed.Sub(opened).Round(time.Second), "wait", pause, "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}
		wait = min(2*wait, maxRetryWait)
	}
}
