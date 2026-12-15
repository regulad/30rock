package pipe

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"log/slog"
	"net"
	"os"
	"testing"
	"time"

	"github.com/Microsoft/go-winio"
)

// TestMain keeps what the package logs out of the tests' output, and shortens the wait between
// dials.
func TestMain(m *testing.M) {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	redialDelay = 50 * time.Millisecond
	os.Exit(m.Run())
}

func TestParse(t *testing.T) {
	for _, c := range []struct {
		line  string
		at    string
		slide time.Duration
	}{
		// srtrelay-sync-frontend's own examples (its internal/pipe's TestLine and TestSlideSuffix).
		{"2026-12-08 21:04:05.117Z-10s", "2026-12-08T21:04:05.117Z", -10 * time.Second},
		{"2026-12-12 05:04:48.942Z-2s", "2026-12-12T05:04:48.942Z", -2 * time.Second},
		{"2026-12-12 05:04:48.942Z-4.004s", "2026-12-12T05:04:48.942Z", -4004 * time.Millisecond},
		{"2026-12-12 05:04:48.942Z+2s", "2026-12-12T05:04:48.942Z", 2 * time.Second},
		{"2026-12-12 05:04:48.942Z", "2026-12-12T05:04:48.942Z", 0},
	} {
		at, slide, err := Parse(c.line)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.line, err)
			continue
		}
		if want, _ := time.Parse(time.RFC3339Nano, c.at); !at.Equal(want) || slide != c.slide {
			t.Errorf("Parse(%q) = %v, %v, want %v, %v", c.line, at, slide, want, c.slide)
		}
	}
	for _, line := range []string{"", "2026-12-12 05:04:48.942", "2026-12-12 05:04:48.942Z2s", "yesterday Z-2s"} {
		if _, _, err := Parse(line); err == nil {
			t.Errorf("Parse(%q) took it", line)
		}
	}
}

func TestSlideAt(t *testing.T) {
	r := &Reader{}
	if _, ok := r.SlideAt(time.Now()); ok {
		t.Error("a slide before any line")
	}
	for _, line := range []string{
		"2026-12-12 05:04:48.942Z-2s",
		"2026-12-12 05:04:48.959Z-2s",
		"not a line",
		"2026-12-12 05:10:00.000Z-4.5s",
		// The clock going back doesn't rewrite the history.
		"2026-12-12 05:09:00.000Z-1s",
		"2026-12-12 05:20:00.000Z",
	} {
		r.add(line)
	}
	if len(r.history) != 3 {
		t.Errorf("history %+v", r.history)
	}
	for _, c := range []struct {
		at    string
		slide time.Duration
	}{
		// Before the first line, the first line's slide.
		{"2026-12-12T05:00:00Z", -2 * time.Second},
		{"2026-12-12T05:04:48.942Z", -2 * time.Second},
		{"2026-12-12T05:09:59.999Z", -2 * time.Second},
		{"2026-12-12T05:10:00Z", -4500 * time.Millisecond},
		{"2026-12-12T05:19:00Z", -4500 * time.Millisecond},
		{"2026-12-12T05:20:00Z", 0},
		{"2026-12-13T00:00:00Z", 0},
	} {
		at, _ := time.Parse(time.RFC3339Nano, c.at)
		if slide, ok := r.SlideAt(at); !ok || slide != c.slide {
			t.Errorf("SlideAt(%s) = %v, %v, want %v", c.at, slide, ok, c.slide)
		}
	}
}

// testPath is a pipe name of the test's own, so that the test runs beside srtrelay-sync-frontend.
func testPath() string {
	b := make([]byte, 8)
	rand.Read(b)
	return Path + "-test-" + hex.EncodeToString(b)
}

// waitFor waits until the reader's status satisfies ok, or fails the test after a few seconds.
func waitFor(t *testing.T, r *Reader, what string, ok func(Status) bool) Status {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		s := r.Status()
		if ok(s) {
			return s
		}
		if time.Now().After(deadline) {
			t.Fatalf("never %s: %+v", what, s)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestReader(t *testing.T) {
	path := testPath()
	r := start(path)
	defer r.Stop()
	// No pipe yet.
	waitFor(t, r, "failed to dial", func(s Status) bool { return !s.Connected && s.Err != nil })

	ln, err := winio.ListenPipe(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	accept := func() net.Conn {
		t.Helper()
		conn, err := ln.Accept()
		if err != nil {
			t.Fatal(err)
		}
		return conn
	}
	conn := accept()
	conn.Write([]byte("2026-12-12 05:04:48.942Z-2s\n2026-12-12 05:04:48.959Z-2s\n"))
	s := waitFor(t, r, "read the second line", func(s Status) bool { return s.Line == "2026-12-12 05:04:48.959Z-2s" })
	if !s.Connected || s.At.IsZero() || time.Since(s.At) > 5*time.Second {
		t.Errorf("status %+v", s)
	}

	// The pipe closing disconnects the reader, which keeps the last line and dials again.
	conn.Close()
	waitFor(t, r, "disconnected", func(s Status) bool { return !s.Connected })
	conn = accept()
	defer conn.Close()
	waitFor(t, r, "connected again", func(s Status) bool { return s.Connected })
	if got := r.Status().Line; got != "2026-12-12 05:04:48.959Z-2s" {
		t.Errorf("the last line is %q after reconnecting", got)
	}

	// Stopping ends the connection while a read waits.
	stopped := make(chan struct{})
	go func() {
		r.Stop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("Stop didn't return")
	}
}
