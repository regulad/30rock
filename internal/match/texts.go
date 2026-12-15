package match

import "fmt"

// None is an angle's text where the annotation has nothing for it: what Replay itself shows for
// an angle with no text (vMix's Replay API page).
const None = "-"

// teamPrefix is what goes before a player's name in angle 3, by their team.
var teamPrefix = map[int64]string{Amber: "A_", Sapphire: "S_"}

// Texts are the texts of an event's angles 2, 3 and 4, as Parker laid them out (AGENTS.md,
// "Annotating Replay"): the principal player's kills and assists and their team's objectives, as
// 2k1a1o; the principal player, as A_<name> or S_<name>; and the game clock at the span's first
// and last ticks, as 12:31-12:45. Angles 2 and 3 are None where there's no principal player.
func (a Annotation) Texts() [3]string {
	clock := FormatClock(a.From) + "-" + FormatClock(a.To)
	if a.Principal == nil {
		return [3]string{None, None, clock}
	}
	return [3]string{
		fmt.Sprintf("%dk%da%do", a.Kills, a.Assists, a.Objectives),
		teamPrefix[a.Principal.Team] + a.Principal.Name,
		clock,
	}
}
