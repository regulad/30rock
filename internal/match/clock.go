package match

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
)

// RulesQuery is the live query of the game clock's fields, CCitadelGameRulesProxy's: the
// schema's CCitadelGameRules table gave a live match no rows (AGENTS.md, "The broadcast,
// parsed"). Its SQL folds unquoted names to lowercase, so the columns with capitals are quoted.
const RulesQuery = `SELECT tick, "m_pGameRules__m_bGamePaused", "m_pGameRules__m_eGameState", ` +
	`"m_pGameRules__m_flMatchClockAtLastUpdate", "m_pGameRules__m_nMatchClockUpdateTick" FROM CCitadelGameRulesProxy`

// rulesRow is a row of RulesQuery. A column that's null is left out of the row.
type rulesRow struct {
	Tick   int64           `json:"tick"`
	Paused *bool           `json:"m_pGameRules__m_bGamePaused"`
	State  json.RawMessage `json:"m_pGameRules__m_eGameState"`
	At     *float64        `json:"m_pGameRules__m_flMatchClockAtLastUpdate"`
	AtTick *float64        `json:"m_pGameRules__m_nMatchClockUpdateTick"`
}

// clockState is the game clock's fields as of tick: the game rules' m_bGamePaused,
// m_eGameState, m_flMatchClockAtLastUpdate (at) and m_nMatchClockUpdateTick (atTick), each the
// latest value at or before it (AGENTS.md, "The parser").
type clockState struct {
	tick   int64
	paused bool
	state  int64
	at     float64
	atTick float64
}

// statePregame is the game state that holds the clock, beside a pause (AGENTS.md, "The
// parser").
const statePregame = 6

// gameTime is the game clock at tick, in seconds, from the state at or before it: at while
// paused or in state 6, and otherwise at + max(tick - atTick, 0) * ti, ti being 1 / tps.
func (s clockState) gameTime(tick int64, tps float64) float64 {
	if s.paused || s.state == statePregame {
		return s.at
	}
	return s.at + max(float64(tick)-s.atTick, 0)/tps
}

// parseEnum reads an enum as the live query gives it, its bytes in hex, little-endian, so that
// "0700000000000000" is 7, or as a number.
func parseEnum(raw json.RawMessage) (int64, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '"' {
		return strconv.ParseInt(string(raw), 10, 64)
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return 0, err
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return 0, err
	}
	if len(b) > 8 {
		return 0, fmt.Errorf("the enum %q is longer than 8 bytes", s)
	}
	var full [8]byte
	copy(full[:], b)
	return int64(binary.LittleEndian.Uint64(full[:])), nil
}

// FormatClock is a game time as the HUD shows it, in whole minutes and seconds, as 12:31, with
// a minus before a time before the clock's 0, as -0:12. The seconds are truncated, toward 0.
func FormatClock(seconds float64) string {
	whole := int64(math.Trunc(seconds))
	sign := ""
	if seconds < 0 && whole != 0 {
		sign, whole = "-", -whole
	}
	return fmt.Sprintf("%s%d:%02d", sign, whole/60, whole%60)
}
