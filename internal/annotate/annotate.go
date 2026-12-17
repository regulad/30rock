// Package annotate follows a Deadlock match's broadcast and fills in the operator's own events in
// vMix's Replay with what the match did between each one's in and out points (AGENTS.md,
// "Annotating Replay").
//
// It spectates the match once, for its broadcast's URL; asks the relay's /sync for its clock;
// runs the live queries that match names over the broadcast; and every passInterval reads
// Replay's events and writes the text of angle 1 of each one the broadcast's rows cover, and
// Pending into each they may yet, where Replay shows other text. Recomputing it at every pass
// takes in rows that came late. It leaves the events' marks and Replay's position alone, and the
// events Replay had when it first read them, but those that read Pending: an event's in and out
// points have no date, so an event of an earlier day's at the same time of day would otherwise
// take this match's text.
package annotate

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/regulad/30rock/internal/deadlock"
	"github.com/regulad/30rock/internal/diagnostics"
	"github.com/regulad/30rock/internal/match"
)

// The intervals of the annotator's work: reading Replay's events and writing their texts, asking
// the relay's /sync, and spectating the match again after a failure, which waits longer each
// time up to maxSpectateWait, since spectating counts toward live/url's 6 an hour.
const (
	passInterval    = 2 * time.Second
	syncInterval    = 5 * time.Second
	spectateWait    = time.Minute
	maxSpectateWait = 5 * time.Minute
)

// troubleAfter is how long a query's stream may stay closed before the annotator says it's in
// trouble: a stream closes now and then, and opens again within seconds.
const troubleAfter = time.Minute

// Slides gives the clock slide in effect at a time: srtrelay-sync-frontend's pipe's reader.
type Slides interface {
	SlideAt(t time.Time) (time.Duration, bool)
}

// Stage is how far the annotator has come.
type Stage int

const (
	// Spectating asks live/url for the broadcast's URL.
	Spectating Stage = iota
	// Waiting waits for the relay's /sync to answer, 40 to 50 s after the match was first
	// spectated.
	Waiting
	// Following reads the broadcast's rows, and annotates.
	Following
	// Ended has read the broadcast to its end, and still annotates what its rows cover.
	Ended
)

// Status is how the annotator is doing.
type Status struct {
	Stage Stage
	// SpectateErr is why spectating last failed, while Spectating.
	SpectateErr error
	// Lagging is whether a query's stream has been closed for over troubleAfter.
	Lagging bool
	// ReplayErr is why reading Replay's events last failed, or nil.
	ReplayErr error
	// Annotated is how many of Replay's events the last pass found the rows cover.
	Annotated int
	// WriteErr is why vMix's API refused the last write of an angle's text, or nil.
	WriteErr error
	// Stuck is how many angles the last pass left be, whose text Replay didn't take after
	// maxTries writes.
	Stuck int
}

// queries are the live queries the annotator runs, and the rows each gives to the match.
var queries = []struct {
	what, sql string
	add       func(*match.Match, []byte) error
}{
	{"controllers", match.ControllersQuery, (*match.Match).AddController},
	{"rules", match.RulesQuery, (*match.Match).AddRules},
	{"bosses", match.BossesQuery, (*match.Match).AddBoss},
}

// Annotator follows a match.
type Annotator struct {
	matchID uint64
	client  *deadlock.Client
	slides  Slides
	replay  Replay
	m       *match.Match
	cancel  context.CancelFunc
	group   sync.WaitGroup
	streams []*deadlock.Stream

	mu     sync.Mutex
	status Status
	usage  usage
	// broadcast is the broadcast's URL, once spectating gave it.
	broadcast string
	// tries is what the annotator wrote to each angle that Replay didn't show at the last pass.
	tries map[angleKey]tries

	// existing is the events Replay had at the first pass that read them, but those that read
	// Pending, nil until then, which the annotator leaves alone. Only pass touches it.
	existing map[eventKey]bool
}

// eventKey is an event, by its ID and marks, which tell a new event that takes a deleted one's ID
// apart from it.
type eventKey struct {
	id      int
	in, out string
}

// angleKey is an angle of an event.
type angleKey struct {
	eventKey
	angle int
}

// Start starts following the match, whose broadcast's URL is broadcast where it's known already,
// and otherwise empty, which has the annotator spectate the match for it.
func Start(matchID uint64, broadcast string, client *deadlock.Client, slides Slides) *Annotator {
	ctx, cancel := context.WithCancel(context.Background())
	a := newAnnotator(matchID, broadcast, client, slides, vmixReplay{})
	a.cancel = cancel
	a.goTask("following the match's broadcast", func() { a.follow(ctx) })
	a.goTask("annotating Replay's events", func() { a.annotate(ctx) })
	return a
}

