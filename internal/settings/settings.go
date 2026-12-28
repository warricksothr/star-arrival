// Package settings keeps the player's choices in a JSON file.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Settings are the player's choices.
type Settings struct {
	// Size scales the title, in percent.
	Size int `json:"size"`
	// Height of the title above the bottom of the window, in percent.
	Height int `json:"height"`
	// Volume of the typing, in percent. 0 is off.
	Volume int `json:"volume"`
	// Cooldown is how long, in seconds, before a place shows again.
	Cooldown int `json:"cooldown_seconds"`
	// Recording keeps the overlay where a recording program can find it.
	Recording bool `json:"recording"`
	// Pictures saves a picture of the game with each title.
	Pictures bool `json:"pictures"`
}

// Default is what a new player gets.
var Default = Settings{Size: 100, Height: 28, Volume: 35, Cooldown: 60}

// Load reads the file. A missing file gives Default. So does a damaged one,
// with the error, and a value out of range is brought into it.
func Load(name string) (Settings, error) {
	b, err := os.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return Default, nil
	}
	if err != nil {
		return Default, err
	}
	s := Default
	if err := json.Unmarshal(b, &s); err != nil {
		return Default, fmt.Errorf("%s: %w", name, err)
	}
	s.Size = min(max(s.Size, 50), 200)
	s.Height = min(max(s.Height, 2), 80)
	s.Volume = min(max(s.Volume, 0), 100)
	s.Cooldown = min(max(s.Cooldown, 0), 3600)
	return s, nil
}

// Save replaces the file.
func (s Settings) Save(name string) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return err
	}
	tmp := name + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, name)
}
