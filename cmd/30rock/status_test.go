package main

import (
	"errors"
	"testing"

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
	for _, c := range []struct {
		match  uint64
		vmixOK bool
		line   string
		health health
	}{
		{0, true, "No match to follow", idle},
		{154493121, true, "Following match 154493121", following},
		{154493121, false, "Following match 154493121, but vMix isn't answering", trouble},
	} {
		if line, h := summarize(c.match, c.vmixOK); line != c.line || h != c.health {
			t.Errorf("summarize(%d, %v) = %q, %v, want %q, %v", c.match, c.vmixOK, line, h, c.line, c.health)
		}
	}
}
