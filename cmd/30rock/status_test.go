package main

import (
	"errors"
	"testing"

	"github.com/regulad/30rock/internal/annotate"
	"github.com/regulad/30rock/internal/vmix"
)

func TestVMixLine(t *testing.T) {
	for _, c := range []struct {
		status vmixStatus
		line   string
		ok     bool
	}{
		{vmixStatus{}, "asking its API", false},
		{vmixStatus{asked: true, err: errors.New("refused")}, "its Web Controller isn't answering on port 8088", false},
		{vmixStatus{asked: true, state: vmix.State{Version: "30.0.0.38", Edition: "4K"}}, "vMix 30.0.0.38 (4K) is answering", true},
		{vmixStatus{asked: true, state: vmix.State{Version: "30.0.0.38"}}, "vMix 30.0.0.38 is answering", true},
	} {
		if line, ok := vmixLine(c.status); line != c.line || ok != c.ok {
			t.Errorf("vmixLine(%+v) = %q, %v, want %q, %v", c.status, line, ok, c.line, c.ok)
		}
	}
}

func TestSummarize(t *testing.T) {
	failed := errors.New("failed")
	well := followStatus{Status: annotate.Status{Stage: annotate.Following, Annotated: 3}, slide: true}
	with := func(f func(*followStatus)) followStatus {
		s := well
		f(&s)
		return s
	}
	for _, c := range []struct {
		match  uint64
		vmixOK bool
		follow followStatus
		line   string
		health health
	}{
		{0, true, well, "No match to follow", idle},
		{154493121, true, well, "Following match 154493121; 3 events annotated", following},
		{154493121, true, with(func(s *followStatus) { s.Annotated = 1 }), "Following match 154493121; 1 event annotated", following},
		{154493121, false, well, "Following match 154493121, but vMix isn't answering", trouble},
		{154493121, true, followStatus{slide: true}, "Getting match 154493121's broadcast from deadlock-api.com", following},
		{154493121, true, followStatus{Status: annotate.Status{SpectateErr: failed}},
			"Couldn't get match 154493121's broadcast from deadlock-api.com; trying again", trouble},
		{154493121, true, followStatus{Status: annotate.Status{Stage: annotate.Waiting}},
			"Waiting for match 154493121's broadcast to be ready", following},
		{154493121, true, with(func(s *followStatus) { s.slide = false }),
			"Following match 154493121, but srtrelay-sync-frontend isn't running", trouble},
		{154493121, true, with(func(s *followStatus) { s.ReplayErr = failed }),
			"Following match 154493121, but vMix's Replay isn't answering", trouble},
		{154493121, true, with(func(s *followStatus) { s.WriteErr = failed }),
			"Following match 154493121, but vMix's Replay refused an annotation", trouble},
		{154493121, true, with(func(s *followStatus) { s.Stuck = 2 }),
			"Following match 154493121, but vMix's Replay refused an annotation", trouble},
		{154493121, true, with(func(s *followStatus) { s.Lagging = true }),
			"Following match 154493121, but deadlock-api.com's live query isn't answering", trouble},
		{154493121, true, with(func(s *followStatus) { s.Stage = annotate.Ended }),
			"Match 154493121's broadcast has ended; 3 events annotated", following},
	} {
		line, h := summarize(c.match, c.vmixOK, c.follow)
		if line != c.line || h != c.health {
			t.Errorf("summarize(%d, %v, %+v) = %q, %v, want %q, %v", c.match, c.vmixOK, c.follow, line, h, c.line, c.health)
		}
		// The tray's tooltip takes 127 characters, with title + ": " before the line.
		if n := len(title) + 2 + len(line); n > 127 {
			t.Errorf("the tooltip of %q is %d characters", line, n)
		}
	}
}
