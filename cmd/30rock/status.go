package main

import (
	"fmt"

	"github.com/regulad/30rock/internal/vmix"
)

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

// health is how the tray icon shows 30rock.
type health int

const (
	// idle has no match to follow.
	idle health = iota
	// following has a match, and vMix is answering.
	following
	// trouble has a match, and vMix isn't answering.
	trouble
)

// summarize is the line beside the button that sets the match, and how the tray shows 30rock.
func summarize(match uint64, vmixOK bool) (string, health) {
	switch {
	case match == 0:
		return "No match to follow", idle
	case vmixOK:
		return fmt.Sprintf("Following match %d", match), following
	}
	return fmt.Sprintf("Following match %d, but vMix isn't answering", match), trouble
}