func newAnnotator(matchID uint64, broadcast string, client *deadlock.Client, slides Slides, replay Replay) *Annotator {
	a := &Annotator{
		matchID: matchID, client: client, slides: slides, replay: replay, m: match.New(),
		broadcast: broadcast, tries: map[angleKey]tries{}, usage: usage{annotated: map[int]bool{}},
	}
	for range queries {
		a.streams = append(a.streams, &deadlock.Stream{})
	}
	return a
}

// goTask runs f in a goroutine that Stop waits for, which stops only itself if it panics.
func (a *Annotator) goTask(task string, f func()) {
	a.group.Go(func() {
		defer diagnostics.Recover(task, func() {
			a.mu.Lock()
			a.usage.panicked = true
			a.mu.Unlock()
		})
		f()
	})
}

// Stop stops following the match, and returns once the annotator has stopped, with what it
// counted.
func (a *Annotator) Stop() Usage {
	a.cancel()
	a.group.Wait()
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.usageLocked()
}

// Match is the ID of the match the annotator follows.
func (a *Annotator) Match() uint64 { return a.matchID }

// Broadcast is the broadcast's URL, empty until spectating gave it.
func (a *Annotator) Broadcast() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.broadcast
}

// Status is how the annotator is doing.
func (a *Annotator) Status() Status {
	a.mu.Lock()
	s := a.status
	a.mu.Unlock()
	if s.Stage == Following {
		for _, stream := range a.streams {
			if st := stream.Status(); !st.Open && !st.Ended && time.Since(st.Since) > troubleAfter {
				s.Lagging = true
			}
		}
	}
	return s
}

func (a *Annotator) setStage(stage Stage) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.status.Stage = stage
}

// sleep waits for d, and reports whether ctx is still live.
func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// follow spectates the match where its broadcast's URL isn't known, then asks the relay's /sync
// every syncInterval, and once it answers, runs the queries.
func (a *Annotator) follow(ctx context.Context) {
	broadcast := a.Broadcast()
	for wait := spectateWait; broadcast == ""; wait = min(2*wait, maxSpectateWait) {
		url, err := a.client.BroadcastURL(ctx, a.matchID)
		if ctx.Err() != nil {
			return
		}
		a.mu.Lock()
		if err == nil {
			a.broadcast, broadcast = url, url
			a.status.SpectateErr = nil
		} else {
			a.status.SpectateErr = err
			a.usage.spectateFailures++
		}
		a.mu.Unlock()
		if err != nil {
			var httpErr *deadlock.HTTPError
			pause := wait
			if errors.As(err, &httpErr) && httpErr.RetryAfter > pause {
				pause = httpErr.RetryAfter
			}
			slog.Warn("spectating the match failed", "wait", pause, "error", err)
			if !sleep(ctx, pause) {
				return
			}
		}
	}
	slog.Info("spectated the match")
	a.setStage(Waiting)
	ready := false
	for {
		s, received, err := a.client.Sync(ctx, broadcast)
		if ctx.Err() != nil {
			return
		}
		switch {
		case err == nil:
			a.m.AddSync(received, s.MaxTick, s.RcvAge, s.TPS)
			a.mu.Lock()
			a.usage.syncs++
			a.usage.tps = s.TPS
			a.mu.Unlock()
			if !ready {
				ready = true
				slog.Info("the broadcast is ready", "tps", s.TPS, "rtdelay", s.RTDelay)
				a.setStage(Following)
				a.runQueries(ctx, broadcast)
			}
		case errors.Is(err, deadlock.ErrNotReady):
		default:
			slog.Warn("asking the relay's /sync failed", "error", err)
		}
		if !sleep(ctx, syncInterval) {
			return
		}
	}
}

// runQueries runs each query in a goroutine of its own, which marks the broadcast's end.
func (a *Annotator) runQueries(ctx context.Context, broadcast string) {
	for i, q := range queries {
		stream := a.streams[i]
		a.goTask("following the match's live query", func() {
			var failed bool
			a.client.Follow(ctx, broadcast, q.sql, q.what, func(b []byte) {
				if err := q.add(a.m, b); err != nil && !failed {
					failed = true
					slog.Error("a row of the live query didn't parse", "query", q.what, "error", err)
				}
			}, stream)
			if stream.Status().Ended {
				a.mu.Lock()
				if a.status.Stage == Following {
					a.status.Stage = Ended
					slog.Info("the broadcast ended")
				}
				a.mu.Unlock()
			}
		})
	}
}

// annotate annotates Replay's events every passInterval.
func (a *Annotator) annotate(ctx context.Context) {
	ticker := time.NewTicker(passInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		a.pass(ctx)
	}
}
