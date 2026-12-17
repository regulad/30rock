package annotate

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/regulad/30rock/internal/match"
	"github.com/regulad/30rock/internal/vmix"
)

// angle is the one angle 30rock writes, as Parker decided: angle 1, with the annotation's three
// texts in it (AGENTS.md, "Annotating Replay").
const angle = 1

// separator is what goes between the annotation's texts, as Parker decided.
const separator = ";"

// Pending is what angle 1 of an event reads while the annotator waits for the broadcast's rows to
// cover it, as Parker decided, so that the operator doesn't tag an event that 30rock will write
// over. An event that reads it is 30rock's, which an annotator takes up though Replay had it at
// its first pass (AGENTS.md, "Annotating Replay").
const Pending = "PENDING"

// unset is the text of an angle that was never set, which the annotator writes in place of
// Pending where it won't annotate the event after all.
const unset = "-"

// releaseTimeout is how long Release waits on vMix's API.
const releaseTimeout = 5 * time.Second

// maxTries is how many times the annotator writes an angle's text that Replay doesn't then show,
// before it leaves the angle be: vMix answers 200 whether or not the text took, so reading the
// events back is the only check.
const maxTries = 3

// Replay is vMix's Replay, as the annotator reads and writes its events: vmix's functions, which
// the tests stand in for.
type Replay interface {
	Events(ctx context.Context) ([]vmix.Event, error)
	Now(ctx context.Context) (time.Time, error)
	SetEventText(ctx context.Context, id, angle int, text string) error
}

type vmixReplay struct{}

func (vmixReplay) Events(ctx context.Context) ([]vmix.Event, error) { return vmix.Events(ctx) }
func (vmixReplay) Now(ctx context.Context) (time.Time, error)       { return vmix.Now(ctx) }
func (vmixReplay) SetEventText(ctx context.Context, id, angle int, text string) error {
	return vmix.SetEventText(ctx, id, angle, text)
}

// errNoSlide is why an event isn't annotated before srtrelay-sync-frontend's pipe has given a
// slide, and errNoSync why it isn't before the relay's /sync has answered.
var (
	errNoSlide = errors.New("srtrelay-sync-frontend's pipe hasn't given a clock slide")
	errNoSync  = errors.New("the relay's /sync hasn't answered")
)

// firstEvent is logged once a run, as the annotator first leaves event 0 unannotated: vMix
// 30.0.0.38's ReplaySetEventTextCameraByID changes nothing given its ID.
var firstEvent sync.Once

// vmixLatency is how long after srtrelay-sync-frontend hands vMix a frame Replay records it: a
// fixed 150 ms for its SRT input's buffering, as Parker decided (AGENTS.md, "Annotating Replay").
const vmixLatency = 150 * time.Millisecond

// renderedAt is when the frames Replay recorded at the time of day tod, on or before ref, were
// rendered: when srtrelay-sync-frontend handed them to vMix, vmixLatency before, plus the clock
// slide in effect then, which is negative.
func renderedAt(tod string, ref time.Time, slides Slides) (time.Time, error) {
	at, err := vmix.At(tod, ref)
	if err != nil {
		return time.Time{}, err
	}
	handed := at.Add(-vmixLatency)
	slide, ok := slides.SlideAt(handed)
	if !ok {
		return time.Time{}, errNoSlide
	}
	return handed.Add(slide), nil
}

// span is the ticks an event's in and out points show, now being Replay's last frame.
func span(m *match.Match, e vmix.Event, now time.Time, slides Slides) (from, to int64, err error) {
	// The out point first, then the in point on or before it, for an event that spans midnight.
	out, err := vmix.At(e.Out, now)
	if err != nil {
		return 0, 0, err
	}
	renderedOut, err := renderedAt(e.Out, now, slides)
	if err != nil {
		return 0, 0, err
	}
	renderedIn, err := renderedAt(e.In, out, slides)
	if err != nil {
		return 0, 0, err
	}
	var ok bool
	if from, ok = m.TickAt(renderedIn); !ok {
		return 0, 0, errNoSync
	}
	to, _ = m.TickAt(renderedOut)
	return from, to, nil
}

// texts are the annotation's three texts, which go into angle 1 in order, or an error where the
// broadcast's rows don't cover the event, which match.IsOutside tells.
func texts(m *match.Match, e vmix.Event, now time.Time, slides Slides) ([3]string, error) {
	from, to, err := span(m, e, now, slides)
	if err != nil {
		return [3]string{}, err
	}
	a, err := m.Annotate(from, to)
	if err != nil {
		return [3]string{}, err
	}
	return a.Texts(), nil
}

// text is what angle 1 of the event is to read: its annotation where the broadcast's rows cover
// it, and Pending where they may yet. It's false where they never will, which are those whose in
// point comes before the rows' first tick, those whose out point comes after the rows' last once
// the broadcast has ended, and those whose points don't read as times.
func (a *Annotator) text(e vmix.Event, now time.Time, ended bool) (string, bool) {
	t, err := texts(a.m, e, now, a.slides)
	switch {
	case err == nil:
		return strings.Join(t[:], separator), true
	case errors.Is(err, errNoSlide), errors.Is(err, errNoSync), match.IsOutside(err) && !match.IsEarly(err) && !ended:
		return Pending, true
	}
	return "", false
}

