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
// before the relay had it, rendered, handed to vMix after slide s, and recorded vmixLatency after.
func replayPoint(n int64, s slide) string {
	return relayTime(n).Add(-match.TVDelay).Add(-time.Duration(s)).Add(vmixLatency).Format("15:04:05.00")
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
	if e.In != "23:59:22.15" || e.Out != "00:00:12.15" {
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
	if _, err := texts(m, early, now, s); !match.IsEarly(err) {
		t.Errorf("an event before the rows: %v", err)
	}
	// An event past the rows: outside them, but not early.
	late := vmix.Event{ID: 4, In: replayPoint(4800, s), Out: replayPoint(5400, s)}
	if _, err := texts(m, late, now, s); !match.IsOutside(err) || match.IsEarly(err) {
		t.Errorf("an event past the rows: %v", err)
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
		vmix.Event{List: 1, ID: 3, In: in, Out: out, Texts: []string{"-"}},
		// Before the rows.
		vmix.Event{List: 1, ID: 4, In: replayPoint(100, s), Out: replayPoint(900, s), Texts: four("-")},
		// An event whose texts vMix doesn't take.
		vmix.Event{List: 1, ID: 5, In: in, Out: out, Texts: four("-")},
	)
	r.ignore = map[int]bool{5: true}
	r.mu.Unlock()

	// Event 1, which Replay had at the first pass, is still left alone.
	a.pass(ctx)
	const line = "1k0a1o;A_Mr. Example!;0:18-1:08"
	want := []string{"2,1," + line, "3,1," + line, "5,1," + line}
	if got := r.takeWrites(); !slices.Equal(got, want) {
		t.Errorf("the first pass wrote %q, want %q", got, want)
	}
	if st := a.Status(); st.Annotated != 3 || st.Stuck != 0 || st.ReplayErr != nil || st.WriteErr != nil {
		t.Errorf("status %+v", st)
	}
	// Angle 1 takes the annotation.
	if got := r.events[2].Texts; !slices.Equal(got, []string{line, "-", "-", "-"}) {
		t.Errorf("event 2's angles are %q", got)
	}

	// What took isn't written again; what didn't is, until maxTries.
	for i := 2; i <= maxTries; i++ {
		a.pass(ctx)
		if got, want := r.takeWrites(), []string{"5,1," + line}; !slices.Equal(got, want) {
			t.Errorf("pass %d wrote %q, want %q", i, got, want)
		}
	}
	a.pass(ctx)
	if got := r.takeWrites(); len(got) != 0 {
		t.Errorf("the pass after maxTries wrote %q", got)
	}
	if st := a.Status(); st.Stuck != 1 {
		t.Errorf("status %+v, want 1 angle stuck", st)
	}
	u := a.usageLocked()
	if u.Written != 2 || u.WriteFailures != 1 || u.Annotated != 3 {
		t.Errorf("usage %+v", u)
	}

	// The operator's edit of 30rock's angle is written over at the next pass, and a new
	// annotation takes the place of an old one.
	r.events[2].Texts[0] = "someone"
	a.pass(ctx)
	if got, want := r.takeWrites(), []string{"2,1," + line}; !slices.Equal(got, want) {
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
	if got, want := r.takeWrites(), []string{"2,1," + Pending}; !slices.Equal(got, want) {
		t.Errorf("without a slide, wrote %q, want %q", got, want)
	}
}

// extend adds the controllers' rows from tick 5100 to tick to, so that the rows cover the match
// to there.
func extend(t *testing.T, m *match.Match, to int64) {
	t.Helper()
	for tick := int64(5100); tick <= to; tick += 100 {
		for _, row := range []string{
			`{"tick":%d,"entity_index":1,"m_iszPlayerName":"Mr. Example!","m_iTeamNum":2,"m_hHeroPawn":15499318,` +
				`"m_PlayerDataGlobal__m_iHeroDamage":400,"m_PlayerDataGlobal__m_iPlayerKills":1,"m_PlayerDataGlobal__m_iPlayerAssists":0}`,
			`{"tick":%d,"entity_index":2,"m_iszPlayerName":"Bot, Jr.","m_iTeamNum":3,"m_hHeroPawn":1769537,` +
				`"m_PlayerDataGlobal__m_iHeroDamage":200,"m_PlayerDataGlobal__m_iPlayerKills":0,"m_PlayerDataGlobal__m_iPlayerAssists":0}`,
		} {
			if err := m.AddController(fmt.Appendf(nil, row, tick)); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestPending(t *testing.T) {
	const s = slide(-2 * time.Second)
	four := func(first string) []string { return []string{first, "-", "-", "-"} }
	// An earlier annotator's Pending, which Replay had at the first pass, and which the rows
	// cover.
	covered := vmix.Event{List: 1, ID: 1, In: replayPoint(1600, s), Out: replayPoint(3200, s), Texts: four(Pending)}
	r := &replay{now: relayTime(5600), events: []vmix.Event{covered}}
	a := newAnnotator(154493121, "http://relay/tv/1", nil, s, r)
	a.m = game(t)
	ctx := context.Background()
	a.pass(ctx)
	const line = "1k0a1o;A_Mr. Example!;0:18-1:08"
	if got, want := r.takeWrites(), []string{"1,1," + line}; !slices.Equal(got, want) {
		t.Errorf("the first pass wrote %q, want %q", got, want)
	}

	r.mu.Lock()
	r.events = append(r.events,
		// Past the rows' last tick, which they may yet cover.
		vmix.Event{List: 1, ID: 2, In: replayPoint(4800, s), Out: replayPoint(5400, s), Texts: four("-")},
		// Before the rows' first tick, which they never will cover.
		vmix.Event{List: 1, ID: 3, In: replayPoint(100, s), Out: replayPoint(900, s), Texts: four("-")},
		vmix.Event{List: 1, ID: 4, In: replayPoint(100, s), Out: replayPoint(900, s), Texts: four(Pending)},
		// The session's first event, which vMix can't name.
		vmix.Event{List: 1, ID: 0, In: replayPoint(4800, s), Out: replayPoint(5400, s), Texts: four("-")},
	)
	r.mu.Unlock()
	a.pass(ctx)
	if got, want := r.takeWrites(), []string{"2,1," + Pending, "4,1,-"}; !slices.Equal(got, want) {
		t.Errorf("the second pass wrote %q, want %q", got, want)
	}
	if st := a.Status(); st.Annotated != 1 || st.Stuck != 0 {
		t.Errorf("status %+v", st)
	}

	// The operator's tag of an event that reads Pending is written over, as an annotation is.
	r.events[1].Texts[0] = "the operator's"
	a.pass(ctx)
	if got, want := r.takeWrites(), []string{"2,1," + Pending}; !slices.Equal(got, want) {
		t.Errorf("after the operator's tag, wrote %q, want %q", got, want)
	}

	// The rows reach event 2's out point, and its annotation takes the place of Pending.
	extend(t, a.m, 5600)
	a.pass(ctx)
	if got, want := r.takeWrites(), []string{"2,1,0k0a0o;A_Mr. Example!;1:58-2:17"}; !slices.Equal(got, want) {
		t.Errorf("once the rows cover it, wrote %q, want %q", got, want)
	}
	if u := a.usageLocked(); u.Written != 1 || u.Annotated != 2 {
		t.Errorf("usage %+v, want 1 annotation written of 2", u)
	}
}

func TestPendingEnded(t *testing.T) {
	const s = slide(-2 * time.Second)
	r := &replay{now: relayTime(5600)}
	a := newAnnotator(154493121, "http://relay/tv/1", nil, s, r)
	a.m = game(t)
	ctx := context.Background()
	a.pass(ctx)
	r.events = []vmix.Event{{List: 1, ID: 2, In: replayPoint(4800, s), Out: replayPoint(5400, s), Texts: []string{"-"}}}
	a.pass(ctx)
	if got, want := r.takeWrites(), []string{"2,1," + Pending}; !slices.Equal(got, want) {
		t.Errorf("before the end, wrote %q, want %q", got, want)
	}
	// With no queries, every one has read the broadcast to its end, past which no rows come.
	a.streams = nil
	a.pass(ctx)
	if got, want := r.takeWrites(), []string{"2,1,-"}; !slices.Equal(got, want) {
		t.Errorf("after the end, wrote %q, want %q", got, want)
	}
}

func TestRelease(t *testing.T) {
	four := func(first string) []string { return []string{first, "-", "-", "-"} }
	r := &replay{events: []vmix.Event{
		{List: 1, ID: 0, Texts: four(Pending)},
		{List: 1, ID: 1, Texts: four(Pending)},
		{List: 2, ID: 1, Texts: four(Pending)},
		{List: 1, ID: 2, Texts: four("1k0a1o;A_Mr. Example!;0:18-1:08")},
		{List: 1, ID: 3, Texts: four("the operator's")},
		{List: 1, ID: 4, Texts: four(Pending)},
	}}
	newAnnotator(1, "http://relay/tv/1", nil, noSlide{}, r).Release()
	if got, want := r.takeWrites(), []string{"1,1,-", "4,1,-"}; !slices.Equal(got, want) {
		t.Errorf("Release wrote %q, want %q", got, want)
	}
}
