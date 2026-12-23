// Package settings keeps what the user chose on this machine.
package settings

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// DefaultHotkey shows the window. Alt+Space belongs to the window menu and
// launchers, Ctrl+Space to input methods.
const DefaultHotkey = "Ctrl+Shift+Space"

type Settings struct {
	// Hotkey shows and hides the window from any app; "" for none.
	Hotkey string `json:"hotkey"`
}

// Load reads the settings, the defaults where there are none.
func Load(file string) (Settings, error) {
	s := Settings{Hotkey: DefaultHotkey}
	b, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &s)
	}
	if err != nil {
		return Settings{Hotkey: DefaultHotkey}, err
	}
	return s, nil
}

// Save writes them whole, or leaves the file as it was.
func Save(file string, s Settings) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}
