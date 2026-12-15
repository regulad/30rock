package match

import (
	"encoding/json"
	"sort"
)

// BossesQuery is the live query of the kills of the match's bosses and objectives.
const BossesQuery = `SELECT tick, entity_killed, entity_killed_class, entity_killer, objective_team FROM BossKilledEvent`

// bossRow is a row of BossesQuery. A column that's null is left out of the row.
type bossRow struct {
	Tick   int64  `json:"tick"`
	Killed *int64 `json:"entity_killed"`
	Class  *int64 `json:"entity_killed_class"`
	Killer *int64 `json:"entity_killer"`
	Team   *int64 `json:"objective_team"`
}

// boss is a kill of a boss or an objective: its row's fields, -1 for one left out. A stream
// opened again gives a kill again, which is the same boss.
type boss struct {
	tick, killed, class, killer, team int64
}

func orNone(v *int64) int64 {
	if v == nil {
		return -1
	}
	return *v
}

// AddBoss adds a row of BossesQuery.
func (m *Match) AddBoss(raw []byte) error {
	var r bossRow
	if err := json.Unmarshal(raw, &r); err != nil {
		return err
	}
	b := boss{r.Tick, orNone(r.Killed), orNone(r.Class), orNone(r.Killer), orNone(r.Team)}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.bossesSet[b] {
		return nil
	}
	m.bossesSet[b] = true
	i := sort.Search(len(m.bosses), func(i int) bool { return m.bosses[i].tick > b.tick })
	m.bosses = append(m.bosses, boss{})
	copy(m.bosses[i+1:], m.bosses[i:])
	m.bosses[i] = b
	return nil
}

// takenBy is the team that took the objective, or 0 where that isn't known. objective_team is
// the team that lost it: in match 154493121, every objective that a hero of team 2 killed said 3,
// and every one that a hero of team 3 killed said 2. A neutral boss says 4, and goes to its
// killer's team, where its killer is a hero.
func (m *Match) takenBy(b boss) int64 {
	switch b.team {
	case Amber:
		return Sapphire
	case Sapphire:
		return Amber
	case neutral:
		if p := m.playerOfPawn(entityIndex(b.killer)); p != nil && (p.team == Amber || p.team == Sapphire) {
			return p.team
		}
	}
	return 0
}

// objectives is how many objectives each team took from tick from to tick to, both included.
func (m *Match) objectives(from, to int64) map[int64]int64 {
	taken := map[int64]int64{}
	i := sort.Search(len(m.bosses), func(i int) bool { return m.bosses[i].tick >= from })
	for ; i < len(m.bosses) && m.bosses[i].tick <= to; i++ {
		if team := m.takenBy(m.bosses[i]); team != 0 {
			taken[team]++
		}
	}
	return taken
}
