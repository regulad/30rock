package annotate

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/regulad/30rock/internal/deadlock"
	"github.com/regulad/30rock/internal/match"
)

// TestLive follows the live broadcast that _30ROCK_LIVE_BROADCAST names, a URL that
// deadlock-api.com's /v1/matches/live/urls lists, which spectates nothing, for
// _30ROCK_LIVE_SECONDS (150 by default), and checks what its rows gave: the relay's clock, the
// game clock, and an annotation of the last 30 s the rows cover. It reads no vMix. Without the
// variable it's skipped, as in CI.
func TestLive(t *testing.T) {
	broadcast := os.Getenv("_30ROCK_LIVE_BROADCAST")
	if broadcast == "" {
		t.Skip("_30ROCK_LIVE_BROADCAST names no live broadcast")
	}
	seconds := 150
	if s, err := strconv.Atoi(os.Getenv("_30ROCK_LIVE_SECONDS")); err == nil {
		seconds = s
	}
	a := newAnnotator(1, broadcast, deadlock.New("30rock-test/0"), slide(0), nil)
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds)*time.Second)
	defer cancel()
	a.goTask("following the match's broadcast", func() { a.follow(ctx) })
	<-ctx.Done()
	a.group.Wait()

	u := a.usageLocked()
	t.Logf("stage %d, /sync answers %d, tps %v, opens %v, rows %v, ended %v",
		a.Status().Stage, u.Syncs, u.TPS, u.Opens, u.Rows, u.Ended)
	for i, s := range a.streams {
		if s.Status().Rows == 0 && queries[i].what != "bosses" {
			t.Errorf("the %s query gave no rows: %+v", queries[i].what, s.Status())
		}
	}
	first, last, ok := a.m.Covered()
	if !ok {
		t.Fatal("the rows cover nothing")
	}
	relayFirst, _ := a.m.RelayTime(first)
	relayLast, _ := a.m.RelayTime(last)
	t.Logf("the rows cover ticks %d to %d, which the relay had from %s to %s", first, last,
		relayFirst.Format(time.RFC3339Nano), relayLast.Format(time.RFC3339Nano))
	// The relay had the rows' last tick a few seconds ago at most, behind its newest by its
	// rtdelay and the query's own delay.
	if behind := time.Since(relayLast); behind < 0 || behind > 2*time.Minute {
		t.Errorf("the relay had the rows' last tick %v ago", behind)
	}
	// The tick the players saw now is ahead of what the rows cover, by TVDelay at least less
	// rtdelay.
	now, _ := a.m.TickAt(time.Now().Add(-match.TVDelay))
	t.Logf("the tick the relay has now is about %d", now)
	g0, ok0 := a.m.GameTime(first)
	g1, ok1 := a.m.GameTime(last)
	if !ok0 || !ok1 || g1 <= g0 {
		t.Errorf("the game clock went from %v to %v", g0, g1)
	}
	t.Logf("the game clock went from %s to %s over %d ticks", match.FormatClock(g0), match.FormatClock(g1), last-first)
	window := int64(30 * u.TPS)
	an, err := a.m.Annotate(max(first, last-window), last)
	if err != nil {
		t.Fatal(err)
	}
	texts := an.Texts()
	t.Logf("the last 30 s: principal %v, texts %q", an.Principal != nil, texts)
	if an.Principal == nil {
		t.Error("no principal player over the last 30 s")
	}
}
