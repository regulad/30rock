package match

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
	"time"
)

// row is a row of a live query, as JSON.
func row(t *testing.T, fields map[string]any) []byte {
	t.Helper()
	b, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestMedian(t *testing.T) {
	// As relay-clock.ps1's [int] rounds half to even.
	for _, c := range []struct {
		xs   []float64
		want float64
	}{
		{[]float64{5}, 5},
		{[]float64{2, 1}, 1},
		{[]float64{3, 1, 2}, 2},
		{[]float64{4, 1, 3, 2}, 3},
		{[]float64{6, 1, 5, 2, 4, 3}, 3},
		{[]float64{8, 1, 7, 2, 6, 3, 5, 4}, 5},
	} {
		if got := median(c.xs); got != c.want {
			t.Errorf("median = %v, want %v", got, c.want)
		}
	}
}

// epoch is a time the tests' clocks start at.
var epoch = time.Date(2026, 12, 14, 23, 31, 56, 421_000_000, time.UTC)

// syncs adds /sync answers every 5 s for minutes, from a relay that had tick 0 at epoch, at tps,
// each answered rcvage after the relay received its maxtick, and the answer at late, if any, 3 s
// late.
func syncs(m *Match, tps float64, minutes int, late int) {
	for i := range minutes * 12 {
		at := 5 * float64(i)
		maxTick := int64(at * tps)
		rcvAge := 0.25
		received := epoch.Add(time.Duration((float64(maxTick)/tps + rcvAge) * float64(time.Second)))
		if i == late {
			received = received.Add(3 * time.Second)
		}
		m.AddSync(received, maxTick, rcvAge, tps)
	}
}

func TestRelayClock(t *testing.T) {
	m := New()
	if _, ok := m.TickAt(epoch); ok {
		t.Error("a tick before any /sync")
	}
	syncs(m, 32, 10, 3)
	for _, n := range []int64{0, 1, 1000, 9600, 19199} {
		got, ok := m.RelayTime(n)
		want := epoch.Add(time.Duration(float64(n) / 32 * float64(time.Second)))
		if !ok || got.Sub(want).Abs() > time.Millisecond {
			t.Errorf("RelayTime(%d) = %v, want %v", n, got, want)
		}
		// TickAt takes the time the players saw, TVDelay before the relay had it.
		tick, ok := m.TickAt(want.Add(-TVDelay))
		if !ok || tick < n-1 || tick > n {
			t.Errorf("TickAt(t_relay(%d) - D) = %d", n, tick)
		}
	}
}

// rules is a row of RulesQuery.
func rules(t *testing.T, tick int64, paused bool, state string, at float64, atTick int64) []byte {
	return row(t, map[string]any{
		"tick": tick, "m_pGameRules__m_bGamePaused": paused, "m_pGameRules__m_eGameState": state,
		"m_pGameRules__m_flMatchClockAtLastUpdate": at, "m_pGameRules__m_nMatchClockUpdateTick": atTick,
	})
}

func TestParseEnum(t *testing.T) {
	for raw, want := range map[string]int64{`"0700000000000000"`: 7, `"06000000"`: 6, `"0001"`: 256, `7`: 7} {
		if got, err := parseEnum(json.RawMessage(raw)); err != nil || got != want {
			t.Errorf("parseEnum(%s) = %d, %v, want %d", raw, got, err, want)
		}
	}
	for _, raw := range []string{`"07zz"`, `"000000000000000001"`, `true`} {
		if _, err := parseEnum(json.RawMessage(raw)); err == nil {
			t.Errorf("parseEnum(%s) took it", raw)
		}
	}
}

func TestGameTime(t *testing.T) {
	m := New()
	syncs(m, 32, 1, -1)
	// Match 154493121's first rows: pregame, held at -30, then in progress from tick 1546, whose
	// clock reads 0 there (586 + 30 s of 32 ticks).
	for _, b := range [][]byte{
		rules(t, 1285, false, "0600000000000000", -30, 586),
		rules(t, 1344, false, "0600000000000000", -30, 586),
		rules(t, 1546, false, "0700000000000000", -30, 586),
		rules(t, 5387, false, "0700000000000000", -30, 586),
		// A pause at 2:00, held, then going again from tick 7000.
		rules(t, 6000, true, "0700000000000000", 120, 6000),
		rules(t, 7000, false, "0700000000000000", 120, 7000),
		// A stream opened again gives a row it gave before, which changes nothing.
		rules(t, 5387, false, "0700000000000000", -30, 586),
	} {
		if err := m.AddRules(b); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(m.rules); n != 4 {
		t.Errorf("%d clock states kept, want 4: %+v", n, m.rules)
	}
	for _, c := range []struct {
		tick int64
		want float64
	}{
		{1285, -30}, {1500, -30}, {1546, 0}, {3713, 67.71875}, {5999, 139.15625},
		{6000, 120}, {6900, 120}, {7000, 120}, {7032, 121},
	} {
		if got, ok := m.GameTime(c.tick); !ok || math.Abs(got-c.want) > 1e-9 {
			t.Errorf("GameTime(%d) = %v, %v, want %v", c.tick, got, ok, c.want)
		}
	}
	if _, ok := m.GameTime(1284); ok {
		t.Error("a game time before the rules' first row")
	}
}

func TestFormatClock(t *testing.T) {
	for seconds, want := range map[float64]string{
		0: "0:00", 59.99: "0:59", 60: "1:00", 751.2: "12:31", 765.9: "12:45", 3600: "60:00",
		-12.7: "-0:12", -0.5: "0:00", -30: "-0:30", -61: "-1:01",
	} {
		if got := FormatClock(seconds); got != want {
			t.Errorf("FormatClock(%v) = %q, want %q", seconds, got, want)
		}
	}
}

// controller is a row of ControllersQuery.
func controller(t *testing.T, tick, index int64, name string, team, pawn, damage, kills, assists int64) []byte {
	return row(t, map[string]any{
		"tick": tick, "entity_index": index, "m_iszPlayerName": name, "m_iTeamNum": team, "m_hHeroPawn": pawn,
		"m_PlayerDataGlobal__m_iHeroDamage": damage, "m_PlayerDataGlobal__m_iPlayerKills": kills,
		"m_PlayerDataGlobal__m_iPlayerAssists": assists,
	})
}

func TestEntityIndex(t *testing.T) {
	// m_hHeroPawn 7061580 named pawn 76 (AGENTS.md), and 15499318 pawn 54 in match 154493121.
	for handle, want := range map[int64]int64{7061580: 76, 15499318: 54, 16383: -1, 0xffffffff: -1, -1: -1} {
		if got := entityIndex(handle); got != want {
			t.Errorf("entityIndex(%d) = %d, want %d", handle, got, want)
		}
	}
}

// game is a match whose rows cover ticks 1000 to 2000: one Amber player and two Sapphire ones,
// with a game clock that reads 0 at tick 1000.
func game(t *testing.T) *Match {
	m := New()
	syncs(m, 32, 2, -1)
	add := func(f func([]byte) error, b []byte) {
		t.Helper()
		if err := f(b); err != nil {
			t.Fatal(err)
		}
	}
	add(m.AddRules, rules(t, 1000, false, "0700000000000000", 0, 1000))
	add(m.AddRules, rules(t, 2000, false, "0700000000000000", 0, 1000))
	// Pawns 54, 65 and 66, as handles.
	const amberPawn, sapphirePawn, sapphirePawn2 = 15499318, 65 | 3<<14, 66 | 9<<14
	for tick := int64(1000); tick <= 2000; tick += 100 {
		step := (tick - 1000) / 100
		add(m.AddController, controller(t, tick, 1, "Mr. Example!", Amber, amberPawn, 500*step, step/5, step/2))
		add(m.AddController, controller(t, tick, 2, "Bot1", Sapphire, sapphirePawn, 300*step, 0, step))
		add(m.AddController, controller(t, tick, 3, "Bot0", Sapphire, sapphirePawn2, 300*step, 0, step))
		// The spectator, who deals no damage.
		add(m.AddController, row(t, map[string]any{"tick": tick, "entity_index": 13, "m_iszPlayerName": "observer",
			"m_iTeamNum": 1, "m_hHeroPawn": 16383}))
	}
	// Sapphire takes an Amber guardian at 1200; the Amber hero kills the neutral mid boss at 1500,
	// which a stream opened again gives twice; and a trooper takes a Sapphire walker at 1800.
	add(m.AddBoss, row(t, map[string]any{"tick": 1200, "entity_killed": 300, "entity_killed_class": 5, "entity_killer": sapphirePawn, "objective_team": 2}))
	add(m.AddBoss, row(t, map[string]any{"tick": 1500, "entity_killed": 301, "entity_killed_class": 8, "entity_killer": amberPawn, "objective_team": 4}))
	add(m.AddBoss, row(t, map[string]any{"tick": 1500, "entity_killed": 301, "entity_killed_class": 8, "entity_killer": amberPawn, "objective_team": 4}))
	add(m.AddBoss, row(t, map[string]any{"tick": 1800, "entity_killed": 302, "entity_killed_class": 29, "entity_killer": 3080, "objective_team": 3}))
	// A neutral boss that a trooper killed, whose team isn't known.
	add(m.AddBoss, row(t, map[string]any{"tick": 1900, "entity_killed": 303, "entity_killed_class": 8, "entity_killer": 3204, "objective_team": 4}))
	return m
}

func TestControllers(t *testing.T) {
	m := game(t)
	p := m.players[1]
	if p.name != "Mr. Example!" || p.team != Amber || p.pawn != 54 {
		t.Errorf("player %+v", p)
	}
	// Ticks at which nothing changed aren't kept: the observer has one point, at its first row.
	if n := len(m.players[13].totals); n != 1 {
		t.Errorf("the observer has %d points", n)
	}
	// A row at a tick passed is dropped, and a row that leaves a column out keeps its value.
	if err := m.AddController(controller(t, 1500, 1, "someone else", Sapphire, 0, 0, 0, 0)); err != nil {
		t.Fatal(err)
	}
	if err := m.AddController(row(t, map[string]any{"tick": 2001, "entity_index": 1, "m_PlayerDataGlobal__m_iHeroDamage": 5100})); err != nil {
		t.Fatal(err)
	}
	if p.name != "Mr. Example!" || p.team != Amber || p.at(2001) != (stats{5100, 2, 5}) || p.at(1500) != (stats{2500, 1, 2}) {
		t.Errorf("player %+v at 1500 %+v, at 2001 %+v", p, p.at(1500), p.at(2001))
	}
	// Before its first row, a player's first totals.
	if p.at(10) != (stats{}) {
		t.Errorf("at 10: %+v", p.at(10))
	}
}

func TestObjectives(t *testing.T) {
	m := game(t)
	if n := len(m.bosses); n != 4 {
		t.Errorf("%d bosses kept, want 4", n)
	}
	for _, c := range []struct {
		from, to int64
		want     map[int64]int64
	}{
		{1000, 2000, map[int64]int64{Sapphire: 1, Amber: 2}},
		{1200, 1200, map[int64]int64{Sapphire: 1}},
		{1201, 1799, map[int64]int64{Amber: 1}},
		{1501, 1799, map[int64]int64{}},
	} {
		if got := m.objectives(c.from, c.to); fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("objectives(%d, %d) = %v, want %v", c.from, c.to, got, c.want)
		}
	}
}

func TestAnnotate(t *testing.T) {
	m := game(t)
	for _, c := range []struct {
		from, to int64
		texts    [3]string
	}{
		// Amber took more objectives over the whole match: its player.
		{1000, 2000, [3]string{"2k5a2o", "A_Mr. Example!", "0:00-0:31"}},
		// Sapphire took the only objective: Bot1 and Bot0 tie, and go to the name that sorts
		// first. Sapphire's player has none of Amber's objectives. What a player did at the
		// span's first tick counts: Bot0's assist at 1100.
		{1100, 1300, [3]string{"0k3a1o", "S_Bot0", "0:03-0:09"}},
		// Neither team took an objective: the most damage, with the assist at 1600.
		{1600, 1700, [3]string{"0k1a0o", "A_Mr. Example!", "0:18-0:21"}},
		// Nobody dealt hero damage in a span within a tick of the rows.
		{1610, 1690, [3]string{None, None, "0:19-0:21"}},
	} {
		a, err := m.Annotate(c.from, c.to)
		if err != nil {
			t.Errorf("Annotate(%d, %d): %v", c.from, c.to, err)
			continue
		}
		if got := a.Texts(); got != c.texts {
			t.Errorf("Annotate(%d, %d) gives %q, want %q", c.from, c.to, got, c.texts)
		}
	}
	for _, s := range [][2]int64{{999, 1500}, {1500, 2001}, {10, 20}} {
		if _, err := m.Annotate(s[0], s[1]); !IsOutside(err) {
			t.Errorf("Annotate(%d, %d) outside the rows: %v", s[0], s[1], err)
		}
	}
	if _, err := m.Annotate(1500, 1400); err == nil || IsOutside(err) {
		t.Errorf("a span that ends before it starts: %v", err)
	}
	if _, err := New().Annotate(1, 2); !IsOutside(err) {
		t.Errorf("a match with no rows: %v", err)
	}
}

func TestPrincipalWithKills(t *testing.T) {
	type did struct {
		name                   string
		team                   int64
		damage, kills, assists int64
	}
	// A trooper's kill of a Sapphire walker, which Amber takes, and of an Amber guardian, which
	// Sapphire takes: an objective counts for the team that took it, whoever killed it.
	amberTakes := map[string]any{"tick": 1500, "entity_killed": 300, "entity_killed_class": 29, "entity_killer": 3080, "objective_team": Sapphire}
	sapphireTakes := map[string]any{"tick": 1500, "entity_killed": 301, "entity_killed_class": 5, "entity_killer": 3080, "objective_team": Amber}
	for _, c := range []struct {
		why     string
		players []did
		bosses  []map[string]any
		want    [2]string
	}{
		{"a kill and no objective: the killing team's players with a kill or an assist, by damage",
			[]did{{"Tank", Amber, 900, 0, 0}, {"Killer", Amber, 100, 1, 0}, {"Helper", Amber, 300, 0, 1}, {"Big", Sapphire, 1000, 0, 0}},
			nil, [2]string{"0k1a0o", "A_Helper"}},
		{"a kill without hero damage still counts",
			[]did{{"Big", Sapphire, 1000, 0, 0}, {"Killer", Amber, 0, 1, 0}},
			nil, [2]string{"1k0a0o", "A_Killer"}},
		{"the team with more kills, though another dealt more damage",
			[]did{{"A1", Amber, 100, 1, 0}, {"A2", Amber, 200, 1, 1}, {"S1", Sapphire, 900, 1, 0}},
			nil, [2]string{"1k1a0o", "A_A2"}},
		{"as many kills on each team: either team's players with a kill or an assist",
			[]did{{"Tank", Amber, 900, 0, 0}, {"A1", Amber, 200, 1, 0}, {"S1", Sapphire, 400, 1, 0}},
			nil, [2]string{"1k0a0o", "S_S1"}},
		{"an assist without a kill counts too",
			[]did{{"Helper", Amber, 100, 0, 1}, {"Big", Sapphire, 900, 0, 0}},
			nil, [2]string{"0k1a0o", "A_Helper"}},
		{"an objective puts its team in focus, though the other got more kills, and its players with a kill count",
			[]did{{"Tank", Sapphire, 900, 0, 0}, {"Killer", Sapphire, 100, 1, 0}, {"Big", Amber, 1000, 2, 0}},
			[]map[string]any{sapphireTakes}, [2]string{"1k0a1o", "S_Killer"}},
		{"an objective's team where none of its players got a kill or an assist: its most damage",
			[]did{{"Tank", Amber, 500, 0, 0}, {"Low", Amber, 100, 0, 0}, {"S1", Sapphire, 900, 1, 0}},
			[]map[string]any{amberTakes}, [2]string{"0k0a1o", "A_Tank"}},
		{"nobody got a kill or an assist, or dealt hero damage",
			[]did{{"A1", Amber, 0, 0, 0}, {"S1", Sapphire, 0, 0, 0}},
			[]map[string]any{amberTakes}, [2]string{None, None}},
	} {
		m := New()
		syncs(m, 32, 2, -1)
		for _, r := range [][]byte{rules(t, 1000, false, "0700000000000000", 0, 1000), rules(t, 2000, false, "0700000000000000", 0, 1000)} {
			if err := m.AddRules(r); err != nil {
				t.Fatal(err)
			}
		}
		for i, p := range c.players {
			index := int64(i + 1)
			for _, r := range [][]byte{
				controller(t, 1000, index, p.name, p.team, 100+index, 0, 0, 0),
				controller(t, 2000, index, p.name, p.team, 100+index, p.damage, p.kills, p.assists),
			} {
				if err := m.AddController(r); err != nil {
					t.Fatal(err)
				}
			}
		}
		for _, b := range c.bosses {
			if err := m.AddBoss(row(t, b)); err != nil {
				t.Fatal(err)
			}
		}
		a, err := m.Annotate(1000, 2000)
		if err != nil {
			t.Fatalf("%s: %v", c.why, err)
		}
		if got := a.Texts(); [2]string{got[0], got[1]} != c.want {
			t.Errorf("%s: %q, want %q", c.why, got, c.want)
		}
	}
}

func TestTiebreak(t *testing.T) {
	for _, c := range []struct {
		s, o        stats
		name, oName string
		want        bool
	}{
		{stats{10, 0, 0}, stats{9, 5, 5}, "b", "a", true},
		{stats{10, 1, 0}, stats{10, 0, 5}, "b", "a", true},
		{stats{10, 1, 2}, stats{10, 1, 1}, "b", "a", true},
		{stats{10, 1, 1}, stats{10, 1, 1}, "a", "b", true},
		{stats{10, 1, 1}, stats{10, 1, 1}, "b", "a", false},
	} {
		if got := c.s.better(c.o, c.name, c.oName); got != c.want {
			t.Errorf("%+v %s better than %+v %s: %v", c.s, c.name, c.o, c.oName, got)
		}
	}
}
