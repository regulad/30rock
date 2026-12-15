// Package vmix asks vMix's API for its state, as srtrelay-sync-frontend's internal/vmix does.
package vmix

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"time"
)

// apiURL is vMix's API, at its Web Controller's default port, which answers its state as XML.
const apiURL = "http://127.0.0.1:8088/api"

// apiTimeout is how long 30rock waits for vMix's API to answer.
const apiTimeout = 3 * time.Second

// State is what 30rock reads of vMix's state: its version and edition.
type State struct {
	XMLName xml.Name `xml:"vmix"`
	Version string   `xml:"version"`
	Edition string   `xml:"edition"`
}

// Ask is vMix's state, as its API gives it.
func Ask() (State, error) {
	return ask(apiURL)
}

func ask(url string) (State, error) {
	client := http.Client{Timeout: apiTimeout}
	resp, err := client.Get(url)
	if err != nil {
		return State{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return State{}, fmt.Errorf("it answered %s", resp.Status)
	}
	var s State
	if err := xml.NewDecoder(resp.Body).Decode(&s); err != nil {
		return State{}, err
	}
	return s, nil
}
