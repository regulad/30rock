package vmix

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// eventsExample is vMix's example of what /ReplayEventsAPI/ gives, from its Replay API page
// (https://www.vmix.com/help30/ReplayAPI.html, read 2026-12-15).
const eventsExample = `<events>
<list number="1" name="">
<event>
<inPoint>17:03:03.00</inPoint>
<outPoint>17:03:19.35</outPoint>
<description>-</description>
<description>-</description>
<description>Air Balloons</description>
<selectedAngles>False</selectedAngles>
<selectedAngles>False</selectedAngles>
<selectedAngles>True</selectedAngles>
<id>2</id>
<speed>-1</speed>
</event>
<event>
<inPoint>02:10:20.75</inPoint>
<outPoint>02:10:21.55</outPoint>
<description>-</description>
<description>-</description>
<description>-</description>
<selectedAngles>False</selectedAngles>
<selectedAngles>True</selectedAngles>
<selectedAngles>False</selectedAngles>
<id>0</id>
<speed>-1</speed>
</event>
</list>
<list number="2" name=""/>
<list number="3" name=""/>
<list number="20" name=""/>
</events>`

// replayExample is the start of vMix's example of what /ReplayAPI/ gives, from the same page.
const replayExample = `<replay live="False" recording="False" channelMode="AB" events="1" eventsA="1" eventsB="1" camera="2" cameraA="2" cameraB="1" speed="1" speedA="1" speedB="1">
<timecode>2026-11-24T02:10:23.039</timecode>
<timecodeA>2026-11-24T02:10:23.039</timecodeA>
<timecodeB>0001-01-01T00:00:00.000</timecodeB>
<nowTimecode>2026-12-02T00:48:12.478</nowTimecode>
<channel name="A"><events>1</events><playing>False</playing><camera>2</camera><id>0000</id><timecode>02:10:23.03</timecode></channel>
</replay>`

func TestEvents(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ReplayEventsAPI/":
			w.Write([]byte(eventsExample))
		case "/ReplayAPI/":
			w.Write([]byte(replayExample))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	got, err := events(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	want := `[{1 2 17:03:03.00 17:03:19.35 [- - Air Balloons]} {1 0 02:10:20.75 02:10:21.55 [- - -]}]`
	if s := fmt.Sprint(got); s != want {
		t.Errorf("events %s, want %s", s, want)
	}
	n, err := now(context.Background(), server.URL)
	if want := time.Date(2026, 12, 2, 0, 48, 12, 478_000_000, time.Local); err != nil || !n.Equal(want) {
		t.Errorf("now %v, %v, want %v", n, err, want)
	}
	// Another program's page isn't taken for Replay's.
	if _, err := events(context.Background(), server.URL+"/elsewhere"); err == nil {
		t.Error("a 404 was taken for Replay's events")
	}
}

func TestParseNow(t *testing.T) {
	if n, err := parseNow("0001-01-01T00:00:00.000"); err != nil || !n.IsZero() {
		t.Errorf("no frame yet: %v, %v", n, err)
	}
	if _, err := parseNow("02:10:23.03"); err == nil {
		t.Error("took a time with no date")
	}
}

func TestAt(t *testing.T) {
	ref := time.Date(2026, 12, 2, 0, 48, 12, 478_000_000, time.Local)
	for _, c := range []struct {
		tod  string
		want time.Time
	}{
		{"00:48:12.47", time.Date(2026, 12, 2, 0, 48, 12, 470_000_000, time.Local)},
		{"00:00:00.00", time.Date(2026, 12, 2, 0, 0, 0, 0, time.Local)},
		// Up to a minute after Replay's last frame, the same day.
		{"00:49:00.00", time.Date(2026, 12, 2, 0, 49, 0, 0, time.Local)},
		// Later in the day than its last frame: the day before, past midnight.
		{"23:59:50.25", time.Date(2026, 12, 1, 23, 59, 50, 250_000_000, time.Local)},
		{"17:03:03.00", time.Date(2026, 12, 1, 17, 3, 3, 0, time.Local)},
	} {
		if got, err := At(c.tod, ref); err != nil || !got.Equal(c.want) {
			t.Errorf("At(%q) = %v, %v, want %v", c.tod, got, err, c.want)
		}
	}
	if _, err := At("17:03", ref); err == nil {
		t.Error("took a time without its seconds")
	}
}

func TestSetEventText(t *testing.T) {
	var function, value string
	var hasValue bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/" {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		function, value = q.Get("Function"), q.Get("Value")
		_, hasValue = q["Value"]
		// What vMix 30.0.0.38 answers, whether or not anything changed.
		w.Write([]byte("Function completed successfully."))
	}))
	defer server.Close()
	for _, c := range []struct {
		id, angle int
		text      string
		value     string
	}{
		// The ID in decimal, as vMix reads it; the text as it is, commas, spaces and UTF-8 too:
		// Japanese for Japan, and an e with a diaeresis.
		{11, 3, "A_Mr. Example!", "11,3,A_Mr. Example!"},
		{2, 4, "12:31-12:45", "2,4,12:31-12:45"},
		{1234, 2, "a,b \u65e5\u672c \u00eb +%", "1234,2,a,b \u65e5\u672c \u00eb +%"},
		{5, 2, "", "5,2,"},
	} {
		if err := setEventText(context.Background(), server.URL, c.id, c.angle, c.text); err != nil {
			t.Fatal(err)
		}
		if function != "ReplaySetEventTextCameraByID" || value != c.value || !hasValue {
			t.Errorf("SetEventText(%d, %d, %q) asked %q with %q", c.id, c.angle, c.text, function, value)
		}
	}
	if err := setEventText(context.Background(), server.URL+"/elsewhere", 1, 2, "x"); err == nil {
		t.Error("a 404 was taken for a write")
	}
}

func TestEscape(t *testing.T) {
	// A space as %20, not the + that url.QueryEscape gives, and a + as %2B.
	if got := escape("11,3,A_Mr. Example! +"); got != "11%2C3%2CA_Mr.%20Example%21%20%2B" {
		t.Errorf("escape = %q", got)
	}
}
