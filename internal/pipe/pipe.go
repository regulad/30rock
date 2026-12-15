// Package pipe reads srtrelay-sync-frontend's named pipe, \\.\pipe\srtrelay-sync-frontend, which
// writes a line about every frame: this computer's time as it writes the line, as ChronoTV's
// status bar writes it, with the clock slide after its Z, as 2026-12-12 05:04:48.942Z-2s, which
// reads as that time less 2 s: the frames it's handing vMix then were rendered 2 s before
// (srtrelay-sync-frontend's AGENTS.md, "What else it feeds", and its internal/pipe, which writes
// the lines). The reader keeps the slide's history, so that a frame Replay recorded is put to the
// slide in effect as it came.
package pipe

import (
	"bufio"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Microsoft/go-winio"
	"github.com/regulad/30rock/internal/diagnostics"
)

// Path is the pipe's name.
const Path = `\\.\pipe\srtrelay-sync-frontend`

// dialTimeout is how long a dial waits for the pipe, while srtrelay-sync-frontend is busy with
// its other clients.
const dialTimeout = time.Second

// redialDelay is how long the reader waits before dialing again, after a dial failed or the pipe
// closed. The tests shorten it.
var redialDelay = 2 * time.Second

// maxHistory is how many changes of the slide the reader keeps.
const maxHistory = 1000

// timeLayout is the time's layout in a line, srtrelay-sync-frontend's timeLayout, which is
// ChronoTV's DEFAULT_FORMAT, %Y-%m-%d %H:%M:%S.%3NZ.
const timeLayout = "2006-01-02 15:04:05.000Z"

// Parse reads a line, without its line feed: the time it gives, and its clock slide, which is 0
// where it gives none. The frames were rendered at the time plus the slide.
func Parse(line string) (at time.Time, slide time.Duration, err error) {
	z := strings.IndexByte(line, 'Z')
	if z < 0 {
		return time.Time{}, 0, fmt.Errorf("no Z in %q", line)
	}
	at, err = time.Parse(timeLayout, line[:z+1])
	if err != nil {
		return time.Time{}, 0, err
	}
	if suffix := line[z+1:]; suffix != "" {
		if suffix[0] != '-' && suffix[0] != '+' {
			return time.Time{}, 0, fmt.Errorf("the clock slide %q has no sign", suffix)
		}
		if slide, err = time.ParseDuration(suffix); err != nil {
			return time.Time{}, 0, err
		}
	}
	return at, slide, nil
}

// Status is what the reader has read.
type Status struct {
	// Connected is whether the reader is connected to the pipe.
	Connected bool
	// Line is the latest line read, without its line feed, and At when it came, both zero
	// until a line has come.
	Line string
	At   time.Time
	// Err is why the last dial failed, or the connection ended, while not connected.
	Err error
}

// change is the slide in effect from a line's time on.
type change struct {
	from  time.Time
	slide time.Duration
}

// Reader reads the pipe, dialing it again whenever it can't or the pipe closes, until it's
// stopped.
type Reader struct {
	path string
	stop chan struct{}
	done chan struct{}

	mu      sync.Mutex
	conn    net.Conn
	status  Status
	history []change
	// unparsed is whether a line that didn't parse has been logged.
	unparsed bool
}

// Start starts reading the pipe.
func Start() *Reader {
	return start(Path)
}

func start(path string) *Reader {
	r := &Reader{path: path, stop: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(r.done)
		defer diagnostics.Recover("reading srtrelay-sync-frontend's named pipe", nil)
		r.run()
	}()
	return r
}

// Status is what the reader has read.
func (r *Reader) Status() Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.status
}

// SlideAt is the clock slide in effect at t: that of the latest line at or before it, or of the
// first line where t is before every line the reader kept, since srtrelay-sync-frontend's slide
// changes only as its operator changes it. It's false until a line has come.
func (r *Reader) SlideAt(t time.Time) (time.Duration, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.history) == 0 {
		return 0, false
	}
	i := sort.Search(len(r.history), func(i int) bool { return r.history[i].from.After(t) })
	return r.history[max(i-1, 0)].slide, true
}

// Stop stops reading the pipe, and returns once the reader has stopped.
func (r *Reader) Stop() {
	r.mu.Lock()
	select {
	case <-r.stop:
	default:
		close(r.stop)
	}
	if r.conn != nil {
		r.conn.Close()
	}
	r.mu.Unlock()
	<-r.done
}

func (r *Reader) run() {
	for {
		timeout := dialTimeout
		conn, err := winio.DialPipe(r.path, &timeout)
		if err == nil {
			err = r.read(conn)
		}
		r.mu.Lock()
		r.conn = nil
		r.status.Connected, r.status.Err = false, err
		r.mu.Unlock()
		select {
		case <-r.stop:
			return
		case <-time.After(redialDelay):
		}
	}
}

// errStopped is why a connection ended that the reader was stopped during.
var errStopped = errors.New("stopped")

// read reads lines from conn until the connection ends, and returns why it did.
func (r *Reader) read(conn net.Conn) error {
	r.mu.Lock()
	select {
	case <-r.stop:
		r.mu.Unlock()
		conn.Close()
		return errStopped
	default:
	}
	r.conn = conn
	r.status.Connected, r.status.Err = true, nil
	r.mu.Unlock()
	defer conn.Close()
	scanner := bufio.NewScanner(conn)
	for scanner.Scan() {
		r.add(scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return errors.New("srtrelay-sync-frontend closed the pipe")
}

// add takes a line, keeping its slide where it differs from the last.
func (r *Reader) add(line string) {
	at, slide, err := Parse(line)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.status.Line, r.status.At = line, time.Now()
	if err != nil {
		if !r.unparsed {
			r.unparsed = true
			slog.Warn("a line of srtrelay-sync-frontend's named pipe didn't parse", "error", err)
		}
		return
	}
	if n := len(r.history); n > 0 && (r.history[n-1].slide == slide || !at.After(r.history[n-1].from)) {
		return
	}
	if len(r.history) == maxHistory {
		r.history = slices.Delete(r.history, 0, 1)
	}
	r.history = append(r.history, change{at, slide})
}
