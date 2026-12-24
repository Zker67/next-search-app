// Package settings keeps what the user chose on this machine.
package settings

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"github.com/Zker67/next-search-app/internal/update"
)

// DefaultHotkey shows the window. Alt+Space belongs to the window menu and
// launchers, Ctrl+Space to input methods, and Cmd+Space to Spotlight on macOS.
var DefaultHotkey = defaultHotkey()

// DefaultSearchHotkey shows the window with the cursor in its search.
var DefaultSearchHotkey = defaultSearchHotkey()

func defaultHotkey() string {
	if runtime.GOOS == "darwin" {
		return "Super+Shift+Space"
	}
	return "Ctrl+Shift+Space"
}

func defaultSearchHotkey() string {
	if runtime.GOOS == "darwin" {
		return "Super+Alt+F"
	}
	return "Ctrl+Alt+F"
}

type Settings struct {
	// Hotkey shows and hides the window from any app; "" for none.
	Hotkey string `json:"hotkey"`
	// SearchHotkey opens the search from any app; "" for none.
	SearchHotkey string `json:"searchHotkey"`
	// UpdateCheck is when to look for a newer version.
	UpdateCheck update.Schedule `json:"updateCheck"`
}

func defaults() Settings {
	return Settings{Hotkey: DefaultHotkey, SearchHotkey: DefaultSearchHotkey, UpdateCheck: update.Daily}
}

// Load reads the settings, the defaults where there are none.
func Load(file string) (Settings, error) {
	s := defaults()
	b, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &s)
	}
	if err != nil {
		return defaults(), err
	}
	s.UpdateCheck = s.UpdateCheck.Valid()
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
