package main

import (
	"fmt"
	"math"
	"time"

	"github.com/regulad/30rock/internal/pipe"
	"github.com/regulad/30rock/internal/vmix"
)

// staleAfter is how long after srtrelay-sync-frontend's last line its line counts as stale: it
// writes about 60 a second.
const staleAfter = 2 * time.Second

// pipeLine is srtrelay-sync-frontend's status line, from what the pipe's reader has read at now,
// and whether it's well.
func pipeLine(s pipe.Status, now time.Time) (string, bool) {
	switch {
	case !s.Connected:
		return "not running, or its pipe isn't answering", false
	case s.Line == "":
		return "connected, and waiting for its first line", false
	}
	at, slide, err := pipe.Parse(s.Line)
	if err != nil {
		return fmt.Sprintf("connected, but its line %q isn't one 30rock reads", s.Line), false
	}
	line := fmt.Sprintf("frames rendered at %s, by its clock slide of %s", at.Add(slide).Format("15:04:05.000Z"), slide)
	if age := now.Sub(s.At); age > staleAfter {
		return fmt.Sprintf("connected, but its last line came %.0f s ago: %s", math.Floor(age.Seconds()), line), false
	}
	return line, true
}

// vmixStatus is what asking vMix's API last gave.
type vmixStatus struct {
	asked bool
	state vmix.State
	err   error
}

// vmixLine is vMix's status line, and whether it's well.
func vmixLine(s vmixStatus) (string, bool) {
	switch {
	case !s.asked:
		return "asking its API", false
	case s.err != nil:
		return "its Web Controller isn't answering on port 8088", false
	case s.state.Edition != "":
		return fmt.Sprintf("vMix %s (%s) is answering", s.state.Version, s.state.Edition), true
	}
	return fmt.Sprintf("vMix %s is answering", s.state.Version), true
}

// broadcastLine is the match's broadcast's status line.
func broadcastLine(match uint64) string {
	if match == 0 {
		return "no match: enter its ID above"
	}
	return fmt.Sprintf("match %d, whose broadcast this version of 30rock doesn't read", match)
}

// health is how the tray icon shows 30rock.
type health int

const (
	// idle has no match to follow.
	idle health = iota
	// following has a match, and srtrelay-sync-frontend and vMix are answering.
	following
	// trouble has a match, and srtrelay-sync-frontend or vMix isn't answering.
	trouble
)

// summarize is the line beside the button that sets the match, and how the tray shows 30rock.
func summarize(match uint64, pipeOK, vmixOK bool) (string, health) {
	switch {
	case match == 0:
		return "No match to follow", idle
	case pipeOK && vmixOK:
		return fmt.Sprintf("Following match %d", match), following
	}
	return fmt.Sprintf("Following match %d, but srtrelay-sync-frontend or vMix isn't answering", match), trouble
}
