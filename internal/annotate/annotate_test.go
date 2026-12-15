package annotate

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/regulad/30rock/internal/match"
	"github.com/regulad/30rock/internal/vmix"
)

func TestMain(m *testing.M) {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	os.Exit(m.Run())
}

// slide is srtrelay-sync-frontend's pipe with a clock slide that never changes.
type slide time.Duration

func (s slide) SlideAt(time.Time) (time.Duration, bool) { return time.Duration(s), true }

// noSlide is the pipe before it has given a line.
type noSlide struct{}

func (noSlide) SlideAt(time.Time) (time.Duration, bool) { return 0, false }

// epoch is when the relay had tick 0, at 32 ticks a second: a minute before midnight, this
// computer's time, so that the events below span it.
var epoch = time.Date(2026, 12, 15, 23, 59, 0, 0, time.Local)

const tps = 32

// relayTime is when the relay had tick n.
func relayTime(n int64) time.Time {
	return epoch.Add(time.Duration(n) * time.Second / tps)
}

// replayPoint is the time of day Replay gives a frame of tick n, as an observer saw it TVDelay
// before the relay had it, rendered, and handed to vMix after slide s.
func replayPoint(n int64, s slide) string {
	return relayTime(n).Add(-match.TVDelay).Add(-time.Duration(s)).Format("15:04:05.00")
}

// game is a match whose rows cover ticks 1000 to 5000, whose game clock reads 0 at tick 1000.
// Amber's player deals more damage, and kills at tick 2000; Sapphire's deals some; and Amber
// takes an objective of Sapphire's at tick 2500.
func game(t *testing.T) *match.Match {
	m := match.New()
	for i := range 60 {
		maxTick := int64(i * 5 * tps)
		m.AddSync(relayTime(maxTick).Add(250*time.Millisecond), maxTick, 0.25, tps)
	}
	add := func(f func([]byte) error, s string) {
		t.Helper()
		if err := f([]byte(s)); err != nil {
			t.Fatal(err)
		}
	}
	for _, tick := range []int64{1000, 5000} {
		add(m.AddRules, fmt.Sprintf(`{"tick":%d,"m_pGameRules__m_bGamePaused":false,"m_pGameRules__m_eGameState":"0700000000000000",`+
			`"m_pGameRules__m_flMatchClockAtLastUpdate":0.0,"m_pGameRules__m_nMatchClockUpdateTick":1000}`, tick))
	}
	for tick := int64(1000); tick <= 5000; tick += 100 {
		step := (tick - 1000) / 100
		kills := 0
		if tick >= 2000 {
			kills = 1
		}
		add(m.AddController, fmt.Sprintf(`{"tick":%d,"entity_index":1,"m_iszPlayerName":"Mr. Example!","m_iTeamNum":2,`+
			`"m_hHeroPawn":15499318,"m_PlayerDataGlobal__m_iHeroDamage":%d,"m_PlayerDataGlobal__m_iPlayerKills":%d,`+
			`"m_PlayerDataGlobal__m_iPlayerAssists":0}`, tick, 10*step, kills))
		add(m.AddController, fmt.Sprintf(`{"tick":%d,"entity_index":2,"m_iszPlayerName":"Bot, Jr.","m_iTeamNum":3,`+
			`"m_hHeroPawn":1769537,"m_PlayerDataGlobal__m_iHeroDamage":%d,"m_PlayerDataGlobal__m_iPlayerKills":0,`+
			`"m_PlayerDataGlobal__m_iPlayerAssists":0}`, tick, 5*step))
	}
	add(m.AddBoss, `{"tick":2500,"entity_killed":300,"entity_killed_class":29,"entity_killer":15499318,"objective_team":3}`)
	return m
}

func TestSpan(t *testing.T) {
	m := game(t)
	const s = slide(-2 * time.Second)
	// The in point before midnight, the out point after it, and Replay's last frame after both.
	e := vmix.Event{ID: 2, In: replayPoint(1600, s), Out: replayPoint(3200, s)}
	if e.In != "23:59:22.00" || e.Out != "00:00:12.00" {
		t.Fatalf("the event spans %s to %s", e.In, e.Out)
	}
	now := relayTime(5000)
	from, to, err := span(m, e, now, s)
	if err != nil || from < 1599 || from > 1600 || to < 3199 || to > 3200 {
		t.Errorf("span = %d, %d, %v, want 1600, 3200", from, to, err)
	}
	if _, _, err := span(m, e, now, noSlide{}); err != errNoSlide {
		t.Errorf("without a slide: %v", err)
	}
	got, err := texts(m, e, now, s)
	if want := [3]string{"1k0a1o", "A_Mr. Example!", "0:18-1:08"}; err != nil || got != want {
		t.Errorf("texts = %q, %v, want %q", got, err, want)
	}
	// An event before the rows: outside them.
	early := vmix.Event{ID: 3, In: replayPoint(100, s), Out: replayPoint(900, s)}
	if _, err := texts(m, early, now, s); !match.IsOutside(err) {
		t.Errorf("an event before the rows: %v", err)
	}
}

// replay stands in for vMix's Replay, which takes the texts written to its events, except those
// of the events that ignore names, and of event 0, as vMix 30.0.0.38 does.
type replay struct {
	mu     sync.Mutex
	now    time.Time
	events []vmix.Event
	ignore map[int]bool
	writes []string
}

