package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.toml")
	if s, err := load(p); err != nil || s != Default() {
		t.Fatalf("missing file: %+v, %v", s, err)
	}
	want := Settings{MatchID: 154493121}
	if err := save(p, want); err != nil {
		t.Fatal(err)
	}
	got, err := load(p)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if entries, _ := os.ReadDir(filepath.Dir(p)); len(entries) != 1 {
		t.Errorf("left %d files beside the settings", len(entries)-1)
	}
}

// No match saves nothing for it, and a file without the key loads as no match.
func TestNoMatch(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.toml")
	if err := save(p, Default()); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(p); err != nil || len(b) != 0 {
		t.Errorf("saved %q, %v", b, err)
	}
	if s, err := load(p); err != nil || s.MatchID != 0 {
		t.Errorf("loaded %+v, %v", s, err)
	}
}

func TestLoadRefusesInvalidTOML(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.toml")
	if err := os.WriteFile(p, []byte("match_id = \"not a number\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err := load(p); err == nil || s != Default() {
		t.Errorf("loaded %+v, %v", s, err)
	}
}
