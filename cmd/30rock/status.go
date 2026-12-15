package main

import (
	"fmt"

	"github.com/regulad/30rock/internal/annotate"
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
	// following follows a match, and nothing stops it annotating.
	following
	// trouble follows a match, but something stops it annotating.
	trouble
)

// followStatus is how following the match goes: how the annotator is doing, and whether
// srtrelay-sync-frontend's pipe has given a clock slide.
type followStatus struct {
	annotate.Status
	slide bool
}

// summarize is the line that says how following the match goes, and how the tray shows 30rock.
// Its lines are short enough for the tray's tooltip, which takes 127 characters.
func summarize(match uint64, vmixOK bool, f followStatus) (string, health) {
	switch {
	case match == 0:
		return "No match to follow", idle
	case !vmixOK:
		return fmt.Sprintf("Following match %d, but vMix isn't answering", match), trouble
	case f.Stage == annotate.Spectating && f.SpectateErr != nil:
		return fmt.Sprintf("Couldn't get match %d's broadcast from deadlock-api.com; trying again", match), trouble
	case f.Stage == annotate.Spectating:
		return fmt.Sprintf("Getting match %d's broadcast from deadlock-api.com", match), following
	case f.Stage == annotate.Waiting:
		return fmt.Sprintf("Waiting for match %d's broadcast to be ready", match), following
	case !f.slide:
		return fmt.Sprintf("Following match %d, but srtrelay-sync-frontend isn't running", match), trouble
	case f.ReplayErr != nil:
		return fmt.Sprintf("Following match %d, but vMix's Replay isn't answering", match), trouble
	case f.WriteErr != nil || f.Stuck > 0:
		return fmt.Sprintf("Following match %d, but vMix's Replay refused an annotation", match), trouble
	case f.Lagging:
		return fmt.Sprintf("Following match %d, but deadlock-api.com's live query isn't answering", match), trouble
	case f.Stage == annotate.Ended:
		return fmt.Sprintf("Match %d's broadcast has ended; %s", match, annotated(f.Annotated)), following
	}
	return fmt.Sprintf("Following match %d; %s", match, annotated(f.Annotated)), following
}

// annotated says how many of Replay's events the broadcast covers.
func annotated(n int) string {
	if n == 1 {
		return "1 event annotated"
	}
	return fmt.Sprintf("%d events annotated", n)
}
