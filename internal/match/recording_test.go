package match

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// recording is the directory test/measure/record-live.ps1 wrote, and read-live.ps1 read, that
// _30ROCK_RECORDING names, without which the tests that read one are skipped. A recording holds
// players' names, so none is in the repository.
func recording(t *testing.T) string {
	dir := os.Getenv("_30ROCK_RECORDING")
	if dir == "" {
		t.Skip("_30ROCK_RECORDING names no recording of record-live.ps1's")
	}
	return dir
}

// readSyncs adds each /sync of the recording that answered 200 to m.
func readSyncs(t *testing.T, dir string, m *Match) int {
	f, err := os.Open(filepath.Join(dir, "sync.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	n := 0
	scanner := bufio.NewScanner(f)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		var line struct {
			Status int             `json:"status"`
			Recv   string          `json:"recv"`
			Body   json.RawMessage `json:"body"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &line); err != nil {
			t.Fatal(err)
		}
		if line.Status != 200 {
			continue
		}
		var body struct {
			MaxTick int64   `json:"maxtick"`
			RcvAge  float64 `json:"rcvage"`
			TPS     float64 `json:"tps"`
		}
		if err := json.Unmarshal(line.Body, &body); err != nil {
			t.Fatal(err)
		}
		received, err := time.Parse(time.RFC3339Nano, line.Recv)
		if err != nil {
			t.Fatal(err)
		}
		m.AddSync(received, body.MaxTick, body.RcvAge, body.TPS)
		n++
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return n
}

// readQuery gives each row of the recording's query name to add, as the live query gave it,
// repeats included.
func readQuery(t *testing.T, dir, name string, add func([]byte) error) {
	f, err := os.Open(filepath.Join(dir, "query-"+name+".tsv"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		parts := strings.SplitN(scanner.Text(), "\t", 3)
		if len(parts) == 3 && parts[1] == "message" {
			if err := add([]byte(parts[2])); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
}

// TestRelayClockAgainstRecording holds the relay's clock to relay-clock.ps1's Get-TRelay, which
// it's a port of, over the recording's /sync answers.
func TestRelayClockAgainstRecording(t *testing.T) {
	dir := recording(t)
	pwsh, err := exec.LookPath("pwsh")
	if err != nil {
		t.Skip("no PowerShell 7 to run relay-clock.ps1")
	}
	m := New()
	readSyncs(t, dir, m)
	ticks := []int64{0, 1285, 1546, 3713, 10000, 20000, 30000, 40000, 50000, 55177, 60000}
	script, err := filepath.Abs(filepath.Join("..", "..", "test", "measure", "relay-clock.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	var list []string
	for _, n := range ticks {
		list = append(list, strconv.FormatInt(n, 10))
	}
	command := fmt.Sprintf(". '%s' -Dir '%s'; foreach ($n in %s) { (Get-TRelay $n).ToString('R', [Globalization.CultureInfo]::InvariantCulture) }",
		script, dir, strings.Join(list, ","))
	out, err := exec.Command(pwsh, "-NoProfile", "-NonInteractive", "-Command", command).Output()
	if err != nil {
		t.Fatalf("relay-clock.ps1: %v", err)
	}
	lines := strings.Fields(string(out))
	if len(lines) != len(ticks) {
		t.Fatalf("relay-clock.ps1 gave %q", out)
	}
	for i, n := range ticks {
		want, err := strconv.ParseFloat(lines[i], 64)
		if err != nil {
			t.Fatal(err)
		}
		m.mu.Lock()
		got, _ := m.relay.at(float64(n))
		m.mu.Unlock()
		if math.Abs(got-want) > 1e-5 {
			t.Errorf("t_relay(%d) = %.6f, relay-clock.ps1 gives %.6f", n, got, want)
		}
	}
}

// TestGameClockAgainstRecording holds the game clock at each kill of the recording's to the one
// read-live.ps1 gave in its summary.json, and the taking team of each objective a hero killed to
// the hero's team.
func TestGameClockAgainstRecording(t *testing.T) {
	dir := recording(t)
	m := New()
	readSyncs(t, dir, m)
	readQuery(t, dir, "rules", m.AddRules)
	readQuery(t, dir, "players", m.AddController)
	readQuery(t, dir, "bosses", m.AddBoss)

	b, err := os.ReadFile(filepath.Join(dir, "summary.json"))
	if err != nil {
		t.Fatal(err)
	}
	var summary struct {
		Kills []struct {
			Tick     int64  `json:"tick"`
			GameTime string `json:"game_time"`
		} `json:"kills"`
	}
	if err := json.Unmarshal(b, &summary); err != nil {
		t.Fatal(err)
	}
	if len(summary.Kills) == 0 {
		t.Fatal("summary.json has no kills")
	}
	for _, k := range summary.Kills {
		// read-live.ps1's Format-GameTime: m:ss.ff.
		minutes, seconds, _ := strings.Cut(strings.TrimPrefix(k.GameTime, "-"), ":")
		mm, err1 := strconv.ParseFloat(minutes, 64)
		ss, err2 := strconv.ParseFloat(seconds, 64)
		if err1 != nil || err2 != nil {
			t.Fatalf("the game time %q", k.GameTime)
		}
		want := mm*60 + ss
		if strings.HasPrefix(k.GameTime, "-") {
			want = -want
		}
		if got, ok := m.GameTime(k.Tick); !ok || math.Abs(got-want) > 0.0051 {
			t.Errorf("GameTime(%d) = %v, %v; read-live.ps1 gave %s", k.Tick, got, ok, k.GameTime)
		}
	}

	checked, neutral := 0, 0
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, b := range m.bosses {
		p := m.playerOfPawn(entityIndex(b.killer))
		if b.team == 4 {
			neutral++
		}
		if p == nil || (b.team != Amber && b.team != Sapphire) {
			continue
		}
		checked++
		if got := m.takenBy(b); got != p.team {
			t.Errorf("the objective at tick %d (class %d, objective_team %d) went to team %d, but its killer is of team %d",
				b.tick, b.class, b.team, got, p.team)
		}
	}
	t.Logf("%d objectives a hero killed checked; %d neutral bosses", checked, neutral)
	if checked == 0 {
		t.Error("no objective a hero killed")
	}
}
