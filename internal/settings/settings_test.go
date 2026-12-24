package settings

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Zker67/next-search-app/internal/update"
)

func TestSettings(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sub", "settings.json")
	if s, err := Load(file); err != nil || s.Hotkey != DefaultHotkey {
		t.Fatalf("defaults: %+v, %v", s, err)
	}
	for _, key := range []string{"Ctrl+Alt+S", ""} { // cleared stays cleared
		if err := Save(file, Settings{Hotkey: key, SearchHotkey: key}); err != nil {
			t.Fatal(err)
		}
		if s, err := Load(file); err != nil || s.Hotkey != key || s.SearchHotkey != key {
			t.Fatalf("read %+v, %v, want %q", s, err, key)
		}
	}
	// Written before there were updates.
	if err := os.WriteFile(file, []byte(`{"hotkey":"Ctrl+Alt+S"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err := Load(file); err != nil || s != (Settings{Hotkey: "Ctrl+Alt+S", SearchHotkey: DefaultSearchHotkey, UpdateCheck: update.Daily}) {
		t.Fatalf("older file: %+v, %v", s, err)
	}
	if err := os.WriteFile(file, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err := Load(file); err == nil || s.Hotkey != DefaultHotkey {
		t.Fatalf("damaged file: %+v, %v", s, err)
	}
}
