package main

import (
	"errors"
	"testing"
	"time"

	"github.com/regulad/30rock/internal/pipe"
	"github.com/regulad/30rock/internal/vmix"
)

func TestPipeLine(t *testing.T) {
	now := time.Date(2026, 12, 12, 5, 4, 49, 0, time.UTC)
	for _, c := range []struct {
		status pipe.Status
		line   string
		ok     bool
	}{
		{pipe.Status{}, "not running, or its pipe isn't answering", false},
		{pipe.Status{Connected: true}, "connected, and waiting for its first line", false},
		{pipe.Status{Connected: true, Line: "2026-12-12 05:04:48.942Z-2s", At: now.Add(-time.Second / 60)},
			"frames rendered at 05:04:46.942Z, by its clock slide of -2s", true},
		{pipe.Status{Connected: true, Line: "2026-12-12 05:04:48.942Z-2s", At: now.Add(-5500 * time.Millisecond)},
			"connected, but its last line came 5 s ago: frames rendered at 05:04:46.942Z, by its clock slide of -2s", false},
		{pipe.Status{Connected: true, Line: "hello", At: now},
			`connected, but its line "hello" isn't one 30rock reads`, false},
		// Disconnected, it keeps its last line, which no longer counts.
		{pipe.Status{Line: "2026-12-12 05:04:48.942Z-2s", At: now, Err: errors.New("closed")},
			"not running, or its pipe isn't answering", false},
	} {
		if line, ok := pipeLine(c.status, now); line != c.line || ok != c.ok {
			t.Errorf("pipeLine(%+v) = %q, %v, want %q, %v", c.status, line, ok, c.line, c.ok)
		}
	}
}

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
	for _, c := range []struct {
		match          uint64
		pipeOK, vmixOK bool
		line           string
		health         health
	}{
		{0, true, true, "No match to follow", idle},
		{154493121, true, true, "Following match 154493121", following},
		{154493121, false, true, "Following match 154493121, but srtrelay-sync-frontend or vMix isn't answering", trouble},
		{154493121, true, false, "Following match 154493121, but srtrelay-sync-frontend or vMix isn't answering", trouble},
	} {
		if line, h := summarize(c.match, c.pipeOK, c.vmixOK); line != c.line || h != c.health {
			t.Errorf("summarize(%d, %v, %v) = %q, %v, want %q, %v", c.match, c.pipeOK, c.vmixOK, line, h, c.line, c.health)
		}
	}
	if got := broadcastLine(0); got != "no match: enter its ID above" {
		t.Errorf("broadcastLine(0) = %q", got)
	}
}
