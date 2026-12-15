package vmix

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Event is an event of Replay's, as /ReplayEventsAPI/ lists it (vMix's Replay API page,
// https://www.vmix.com/help30/ReplayAPI.html): the list it's in, its ID, shortened, its in and
// out points, as this computer's time of day when Replay recorded those frames, and each angle's
// text, from angle 1, for each camera the session uses.
type Event struct {
	List    int
	ID      int
	In, Out string
	Texts   []string
}

type eventsXML struct {
	XMLName xml.Name `xml:"events"`
	Lists   []struct {
		Number int `xml:"number,attr"`
		Events []struct {
			In    string   `xml:"inPoint"`
			Out   string   `xml:"outPoint"`
			Texts []string `xml:"description"`
			ID    string   `xml:"id"`
		} `xml:"event"`
	} `xml:"list"`
}

// Events is every event of Replay's, in every list.
func Events(ctx context.Context) ([]Event, error) {
	return events(ctx, base)
}

func events(ctx context.Context, base string) ([]Event, error) {
	var x eventsXML
	if err := getXML(ctx, base+"/ReplayEventsAPI/", &x); err != nil {
		return nil, err
	}
	return x.events()
}

func (x eventsXML) events() ([]Event, error) {
	var events []Event
	for _, l := range x.Lists {
		for _, e := range l.Events {
			id, err := strconv.Atoi(strings.TrimSpace(e.ID))
			if err != nil {
				return nil, fmt.Errorf("an event's ID %q: %w", e.ID, err)
			}
			events = append(events, Event{List: l.Number, ID: id, In: e.In, Out: e.Out, Texts: e.Texts})
		}
	}
	return events, nil
}

// replayXML is what 30rock reads of /ReplayAPI/: nowTimecode, Replay's last frame, as this
// computer's local time, to the millisecond, with no zone, as 2026-12-02T00:48:12.478.
type replayXML struct {
	XMLName xml.Name `xml:"replay"`
	Now     string   `xml:"nowTimecode"`
}

// Now is when Replay recorded its last frame, as /ReplayAPI/'s nowTimecode gives it, or the zero
// time where it has recorded none.
func Now(ctx context.Context) (time.Time, error) {
	return now(ctx, base)
}

func now(ctx context.Context, base string) (time.Time, error) {
	var x replayXML
	if err := getXML(ctx, base+"/ReplayAPI/", &x); err != nil {
		return time.Time{}, err
	}
	return parseNow(x.Now)
}

func parseNow(s string) (time.Time, error) {
	t, err := time.ParseInLocation("2006-01-02T15:04:05", strings.TrimSpace(s), time.Local)
	if err != nil {
		return time.Time{}, err
	}
	if t.Year() <= 1 {
		// 0001-01-01T00:00:00.000, which the page gives for a time it hasn't got.
		return time.Time{}, nil
	}
	return t, nil
}

// dayGrace is how far after ref a time of day may fall and still be on ref's day.
const dayGrace = time.Minute

// At is the instant of the time of day tod, as an event's in and out points give it, as
// 17:03:03.00, on ref's day, or the day before where that would be after ref: a point Replay
// recorded is at or before its last frame, less than a day before it.
func At(tod string, ref time.Time) (time.Time, error) {
	t, err := time.Parse("15:04:05", strings.TrimSpace(tod))
	if err != nil {
		return time.Time{}, err
	}
	y, m, d := ref.Date()
	at := time.Date(y, m, d, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), ref.Location())
	if at.After(ref.Add(dayGrace)) {
		at = time.Date(y, m, d-1, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), ref.Location())
	}
	return at, nil
}

// SetEventText asks vMix to set the text of the event's angle, from 1, through
// ReplaySetEventTextCameraByID, whose value is ID,Camera,Text (vMix's Shortcut Function
// Reference). In vMix 30.0.0.38 (AGENTS.md, "Annotating Replay"):
//   - The ID is read as a number, so it goes in decimal, without the zeros the session's list
//     pads it with, whose count differs between sessions. Event 0 can't be named: its ID changes
//     nothing.
//   - Only the first two commas split the value, so the text keeps its own.
//   - vMix answers 200 whether or not it changed anything, so a nil error says only that vMix
//     answered: what Events gives next says whether the text took.
func SetEventText(ctx context.Context, id, angle int, text string) error {
	return setEventText(ctx, base, id, angle, text)
}

func setEventText(ctx context.Context, base string, id, angle int, text string) error {
	value := fmt.Sprintf("%d,%d,%s", id, angle, text)
	resp, err := get(ctx, base+"/api/?Function=ReplaySetEventTextCameraByID&Value="+escape(value))
	if err != nil {
		return err
	}
	io.Copy(io.Discard, resp.Body)
	return resp.Body.Close()
}

// escape escapes s for a URL's query, with a space as %20, rather than the + that url.QueryEscape
// gives it.
func escape(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}
