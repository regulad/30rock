// Package match keeps what a Deadlock match's broadcast gave of the match, from the rows of the
// live queries it names and the relay's /sync, and says what the match did over a span of its
// ticks, as 30rock annotates a Replay event with it (AGENTS.md, "Annotating Replay").
//
// Each entity's rows come about every tick, and a stream opened again gives some again, so it
// keeps only the ticks at which what it reads changed, and drops a row at a tick it has passed.
package match

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"sync"
	"time"
)

// TVDelay is D, how far the relay trails what the players' screens show: Source's tv_delay of
// 30 s, which a custom game's default settings keep, measured at 29.6 to 30.1 s (AGENTS.md,
// "Three clocks"). The observers a custom match adds see the match live, as its players do.
const TVDelay = 30 * time.Second

// The teams that play, by m_iTeamNum, which CCitadelTeam's m_szTeamname names: Amber, the Hidden
// King, and Sapphire, the Archmother (a live query of `SELECT tick, entity_index, "m_iTeamNum",
// "m_szTeamname" FROM CCitadelTeam` over public match 154918978). Team 1 is the spectators, and
// team 4 the neutrals.
const (
	Amber    = 2
	Sapphire = 3
	neutral  = 4
)

// noEntity is a handle's index where it names no entity: its low 14 bits all set.
const noEntity = 0x3fff

// entityIndex is a handle's entity's index, its low 14 bits (AGENTS.md, "The broadcast,
// parsed"), or -1 where it names none.
func entityIndex(handle int64) int64 {
	if handle < 0 || handle&noEntity == noEntity {
		return -1
	}
	return handle & noEntity
}

// Match is what the broadcast gave of the match. Its methods may be called from any goroutine.
type Match struct {
	mu    sync.Mutex
	relay relayClock

	// rules is the game clock's state at each tick it changed, rulesLatest the latest value of
	// each field so far, and rulesSpan the ticks the rules' rows spanned.
	rules       []clockState
	rulesLatest rulesRow
	rulesState  *int64
	rulesSpan   span

	players         map[int64]*player
	controllersSpan span

	bosses    []boss
	bossesSet map[boss]bool
}

// New is a match of which nothing is known yet.
func New() *Match {
	return &Match{players: map[int64]*player{}, bossesSet: map[boss]bool{}}
}

// span is the first and last ticks of a stream's rows, both 0 until a row has come.
type span struct{ first, last int64 }

func (s *span) add(tick int64) {
	if s.first == 0 || tick < s.first {
		s.first = tick
	}
	s.last = max(s.last, tick)
}

// AddSync adds an answer of the relay's /sync, which arrived at received, to the relay's clock.
func (m *Match) AddSync(received time.Time, maxTick int64, rcvAge, tps float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.relay.add(received, maxTick, rcvAge, tps)
}

