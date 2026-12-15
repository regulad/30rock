// Package settings keeps what the operator configures, the match to follow, in settings.toml in
// 30rock's folder under the local app data folder.
package settings

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"
	"github.com/regulad/30rock/internal/files"
	"golang.org/x/sys/windows"
)

// Name is the folder 30rock keeps its files in, under the local app data folder.
const Name = "30rock"

// Settings is what the operator configures.
type Settings struct {
	// MatchID is the Deadlock match to follow, as deadlock-api.com and the game number it, or 0
	// for none.
	MatchID uint64 `toml:"match_id,omitempty"`
}

// Default is the settings until the operator saves any: no match.
func Default() Settings {
	return Settings{}
}

// Dir is the folder 30rock keeps its files in, which it makes if it has to.
func Dir() (string, error) {
	local, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, windows.KF_FLAG_CREATE)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(local, Name)
	return dir, os.MkdirAll(dir, 0o700)
}

func path() (string, error) {
	dir, err := Dir()
	return filepath.Join(dir, "settings.toml"), err
}

// Load reads the settings, or gives the defaults if none were saved.
func Load() (Settings, error) {
	p, err := path()
	if err != nil {
		return Default(), err
	}
	return load(p)
}

func load(p string) (Settings, error) {
	b, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	} else if err != nil {
		return Default(), err
	}
	s := Default()
	if err := toml.Unmarshal(b, &s); err != nil {
		return Default(), err
	}
	return s, nil
}

// Save writes the settings, replacing the file whole, so that a failed write leaves the last
// settings as they were.
func Save(s Settings) error {
	p, err := path()
	if err != nil {
		return err
	}
	return save(p, s)
}

func save(p string, s Settings) error {
	b, err := toml.Marshal(s)
	if err != nil {
		return err
	}
	return files.Replace(p, b)
}
