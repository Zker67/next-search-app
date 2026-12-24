//go:build !android

package shell

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Zker67/next-search-app/internal/settings"
	"github.com/Zker67/next-search-app/internal/update"
)

func ptr[T any](v T) *T { return &v }

// newClient is a desktop with the default settings, whose global shortcuts
// are held here. Those in taken belong to another app.
func newClient(t *testing.T, taken ...string) (d *desktop, held map[string]bool) {
	t.Helper()
	d, held = newDesktop(), map[string]bool{}
	d.file = filepath.Join(t.TempDir(), "settings.json")
	d.register = func(accel string, _ func()) error {
		for _, other := range taken {
			if accel == other {
				return errors.New("taken")
			}
		}
		held[accel] = true
		return nil
	}
	d.unregister = func(accel string) { delete(held, accel) }
	d.summon.load(settings.DefaultHotkey, "")
	d.search.load("", "")
	d.registerHotkeys()
	return d, held
}

func TestPreloadMarksTheClient(t *testing.T) {
	mark, ok := strings.CutPrefix(preload(), "window.__NEXT_SEARCH_CLIENT__=")
	var got struct {
		Version             string
		Height, Left, Right float64
		Platform            string
	}
	if err := json.Unmarshal([]byte(strings.TrimSuffix(mark, ";")), &got); !ok || err != nil {
		t.Fatalf("%s: %v", preload(), err)
	}
	wantLeft, wantRight := defaultChromeInsets()
	if got.Version == "" || got.Height != titleBarHeight || got.Left != wantLeft || got.Right != wantRight || got.Platform != runtime.GOOS {
		t.Errorf("marks %+v", got)
	}
	if o := newDesktop().pageOptions(); o.PreloadScript != "" {
		t.Error("the options Android shares have the mark")
	}
}

func TestIsLoadCancelled(t *testing.T) {
	if !isLoadCancelled(9) || !isLoadCancelled(-999) {
		t.Error("must ignore WebView2 (9) and WKWebView (-999) cancelled loads")
	}
	if isLoadCancelled(-1) || isLoadCancelled(0) {
		t.Error("unexpected cancelled load code")
	}
}

func TestTitleBarOnlyWhereThePageHasNone(t *testing.T) {
	d := newDesktop()
	tt := ui.NewTester(d.view, 900, 600)
	if !tt.HasExactText(appName) {
		t.Fatal("no title bar over a page without one")
	}
	d.webShell.Set(true)
	tt.Advance(time.Second)
	if tt.HasExactText(appName) {
		t.Error("two title bars")
	}
	d.webShell.Set(false)
	tt.Advance(time.Second)
	if !tt.HasExactText(appName) {
		t.Error("the title bar does not come back")
	}
}

func TestChange(t *testing.T) {
	d, held := newClient(t)
	if err := d.change(ClientChange{UpdateCheck: ptr(string(update.Hourly)), Hotkey: ptr("Ctrl+Alt+J")}); err != nil {
		t.Fatal(err)
	}
	if s := d.clientState(); s.Hotkey != "Ctrl+Alt+J" || s.UpdateCheck != string(update.Hourly) {
		t.Errorf("state %+v", s)
	}
	if len(held) != 1 || !held["Ctrl+Alt+J"] {
		t.Errorf("holds %v", held)
	}
	if s, err := settings.Load(d.file); err != nil || s.UpdateCheck != update.Hourly || s.Hotkey != "Ctrl+Alt+J" {
		t.Errorf("saved %+v, %v", s, err)
	}
	if err := d.change(ClientChange{Hotkey: ptr("")}); err != nil || len(held) != 0 {
		t.Errorf("none: %v, holds %v", err, held)
	}
}

// The page writes the keys so (next-search, components/app-client/accelerator.ts).
func TestChangeTakesTheKeysThePageNames(t *testing.T) {
	d, held := newClient(t)
	for _, key := range strings.Fields("A 0 F5 Space Enter Tab Backspace Delete Home End PageUp PageDown Up Down Left Right - = , . /") {
		if err := d.change(ClientChange{Hotkey: ptr("Ctrl+Alt+Shift+Win+" + key)}); err != nil || len(held) != 1 {
			t.Errorf("%s: %v, holds %v", key, err, held)
		}
	}
	if err := d.change(ClientChange{Hotkey: ptr("F9")}); err != nil || !held["F9"] {
		t.Errorf("a function key alone: %v, holds %v", err, held)
	}
}

