package match

import (
	"encoding/json"
	"sort"
)

// ControllersQuery is the live query of the players' controllers: each one's name, team and
// hero's pawn, and its running totals of the player's hero damage, kills and assists, which
// m_PlayerDataGlobal carries (the schema of match 154701651).
const ControllersQuery = `SELECT tick, entity_index, "m_iszPlayerName", "m_iTeamNum", "m_hHeroPawn", ` +
	`"m_PlayerDataGlobal__m_iHeroDamage", "m_PlayerDataGlobal__m_iPlayerKills", ` +
	`"m_PlayerDataGlobal__m_iPlayerAssists" FROM CCitadelPlayerController`

// controllerRow is a row of ControllersQuery. A column that's null is left out of the row.
type controllerRow struct {
	Tick     int64   `json:"tick"`
	Index    *int64  `json:"entity_index"`
	Name     *string `json:"m_iszPlayerName"`
	Team     *int64  `json:"m_iTeamNum"`
	HeroPawn *int64  `json:"m_hHeroPawn"`
	Damage   *int64  `json:"m_PlayerDataGlobal__m_iHeroDamage"`
	Kills    *int64  `json:"m_PlayerDataGlobal__m_iPlayerKills"`
	Assists  *int64  `json:"m_PlayerDataGlobal__m_iPlayerAssists"`
}

// stats are a player's running totals, or what they did over a span.
type stats struct{ damage, kills, assists int64 }

func (s stats) minus(o stats) stats {
	return stats{max(s.damage-o.damage, 0), max(s.kills-o.kills, 0), max(s.assists-o.assists, 0)}
}

// better reports whether s, by the player named name, beats o, by the player named oName: more
// hero damage, then more kills, then more assists, then the name that sorts first.
func (s stats) better(o stats, name, oName string) bool {
	switch {
	case s.damage != o.damage:
		return s.damage > o.damage
	case s.kills != o.kills:
		return s.kills > o.kills
	case s.assists != o.assists:
		return s.assists > o.assists
	}
	return name < oName
}

// statsAt is a player's totals as of tick.
type statsAt struct {
	tick int64
	stats
}

// player is a controller: its player's name and team, its hero's pawn's index, the latest tick
// of its rows, and its totals at each tick they changed.
type player struct {
	name   string
	team   int64
	pawn   int64
	last   int64
	totals []statsAt
}

// at is the player's totals at tick, the latest at or before it, or their first where tick is
// before them.
func (p *player) at(tick int64) stats {
	if len(p.totals) == 0 {
		return stats{}
	}
	i := sort.Search(len(p.totals), func(i int) bool { return p.totals[i].tick > tick })
	return p.totals[max(i-1, 0)].stats
}

// AddController adds a row of ControllersQuery.
func (m *Match) AddController(raw []byte) error {
	var r controllerRow
	if err := json.Unmarshal(raw, &r); err != nil {
		return err
	}
	if r.Index == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.players[*r.Index]
	if p == nil {
		p = &player{pawn: -1}
		m.players[*r.Index] = p
	} else if r.Tick <= p.last {
		return nil
	}
	m.controllersSpan.add(r.Tick)
	p.last = r.Tick
	if r.Name != nil {
		p.name = *r.Name
	}
	if r.Team != nil {
		p.team = *r.Team
	}
	if r.HeroPawn != nil {
		p.pawn = entityIndex(*r.HeroPawn)
	}
	s := stats{}
	if n := len(p.totals); n > 0 {
		s = p.totals[n-1].stats
	}
	next := s
	if r.Damage != nil {
		next.damage = *r.Damage
	}
	if r.Kills != nil {
		next.kills = *r.Kills
	}
	if r.Assists != nil {
		next.assists = *r.Assists
	}
	if len(p.totals) == 0 || next != s {
		p.totals = append(p.totals, statsAt{r.Tick, next})
	}
	return nil
}

// playerOfPawn is the player whose hero's pawn is the entity of index, or nil.
func (m *Match) playerOfPawn(index int64) *player {
	if index < 0 {
		return nil
	}
	for _, p := range m.players {
		if p.pawn == index {
			return p
		}
	}
	return nil
}