// AddRules adds a row of RulesQuery.
func (m *Match) AddRules(raw []byte) error {
	var r rulesRow
	if err := json.Unmarshal(raw, &r); err != nil {
		return err
	}
	var state *int64
	if len(r.State) > 0 && string(r.State) != "null" {
		s, err := parseEnum(r.State)
		if err != nil {
			return err
		}
		state = &s
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if r.Tick <= m.rulesSpan.last {
		return nil
	}
	m.rulesSpan.add(r.Tick)
	l := &m.rulesLatest
	l.Tick = r.Tick
	if r.Paused != nil {
		l.Paused = r.Paused
	}
	if state != nil {
		m.rulesState = state
	}
	if r.At != nil {
		l.At = r.At
	}
	if r.AtTick != nil {
		l.AtTick = r.AtTick
	}
	if l.Paused == nil || m.rulesState == nil || l.At == nil || l.AtTick == nil {
		return nil
	}
	s := clockState{tick: r.Tick, paused: *l.Paused, state: *m.rulesState, at: *l.At, atTick: *l.AtTick}
	if n := len(m.rules); n > 0 {
		last := m.rules[n-1]
		last.tick = s.tick
		if last == s {
			return nil
		}
	}
	m.rules = append(m.rules, s)
	return nil
}

// gameTime is the game clock at tick, and whether the rules have given it there.
func (m *Match) gameTime(tick int64) (float64, bool) {
	i := sort.Search(len(m.rules), func(i int) bool { return m.rules[i].tick > tick })
	if i == 0 || m.relay.tps == 0 {
		return 0, false
	}
	return m.rules[i-1].gameTime(tick, m.relay.tps), true
}

// GameTime is the game clock at tick, in seconds, and whether the rules have given it there.
func (m *Match) GameTime(tick int64) (float64, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.gameTime(tick)
}

// TickAt is the tick that the match's players saw at t, which an observer's frame rendered at t
// shows: the tick n whose t_real(n), t_relay(n) - TVDelay, is t (AGENTS.md, "Three clocks"). It's
// false until the relay's /sync has answered.
func (m *Match) TickAt(t time.Time) (int64, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n, ok := m.relay.tick(unixSeconds(t.Add(TVDelay)))
	return int64(math.Floor(n)), ok
}

// RelayTime is t_relay(n), when the relay had tick n, and whether the relay's /sync has answered.
func (m *Match) RelayTime(n int64) (time.Time, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.relay.at(float64(n))
	return fromUnixSeconds(t), ok
}

// Covered is the span of ticks that both the controllers' rows and the rules' cover, from the
// later of their first ticks to the controllers' last, and whether both have given a row: the
// controllers' come about every tick, and the rules' only as the clock's fields change, so the
// rules hold the clock from their last row on, while a player's totals past the controllers'
// last row aren't known.
func (m *Match) Covered() (first, last int64, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.covered()
}

func (m *Match) covered() (first, last int64, ok bool) {
	c, r := m.controllersSpan, m.rulesSpan
	if c.last == 0 || r.last == 0 || len(m.rules) == 0 {
		return 0, 0, false
	}
	return max(c.first, r.first, m.rules[0].tick), c.last, true
}

// errOutside is why a span the rows don't cover isn't annotated, and errEarly why one that starts
// before their first tick isn't, which they never will cover.
var (
	errOutside = errors.New("the broadcast's rows don't cover the span")
	errEarly   = fmt.Errorf("%w: it starts before their first tick", errOutside)
)

// IsOutside reports whether err is Annotate's for a span the rows don't cover.
func IsOutside(err error) bool { return errors.Is(err, errOutside) }

// IsEarly reports whether err is Annotate's for a span that starts before the rows' first tick,
// which they never will cover: later rows only extend them onward.
func IsEarly(err error) bool { return errors.Is(err, errEarly) }

// Annotation is what the match did over a span of its ticks (AGENTS.md, "Annotating Replay").
type Annotation struct {
	// Principal is the principal player, nil where principal finds none.
	Principal *Player
	// Kills and Assists are the principal player's in the span, and Objectives what their team
	// took in it.
	Kills, Assists, Objectives int64
	// From and To are the game clock at the span's first and last ticks.
	From, To float64
}

// Player is a player of the match: their name and their team, by m_iTeamNum.
type Player struct {
	Name string
	Team int64
}

// Annotate is what the match did from tick from to tick to, both included, or errOutside where
// the rows don't cover them, errEarly where they start after from.
func (m *Match) Annotate(from, to int64) (Annotation, error) {
	if to < from {
		return Annotation{}, fmt.Errorf("the span ends at tick %d, before it starts at %d", to, from)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	first, last, ok := m.covered()
	switch {
	case ok && from < first:
		return Annotation{}, errEarly
	case !ok || to > last:
		return Annotation{}, errOutside
	}
	var a Annotation
	a.From, _ = m.gameTime(from)
	a.To, _ = m.gameTime(to)
	taken := m.objectives(from, to)
	p, d := m.principal(from, to, taken)
	if p != nil {
		a.Principal = &Player{Name: p.name, Team: p.team}
		a.Kills, a.Assists, a.Objectives = d.kills, d.assists, taken[p.team]
	}
	return a, nil
}

// principal is the principal player from tick from to tick to, with what they did in that span,
// as Parker decided (AGENTS.md, "Annotating Replay"). The team in focus is the one that took more
// objectives, or else the one that got more kills, or else both. Of its players, those who got a
// kill or an assist count where any did, and all of them otherwise, and the principal player is
// whichever of those dealt the most hero damage. It's nil where nobody got a kill or an assist and
// nobody dealt hero damage. A tie goes to the one with more kills, then more assists, then the
// name that sorts first.
func (m *Match) principal(from, to int64, taken map[int64]int64) (*player, stats) {
	did := map[*player]stats{}
	kills := map[int64]int64{}
	for _, p := range m.players {
		if p.team != Amber && p.team != Sapphire {
			continue
		}
		// From the totals before the span's first tick, so that what the player did at that tick
		// counts, as an objective taken at it does.
		d := p.at(to).minus(p.at(from - 1))
		did[p] = d
		kills[p.team] += d.kills
	}
	teams := []int64{Amber, Sapphire}
	switch {
	case taken[Amber] > taken[Sapphire]:
		teams = []int64{Amber}
	case taken[Sapphire] > taken[Amber]:
		teams = []int64{Sapphire}
	case kills[Amber] > kills[Sapphire]:
		teams = []int64{Amber}
	case kills[Sapphire] > kills[Amber]:
		teams = []int64{Sapphire}
	}
	involved := false
	for p, d := range did {
		if slices.Contains(teams, p.team) && (d.kills > 0 || d.assists > 0) {
			involved = true
		}
	}
	var best *player
	var bestStats stats
	for p, d := range did {
		if !slices.Contains(teams, p.team) {
			continue
		}
		if involved && d.kills == 0 && d.assists == 0 || !involved && d.damage <= 0 {
			continue
		}
		if best == nil || d.better(bestStats, p.name, best.name) {
			best, bestStats = p, d
		}
	}
	return best, bestStats
}