func TestChangeRefuses(t *testing.T) {
	const taken = "Ctrl+Alt+T"
	for _, c := range []struct {
		name   string
		change ClientChange
		want   error
	}{
		{"a schedule there is not", ClientChange{UpdateCheck: ptr("every-second")}, errChange},
		{"no schedule", ClientChange{UpdateCheck: ptr("")}, errChange},
		{"a plain key", ClientChange{Hotkey: ptr("K")}, errHotkeyPlain},
		{"a capital letter", ClientChange{Hotkey: ptr("Shift+K")}, errHotkeyPlain},
		{"no key", ClientChange{Hotkey: ptr("Ctrl+Nothing")}, errHotkeyUnsupported},
		{"another app's", ClientChange{Hotkey: ptr(taken)}, errHotkeyTaken},
	} {
		d, held := newClient(t, taken)
		before := d.clientState()
		if err := d.change(c.change); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", c.name, err)
		}
		if after := d.clientState(); after != before {
			t.Errorf("%s: state went from %+v to %+v", c.name, before, after)
		}
		if !held[settings.DefaultHotkey] || len(held) != 1 {
			t.Errorf("%s: holds %v", c.name, held)
		}
	}
}

func TestTheSearchHasItsOwnHotkey(t *testing.T) {
	d, held := newClient(t)
	d.register = func(accel string, _ func()) error {
		if held[accel] {
			return errors.New("taken")
		}
		held[accel] = true
		return nil
	}
	if err := d.change(ClientChange{SearchHotkey: ptr("Ctrl+Alt+J")}); err != nil {
		t.Fatal(err)
	}
	if !held[settings.DefaultHotkey] || !held["Ctrl+Alt+J"] || len(held) != 2 {
		t.Errorf("holds %v", held)
	}
	if s, err := settings.Load(d.file); err != nil || s.SearchHotkey != "Ctrl+Alt+J" || s.Hotkey != settings.DefaultHotkey {
		t.Errorf("saved %+v, %v", s, err)
	}
	if err := d.change(ClientChange{SearchHotkey: ptr(settings.DefaultHotkey)}); !errors.Is(err, errHotkeyDuplicate) {
		t.Errorf("both on the same keys: %v", err)
	}
	if s := d.clientState(); s.SearchHotkey != "Ctrl+Alt+J" || s.SearchHotkeyError != "" || len(held) != 2 {
		t.Errorf("state %+v, holds %v", s, held)
	}
	d.startRecording()
	if len(held) != 0 {
		t.Errorf("holds %v while recording", held)
	}
	d.stopRecording()
	if len(held) != 2 {
		t.Errorf("holds %v after", held)
	}
}

func TestRecordingGivesTheHotkeyBack(t *testing.T) {
	d, held := newClient(t)
	d.stopRecording() // none runs
	d.startRecording()
	d.startRecording()
	if len(held) != 0 {
		t.Fatalf("holds %v while recording", held)
	}
	d.stopRecording()
	if !held[settings.DefaultHotkey] || d.recording != nil {
		t.Errorf("holds %v after", held)
	}
	d.startRecording()
	if err := d.change(ClientChange{Hotkey: ptr("K")}); !errors.Is(err, errHotkeyPlain) {
		t.Fatalf("plain key during recording: %v", err)
	}
	if !held[settings.DefaultHotkey] || d.recording != nil {
		t.Errorf("validation failure must restore hotkeys: holds %v, recording=%v", held, d.recording != nil)
	}
	d.startRecording()
	if err := d.change(ClientChange{Hotkey: ptr("Ctrl+Alt+J")}); err != nil || len(held) != 1 || !held["Ctrl+Alt+J"] {
		t.Errorf("recorded: %v, holds %v", err, held)
	}
	d.stopRecording() // the page says so too, late
	if len(held) != 1 || !held["Ctrl+Alt+J"] {
		t.Errorf("holds %v", held)
	}
}

func TestSettingsWithoutThePage(t *testing.T) {
	d := newDesktop()
	d.webShell.Set(true) // loading: it does not listen yet
	d.openSettings()
	if !d.settingsOpen.Peek() {
		t.Error("no settings while the page cannot show them")
	}
}

func TestCleanQuickAction(t *testing.T) {
	valid := []QuickSearchAction{
		{Type: "navigate", Path: "/"},
		{Type: "navigate", Path: "/searches"},
		{Type: "navigate", Path: "/search/chat_1-a"},
		{Type: "ask", Question: "为什么天是蓝的", Mode: "think"},
		{Type: "settings", Tab: "client"},
		{Type: "new-chat"},
		{Type: "command", ID: "theme-dark"},
	}
	for _, a := range valid {
		if _, ok := cleanQuickAction(a); !ok {
			t.Errorf("expected valid: %+v", a)
		}
	}
	invalid := []QuickSearchAction{
		{Type: "navigate", Path: "https://evil.example"},
		{Type: "navigate", Path: "/api/secret"},
		{Type: "ask", Question: "   "},
		{Type: "ask", Question: "ok", Mode: "bad mode!"},
		{Type: "settings", Tab: "../etc"},
		{Type: "command", ID: ""},
		{Type: "eval", ID: "alert(1)"},
	}
	for _, a := range invalid {
		if _, ok := cleanQuickAction(a); ok {
			t.Errorf("expected invalid: %+v", a)
		}
	}
}
