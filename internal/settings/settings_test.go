package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSettings(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sub", "settings.json")
	if s, err := Load(file); err != nil || s.Hotkey != DefaultHotkey {
		t.Fatalf("defaults: %+v, %v", s, err)
	}
	for _, key := range []string{"Ctrl+Alt+S", ""} { // cleared stays cleared
		if err := Save(file, Settings{Hotkey: key}); err != nil {
			t.Fatal(err)
		}
		if s, err := Load(file); err != nil || s.Hotkey != key {
			t.Fatalf("read %+v, %v, want %q", s, err, key)
		}
	}
	if err := os.WriteFile(file, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err := Load(file); err == nil || s.Hotkey != DefaultHotkey {
		t.Fatalf("damaged file: %+v, %v", s, err)
	}
}
