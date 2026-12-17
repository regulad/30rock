package main

import (
	"fmt"

	"github.com/regulad/30rock/internal/annotate"
	"github.com/regulad/30rock/internal/vmix"
	"github.com/tailscale/walk"
)

// vmixStatus is what asking vMix's API last gave.
type vmixStatus struct {
	asked bool
	state vmix.State
	err   error
}

// health is how a status line, and the tray icon, show 30rock.
type health int

const (
	// idle follows no match: the match line shows no color, and the tray icon gray.
	idle health = iota
	// following is well.
	following
	// trouble is something that stops 30rock annotating.
	trouble
)

// lineColors are the colors of the window's status lines, by health: the tray icons' green and
// amber (icons/main.go), darkened so that text in them reads on the window's background. An idle
// line has the window's text color, which walk gives a color of 0.
var lineColors = map[health]walk.Color{
	following: walk.RGB(0x1a, 0x7f, 0x37),
	trouble:   walk.RGB(0x9a, 0x67, 0x00),
}

// followStatus is how following the match goes: how the annotator is doing, and whether
// srtrelay-sync-frontend's pipe has given a clock slide. A zero followStatus follows no match.
type followStatus struct {
	annotate.Status
	following bool
	slide     bool
}

// vmixLine is vMix's status line: its API, and, while 30rock follows a match, its Replay. It's
// never idle: it says how vMix is whether or not 30rock follows a match.
func vmixLine(s vmixStatus, f followStatus) (string, health) {
	switch {
	case !s.asked:
		return "Asking vMix's API", trouble
	case s.err != nil:
		return "vMix's Web Controller isn't answering on port 8088", trouble
	}
	name := "vMix " + s.state.Version
	if s.state.Edition != "" {
		name += " (" + s.state.Edition + ")"
	}
	switch {
	case f.following && f.ReplayErr != nil:
		return name + " is answering, but its Replay isn't", trouble
	case f.following && (f.WriteErr != nil || f.Stuck > 0):
		return name + " is answering, but its Replay refused an annotation", trouble
	}
	return name + " is answering", following
}

// matchLine is the line that says how following the match goes, idle until Start/Restart starts
// following it, and after Stop. Its lines are short enough for the tray's tooltip, which takes
// 127 characters.
func matchLine(match uint64, f followStatus) (string, health) {
	switch {
	case !f.following:
		return "Not following a match", idle
	case f.Stage == annotate.Spectating && f.SpectateErr != nil:
		return fmt.Sprintf("Couldn't get match %d's broadcast from deadlock-api.com; trying again", match), trouble
	case f.Stage == annotate.Spectating:
		return fmt.Sprintf("Getting match %d's broadcast from deadlock-api.com", match), following
	case f.Stage == annotate.Waiting:
		return fmt.Sprintf("Waiting for match %d's broadcast to be ready", match), following
	case !f.slide:
		return fmt.Sprintf("Following match %d, but srtrelay-sync-frontend isn't running", match), trouble
	case f.Lagging:
		return fmt.Sprintf("Following match %d, but deadlock-api.com's live query isn't answering", match), trouble
	case f.Stage == annotate.Ended:
		return fmt.Sprintf("Match %d's broadcast has ended; %s", match, annotated(f.Annotated)), following
	}
	return fmt.Sprintf("Following match %d; %s", match, annotated(f.Annotated)), following
}

// tray is how the tray shows 30rock, from the two lines: idle while it follows no match, and
// otherwise the worse of the two, with the line in trouble as its tooltip, the match's first.
func tray(matchText string, matchHealth health, vmixText string, vmixHealth health) (string, health) {
	switch {
	case matchHealth == idle:
		return matchText, idle
	case matchHealth == trouble:
		return matchText, trouble
	case vmixHealth == trouble:
		return vmixText, trouble
	}
	return matchText, following
}

// annotated says how many of Replay's events the broadcast covers.
func annotated(n int) string {
	if n == 1 {
		return "1 event annotated"
	}
	return fmt.Sprintf("%d events annotated", n)
}
