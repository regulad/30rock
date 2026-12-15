// Package vmix asks vMix's API for its state, as srtrelay-sync-frontend's internal/vmix does, and
// reads and writes the events of its Replay (AGENTS.md, "Annotating Replay").
package vmix

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"time"
)

// base is vMix's Web Controller, at its default port, which answers its API.
const base = "http://127.0.0.1:8088"

// apiTimeout is how long 30rock waits for vMix's API to answer.
const apiTimeout = 3 * time.Second

var client = http.Client{Timeout: apiTimeout}

// State is what 30rock reads of vMix's state: its version and edition.
type State struct {
	XMLName xml.Name `xml:"vmix"`
	Version string   `xml:"version"`
	Edition string   `xml:"edition"`
}

// Ask is vMix's state, as its API gives it.
func Ask() (State, error) {
	return ask(base + "/api")
}

func ask(url string) (State, error) {
	var s State
	if err := getXML(context.Background(), url, &s); err != nil {
		return State{}, err
	}
	return s, nil
}

// getXML decodes what url answers into v, which names the root element it takes, so that
// another program's page isn't taken for vMix's.
func getXML(ctx context.Context, url string, v any) error {
	resp, err := get(ctx, url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return xml.NewDecoder(resp.Body).Decode(v)
}

// get is what url answers, where it's 200.
func get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("it answered %s", resp.Status)
	}
	return resp, nil
}
