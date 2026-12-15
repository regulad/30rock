// Package deadlock reads a Deadlock match's broadcast: deadlock-api.com's live query over it,
// and Valve's relay's /sync, which gives the relay's clock (AGENTS.md, "Deadlock's match state").
// Every route it calls is free (AGENTS.md, "30rock uses only free routes").
package deadlock

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// API is deadlock-api.com's API.
const API = "https://api.deadlock-api.com"

// requestTimeout is how long a request that isn't a stream waits for its answer: spectating a
// match, which live/url does, can take a while.
const requestTimeout = 60 * time.Second

// headerTimeout is how long a live query waits for its answer's headers, after which its
// events come as the broadcast is parsed.
const headerTimeout = 60 * time.Second

// Client asks deadlock-api.com and Valve's relay.
type Client struct {
	api       string
	userAgent string
	// http has a timeout, and stream, for the live query's streams, has none.
	http, stream *http.Client
}

// New is a client of deadlock-api.com that names itself userAgent.
func New(userAgent string) *Client {
	return newClient(API, userAgent)
}

func newClient(api, userAgent string) *Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = headerTimeout
	return &Client{
		api:       api,
		userAgent: userAgent,
		http:      &http.Client{Timeout: requestTimeout, Transport: transport},
		stream:    &http.Client{Transport: transport},
	}
}

// HTTPError is an answer with a status other than 200.
type HTTPError struct {
	Status int
	// RetryAfter is what its Retry-After header asked the client to wait, or 0.
	RetryAfter time.Duration
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("answered %d %s", e.Status, http.StatusText(e.Status))
}

// checkStatus is an HTTPError for an answer other than 200, which it closes, or nil.
func checkStatus(resp *http.Response) error {
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	// The body isn't read: the relay's 404 says Content-Encoding: gzip over a body that isn't
	// gzip (AGENTS.md, "Valve's relay").
	resp.Body.Close()
	e := &HTTPError{Status: resp.StatusCode}
	if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
		e.RetryAfter = time.Duration(s) * time.Second
	}
	return e
}

func (c *Client) get(ctx context.Context, client *http.Client, address, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", accept)
	resp, err := client.Do(req)
	if err != nil {
		// Without its URL, which names the match, so that the log doesn't (AGENTS.md,
		// "Diagnostics").
		var e *url.Error
		if errors.As(err, &e) {
			err = fmt.Errorf("%s: %w", e.Op, e.Err)
		}
		return nil, err
	}
	return resp, checkStatus(resp)
}

// BroadcastURL is the match's broadcast's URL, from live/url, which spectates the match: a call
// counts toward live/url's limits unless deadlock-api.com spectated the match in the past hour
// (AGENTS.md, "The broadcast, raw"). So 30rock calls it once a match, and gives every live query
// the URL rather than the match's ID.
func (c *Client) BroadcastURL(ctx context.Context, match uint64) (string, error) {
	resp, err := c.get(ctx, c.http, fmt.Sprintf("%s/v1/matches/%d/live/url", c.api, match), "application/json")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var body struct {
		BroadcastURL string `json:"broadcast_url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", err
	}
	if body.BroadcastURL == "" {
		return "", errors.New("live/url gave no broadcast URL")
	}
	return strings.TrimRight(body.BroadcastURL, "/"), nil
}

// Sync is what the relay's /sync says of the broadcast (AGENTS.md, "Valve's relay"): the newest
// tick it has, maxtick, which it received rcvage seconds before it answered, and the server's
// ticks a second.
type Sync struct {
	Tick             int64   `json:"tick"`
	MaxTick          int64   `json:"maxtick"`
	RcvAge           float64 `json:"rcvage"`
	RTDelay          float64 `json:"rtdelay"`
	Fragment         int64   `json:"fragment"`
	TPS              float64 `json:"tps"`
	KeyframeInterval float64 `json:"keyframe_interval"`
}

// ErrNotReady is the relay's answer to /sync before the broadcast is ready, 40 to 50 s after the
// match was first spectated, and after it's gone: a status other than 200.
var ErrNotReady = errors.New("the broadcast isn't ready")

// Sync asks the relay's /sync, and gives its answer with when it arrived.
func (c *Client) Sync(ctx context.Context, broadcast string) (Sync, time.Time, error) {
	resp, err := c.get(ctx, c.http, broadcast+"/sync", "application/json")
	var status *HTTPError
	if errors.As(err, &status) {
		return Sync{}, time.Time{}, ErrNotReady
	} else if err != nil {
		return Sync{}, time.Time{}, err
	}
	b, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	received := time.Now()
	if err != nil {
		return Sync{}, time.Time{}, err
	}
	if b, err = inflate(b); err != nil {
		return Sync{}, time.Time{}, err
	}
	var s Sync
	if err := json.Unmarshal(b, &s); err != nil {
		return Sync{}, time.Time{}, err
	}
	if s.TPS <= 0 {
		return Sync{}, time.Time{}, errors.New("/sync gave no tps")
	}
	return s, received, nil
}

// inflate inflates b where it's gzip: the relay's bodies are (AGENTS.md, "Valve's relay"), which
// Go's transport inflates itself where the answer says Content-Encoding: gzip.
func inflate(b []byte) ([]byte, error) {
	if len(b) < 2 || b[0] != 0x1f || b[1] != 0x8b {
		return b, nil
	}
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}