// reads reports whether angle 1 of the event reads text.
func reads(e vmix.Event, text string) bool {
	return len(e.Texts) >= angle && e.Texts[angle-1] == text
}

// ended reports whether every query has read the broadcast to its end, so that no more rows will
// come.
func (a *Annotator) ended() bool {
	for _, s := range a.streams {
		if !s.Status().Ended {
			return false
		}
	}
	return true
}

// tries is the text the annotator last wrote to an angle, how many times it has written it
// without Replay showing it after, and whether it has left the angle be.
type tries struct {
	text  string
	n     int
	stuck bool
}

// pass annotates each of Replay's events that the broadcast's rows cover, and marks Pending each
// that they may yet, except those Replay had at the first pass that read them. Where it finds
// that the rows never will cover an event that reads Pending, it writes unset back.
func (a *Annotator) pass(ctx context.Context) {
	events, err := a.replay.Events(ctx)
	var now time.Time
	if err == nil {
		now, err = a.replay.Now(ctx)
	}
	if ctx.Err() != nil {
		return
	}
	a.mu.Lock()
	a.status.ReplayErr = err
	a.mu.Unlock()
	if err != nil {
		return
	}
	if now.IsZero() {
		now = time.Now()
	}
	if a.existing == nil {
		a.existing = map[eventKey]bool{}
		for _, e := range events {
			// One that reads Pending is an earlier annotator's, which this one takes up.
			if !reads(e, Pending) {
				a.existing[eventKey{e.ID, e.In, e.Out}] = true
			}
		}
	}
	ended := a.ended()
	annotated, stuck := 0, 0
	seen := map[int]bool{}
	pending := map[angleKey]tries{}
	for _, e := range events {
		// An event in several lists is one event, which the function names by its ID.
		if seen[e.ID] || a.existing[eventKey{e.ID, e.In, e.Out}] {
			continue
		}
		seen[e.ID] = true
		if e.ID == 0 {
			firstEvent.Do(func() { slog.Warn("vMix can't name Replay's first event, which 30rock leaves unannotated") })
			continue
		}
		text, ok := a.text(e, now, ended)
		switch {
		case !ok && reads(e, Pending):
			text = unset
		case !ok:
			continue
		case text != Pending:
			annotated++
			a.mu.Lock()
			a.usage.annotated[e.ID] = true
			a.mu.Unlock()
		}
		if a.write(ctx, e, angle, text, pending) {
			stuck++
		}
	}
	a.mu.Lock()
	a.status.Annotated = annotated
	a.status.Stuck = stuck
	// Angles of events no longer listed, or that took their text, are forgotten.
	a.tries = pending
	a.mu.Unlock()
}

// write writes text to the event's angle where Replay lists the angle and shows other text there.
// vMix answers 200 whether or not the text took, so what Replay shows at the next pass is the
// check: write keeps in pending what it wrote and how many times, and leaves the angle be after
// maxTries, which it reports.
func (a *Annotator) write(ctx context.Context, e vmix.Event, angle int, text string, pending map[angleKey]tries) bool {
	if angle > len(e.Texts) {
		return false
	}
	key := angleKey{eventKey{e.ID, e.In, e.Out}, angle}
	a.mu.Lock()
	defer a.mu.Unlock()
	last := a.tries[key]
	if e.Texts[angle-1] == text {
		// Only an annotation counts as written, never Pending or unset.
		if last.text == text && last.n > 0 && text != Pending && text != unset {
			a.usage.written++
		}
		return false
	}
	if last.text != text {
		last = tries{text: text}
	}
	if last.n >= maxTries {
		if !last.stuck {
			last.stuck = true
			a.usage.writeFailures++
			slog.Warn("vMix's Replay didn't take an angle's text, which 30rock leaves be", "angle", angle, "tries", last.n)
		}
		pending[key] = last
		return true
	}
	a.mu.Unlock()
	err := a.replay.SetEventText(ctx, e.ID, angle, text)
	a.mu.Lock()
	if ctx.Err() != nil {
		return false
	}
	last.n++
	pending[key] = last
	if err != nil {
		if a.status.WriteErr == nil {
			slog.Error("writing an event's text failed", "angle", angle, "error", err)
		}
		a.usage.writeFailures++
	}
	a.status.WriteErr = err
	return false
}

// Release writes unset back to angle 1 of each of Replay's events that reads Pending, once Stop
// has stopped the annotator, since nothing will annotate them: stopping following releases them,
// while Restart leaves them to the next annotator, which takes them up. It writes each once, and
// doesn't read them back.
func (a *Annotator) Release() {
	ctx, cancel := context.WithTimeout(context.Background(), releaseTimeout)
	defer cancel()
	events, err := a.replay.Events(ctx)
	if err != nil {
		// vMix's exit quits 30rock, so its API being gone by now is no trouble.
		slog.Info("couldn't read Replay's events to release those pending", "error", err)
		return
	}
	released := 0
	seen := map[int]bool{}
	for _, e := range events {
		if seen[e.ID] || e.ID == 0 || !reads(e, Pending) {
			continue
		}
		seen[e.ID] = true
		if err := a.replay.SetEventText(ctx, e.ID, angle, unset); err != nil {
			slog.Warn("releasing an event still pending failed", "error", err)
			return
		}
		released++
	}
	slog.Info("released the events still pending", "events", released)
}
