package main

import (
	"errors"
	"testing"

	"github.com/regulad/30rock/internal/annotate"
	"github.com/regulad/30rock/internal/vmix"
)

func TestVMixLine(t *testing.T) {
	failed := errors.New("failed")
	answering := vmixStatus{asked: true, state: vmix.State{Version: "30.0.0.38", Edition: "4K"}}
	followed := followStatus{following: true}
	for _, c := range []struct {
		status vmixStatus
		follow followStatus
		line   string
		health health
	}{
		{vmixStatus{}, followStatus{}, "Asking vMix's API", trouble},
		{vmixStatus{asked: true, err: failed}, followStatus{}, "vMix's Web Controller isn't answering on port 8088", trouble},
		{answering, followStatus{}, "vMix 30.0.0.38 (4K) is answering", following},
		{vmixStatus{asked: true, state: vmix.State{Version: "30.0.0.38"}}, followStatus{}, "vMix 30.0.0.38 is answering", following},
		{answering, followStatus{Status: annotate.Status{ReplayErr: failed}, following: true},
			"vMix 30.0.0.38 (4K) is answering, but its Replay isn't", trouble},
		{answering, followStatus{Status: annotate.Status{WriteErr: failed}, following: true},
			"vMix 30.0.0.38 (4K) is answering, but its Replay refused an annotation", trouble},
		{answering, followStatus{Status: annotate.Status{Stuck: 2}, following: true},
			"vMix 30.0.0.38 (4K) is answering, but its Replay refused an annotation", trouble},
		// Replay's errors are a followed match's only.
		{answering, followStatus{Status: annotate.Status{ReplayErr: failed}}, "vMix 30.0.0.38 (4K) is answering", following},
		{answering, followed, "vMix 30.0.0.38 (4K) is answering", following},
	} {
		if line, h := vmixLine(c.status, c.follow); line != c.line || h != c.health {
			t.Errorf("vmixLine(%+v, %+v) = %q, %v, want %q, %v", c.status, c.follow, line, h, c.line, c.health)
		}
	}
}

func TestMatchLine(t *testing.T) {
	failed := errors.New("failed")
	well := followStatus{Status: annotate.Status{Stage: annotate.Following, Annotated: 3}, following: true, slide: true}
	with := func(f func(*followStatus)) followStatus {
		s := well
		f(&s)
		return s
	}
	for _, c := range []struct {
		follow followStatus
		line   string
		health health
	}{
		{followStatus{}, "Not following a match", idle},
		{well, "Following match 154493121; 3 events annotated", following},
		{with(func(s *followStatus) { s.Annotated = 1 }), "Following match 154493121; 1 event annotated", following},
		// vMix's troubles are its own line's.
		{with(func(s *followStatus) { s.ReplayErr = failed }), "Following match 154493121; 3 events annotated", following},
		{followStatus{following: true, slide: true}, "Getting match 154493121's broadcast from deadlock-api.com", following},
		{followStatus{Status: annotate.Status{SpectateErr: failed}, following: true},
			"Couldn't get match 154493121's broadcast from deadlock-api.com; trying again", trouble},
		{followStatus{Status: annotate.Status{Stage: annotate.Waiting}, following: true},
			"Waiting for match 154493121's broadcast to be ready", following},
		{with(func(s *followStatus) { s.slide = false }),
			"Following match 154493121, but srtrelay-sync-frontend isn't running", trouble},
		{with(func(s *followStatus) { s.Lagging = true }),
			"Following match 154493121, but deadlock-api.com's live query isn't answering", trouble},
		{with(func(s *followStatus) { s.Stage = annotate.Ended }),
			"Match 154493121's broadcast has ended; 3 events annotated", following},
	} {
		line, h := matchLine(154493121, c.follow)
		if line != c.line || h != c.health {
			t.Errorf("matchLine(%+v) = %q, %v, want %q, %v", c.follow, line, h, c.line, c.health)
		}
		// The tray's tooltip takes 127 characters, with title + ": " before the line.
		if n := len(title) + 2 + len(line); n > 127 {
			t.Errorf("the tooltip of %q is %d characters", line, n)
		}
	}
}

func TestTray(t *testing.T) {
	for _, c := range []struct {
		match, vmix health
		line        string
		health      health
	}{
		{idle, trouble, "match", idle},
		{following, following, "match", following},
		{following, trouble, "vmix", trouble},
		{trouble, trouble, "match", trouble},
		{trouble, following, "match", trouble},
	} {
		if line, h := tray("match", c.match, "vmix", c.vmix); line != c.line || h != c.health {
			t.Errorf("tray(%v, %v) = %q, %v, want %q, %v", c.match, c.vmix, line, h, c.line, c.health)
		}
	}
}