func (r *replay) Events(context.Context) ([]vmix.Event, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	events := slices.Clone(r.events)
	for i := range events {
		events[i].Texts = slices.Clone(events[i].Texts)
	}
	return events, nil
}

func (r *replay) Now(context.Context) (time.Time, error) { return r.now, nil }

func (r *replay) SetEventText(_ context.Context, id, angle int, text string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.writes = append(r.writes, fmt.Sprintf("%d,%d,%s", id, angle, text))
	if id == 0 || r.ignore[id] {
		return nil
	}
	for i := range r.events {
		if e := &r.events[i]; e.ID == id && angle >= 1 && angle <= len(e.Texts) {
			e.Texts[angle-1] = text
		}
	}
	return nil
}

func (r *replay) takeWrites() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	w := r.writes
	r.writes = nil
	return w
}

func TestPass(t *testing.T) {
	const s = slide(-2 * time.Second)
	in, out := replayPoint(1600, s), replayPoint(3200, s)
	four := func(first string) []string { return []string{first, "-", "-", "-"} }
	// An event Replay had before the annotator first read its events, such as one of an
	// earlier day's at the same time of day.
	r := &replay{now: relayTime(5000), events: []vmix.Event{{List: 1, ID: 1, In: in, Out: out, Texts: four("last week's")}}}
	a := newAnnotator(154493121, "http://relay/tv/1", nil, s, r)
	a.m = game(t)
	ctx := context.Background()
	a.pass(ctx)
	if got := r.takeWrites(); len(got) != 0 {
		t.Errorf("wrote %q to an event Replay had at the first pass", got)
	}

	r.mu.Lock()
	r.events = append(r.events,
		// The session's first event, which vMix can't name.
		vmix.Event{List: 1, ID: 0, In: in, Out: out, Texts: four("-")},
		vmix.Event{List: 1, ID: 2, In: in, Out: out, Texts: four("the operator's")},
		// Event 2 again, in another list.
		vmix.Event{List: 2, ID: 2, In: in, Out: out, Texts: four("the operator's")},
		// A session of three cameras has no angle 4.
		vmix.Event{List: 1, ID: 3, In: in, Out: out, Texts: []string{"-", "-", "-"}},
		// Before the rows.
		vmix.Event{List: 1, ID: 4, In: replayPoint(100, s), Out: replayPoint(900, s), Texts: four("-")},
		// An event whose texts vMix doesn't take.
		vmix.Event{List: 1, ID: 5, In: in, Out: out, Texts: four("-")},
	)
	r.ignore = map[int]bool{5: true}
	r.mu.Unlock()

	// Event 1, which Replay had at the first pass, is still left alone.
	a.pass(ctx)
	want := []string{
		"2,2,1k0a1o", "2,3,A_Mr. Example!", "2,4,0:18-1:08",
		"3,2,1k0a1o", "3,3,A_Mr. Example!",
		"5,2,1k0a1o", "5,3,A_Mr. Example!", "5,4,0:18-1:08",
	}
	if got := r.takeWrites(); !slices.Equal(got, want) {
		t.Errorf("the first pass wrote %q, want %q", got, want)
	}
	if st := a.Status(); st.Annotated != 3 || st.Stuck != 0 || st.ReplayErr != nil || st.WriteErr != nil {
		t.Errorf("status %+v", st)
	}
	// Angle 1 stays the operator's.
	if got := r.events[2].Texts[0]; got != "the operator's" {
		t.Errorf("angle 1 is %q", got)
	}

	// What took isn't written again; what didn't is, until maxTries.
	for i := 2; i <= maxTries; i++ {
		a.pass(ctx)
		if got, want := r.takeWrites(), []string{"5,2,1k0a1o", "5,3,A_Mr. Example!", "5,4,0:18-1:08"}; !slices.Equal(got, want) {
			t.Errorf("pass %d wrote %q, want %q", i, got, want)
		}
	}
	a.pass(ctx)
	if got := r.takeWrites(); len(got) != 0 {
		t.Errorf("the pass after maxTries wrote %q", got)
	}
	if st := a.Status(); st.Stuck != 3 {
		t.Errorf("status %+v, want 3 angles stuck", st)
	}
	u := a.usageLocked()
	if u.Written != 5 || u.WriteFailures != 3 || u.Annotated != 3 {
		t.Errorf("usage %+v", u)
	}

	// The operator's edit of an angle of 30rock's is written over at the next pass, and a new
	// annotation takes the place of an old one.
	r.events[2].Texts[2] = "someone"
	a.pass(ctx)
	if got, want := r.takeWrites(), []string{"2,3,A_Mr. Example!"}; !slices.Equal(got, want) {
		t.Errorf("after the operator's edit, wrote %q, want %q", got, want)
	}
}

func TestPassWithoutSlide(t *testing.T) {
	r := &replay{now: relayTime(5000)}
	a := newAnnotator(1, "http://relay/tv/1", nil, noSlide{}, r)
	a.m = game(t)
	// The first pass finds no events, so that the one added after isn't left alone for that.
	a.pass(context.Background())
	r.events = []vmix.Event{{ID: 2, In: replayPoint(1600, 0), Out: replayPoint(3200, 0), Texts: []string{"-", "-", "-", "-"}}}
	a.pass(context.Background())
	if got := r.takeWrites(); len(got) != 0 {
		t.Errorf("wrote %q without a slide", got)
	}
}
