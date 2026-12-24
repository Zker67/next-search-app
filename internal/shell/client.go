//go:build !android

package shell

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/Zker67/next-search-app/internal/update"
)

// The events the client sends to a page that draws the window.
var (
	desktopChanged = mygo.NewEvent[struct{}]("desktop:changed") // State gives something else
	openSettings   = mygo.NewEvent[struct{}]("desktop:open-settings")
	openSearch     = mygo.NewEvent[struct{}]("desktop:open-search")
)

const (
	// controlsWidth is what the window's three buttons take on Windows, until
	// the window tells.
	controlsWidth = 138
	// macTrafficLightsWidth is the fallback left inset on macOS before the
	// window reports the exact traffic-light width.
	macTrafficLightsWidth = 78
	// shellMark is on the page's own title bar. A site without it, such as
	// an older one, and the offline page get the native one.
	shellMark = `document.querySelector("[data-app-shell]") !== null`
	// recordingLimit ends a recording the page forgot.
	recordingLimit = 30 * time.Second
)

var (
	errHotkeyTaken       = errors.New("已被其他软件占用，请换一个")
	errHotkeyDuplicate   = errors.New("与另一个快捷键重复，请换一个")
	errHotkeyPlain       = defaultPlainHotkeyError()
	errHotkeyUnsupported = errors.New("不支持这个按键组合，请换一个")
	errChange            = errors.New("设置没有保存，请重试")
	errNotReady          = errors.New("窗口还没有准备好，请重试")
)

func defaultPlainHotkeyError() error {
	if runtime.GOOS == "darwin" {
		return errors.New("请加上 ⌘、Control 或 Option 键")
	}
	return errors.New("请加上 Ctrl、Alt 或 Win 键")
}

func defaultChromeInsets() (left, right float64) {
	if runtime.GOOS == "darwin" {
		return macTrafficLightsWidth, 0
	}
	return 0, controlsWidth
}

// preload marks the page as this client's before its own scripts run, so that
// its first paint has the app's layout. Android has no such mark.
func preload() string {
	left, right := defaultChromeInsets()
	mark, _ := json.Marshal(map[string]any{
		"version":  version(),
		"height":   titleBarHeight,
		"left":     left,
		"right":    right,
		"platform": runtime.GOOS,
	})
	return "window.__NEXT_SEARCH_CLIENT__=" + string(mark) + ";"
}

// lookForShell finds out whether the page that loaded draws the title bar.
func (d *desktop) lookForShell(p *mygo.Page) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	found, err := p.EvalContext(ctx, shellMark)
	if err != nil {
		return // another page is loading already
	}
	d.post(func() { d.webShell.Set(found == true) })
}

// openSettings shows the page's settings, or the native ones where the page
// has none.
func (d *desktop) openSettings() {
	if p, ready := d.listening(); ready && d.webShell.Peek() {
		d.report(openSettings.EmitPage(p, struct{}{}))
		return
	}
	d.settingsOpen.Set(true)
}

// changed has the page read State again.
func (d *desktop) changed() {
	if p, ready := d.listening(); ready {
		d.report(desktopChanged.EmitPage(p, struct{}{}))
	}
}

// Desktop is bound for the page as window.mygo's "Desktop.…", on desktops
// only. The page is a website: nothing it sends is taken as is.
type Desktop struct{ d *desktop }

// Chrome is the room the page leaves for the window's buttons, in the
// window's units; the page divides by its zoom.
type Chrome struct {
	Height   float64 `json:"height"`
	Left     float64 `json:"left"`
	Right    float64 `json:"right"`
	Zoom     float64 `json:"zoom"`
	Platform string  `json:"platform"`
}

// ClientState is what the page's settings show of this client.
type ClientState struct {
	Version           string `json:"version"`
	OpenAtLogin       bool   `json:"openAtLogin"`
	Hotkey            string `json:"hotkey"`      // as the user reads it; "" for none
	HotkeyError       string `json:"hotkeyError"` // why it does not work
	SearchHotkey      string `json:"searchHotkey"`
	SearchHotkeyError string `json:"searchHotkeyError"`
	UpdateCheck       string `json:"updateCheck"` // an update.Schedule
	CanUpdate         bool   `json:"canUpdate"`
	Checking          bool   `json:"checking"`
}

// ClientChange is what to change; the rest stays.
type ClientChange struct {
	OpenAtLogin  *bool   `json:"openAtLogin"`
	Hotkey       *string `json:"hotkey"` // "Ctrl+Shift+Space"; "" for none
	SearchHotkey *string `json:"searchHotkey"`
	UpdateCheck  *string `json:"updateCheck"`
}

// onMain runs fn on the main thread, where the view's state lives.
func onMain[T any](ctx context.Context, d *desktop, fn func() (T, error)) (T, error) {
	type result struct {
		v   T
		err error
	}
	var none T
	if d.ctx == nil {
		return none, errNotReady
	}
	done := make(chan result, 1)
	d.ctx.Post(func() {
		v, err := fn()
		done <- result{v, err}
	})
	select {
	case r := <-done:
		return r.v, r.err
	case <-ctx.Done():
		return none, ctx.Err()
	}
}

func (b *Desktop) Chrome(ctx context.Context) (Chrome, error) {
	return onMain(ctx, b.d, func() (Chrome, error) { return b.d.chrome(), nil })
}

func (d *desktop) chrome() Chrome {
	left, right := defaultChromeInsets()
	c := Chrome{Height: titleBarHeight, Left: left, Right: right, Zoom: 1, Platform: runtime.GOOS}
	if bar := d.ctx.TitleBar().Peek(); bar.Height > 0 {
		c.Height = max(float64(bar.Height), titleBarHeight)
		c.Left = float64(bar.Left)
		c.Right = float64(bar.Right)
	}
	if v := d.page.Peek(); v != nil {
		c.Zoom = cmp.Or(v.Page().ZoomFactor(), 1)
	}
	return c
}

func (b *Desktop) State(ctx context.Context) (ClientState, error) {
	return onMain(ctx, b.d, func() (ClientState, error) { return b.d.clientState(), nil })
}

func (d *desktop) clientState() ClientState {
	return ClientState{
		Version:           version(),
		OpenAtLogin:       d.atLogin,
		Hotkey:            d.summon.key.Peek().String(),
		HotkeyError:       d.summon.problem.Peek(),
		SearchHotkey:      d.search.key.Peek().String(),
		SearchHotkeyError: d.search.problem.Peek(),
		UpdateCheck:       d.schedule.Peek(),
		CanUpdate:         d.canUpdate,
		Checking:          d.update.Peek().Checking,
	}
}

// Change changes settings and returns what they are then.
func (b *Desktop) Change(ctx context.Context, c ClientChange) (ClientState, error) {
	return onMain(ctx, b.d, func() (ClientState, error) {
		err := b.d.change(c)
		return b.d.clientState(), err
	})
}

func (d *desktop) change(c ClientChange) error {
	if c.UpdateCheck != nil {
		v := update.Schedule(*c.UpdateCheck)
		if v.Valid() != v {
			return errChange
		}
		d.schedule.Set(string(v))
		d.updater.SetSchedule(v)
		d.saveSettings()
	}
	if c.OpenAtLogin != nil {
		d.setOpenAtLogin(*c.OpenAtLogin)
		if d.atLogin != *c.OpenAtLogin {
			return errChange
		}
		d.openAtLogin.Set(d.atLogin)
	}
	if c.Hotkey != nil {
		if err := d.changeHotkey(d.summon, *c.Hotkey); err != nil {
			return err
		}
	}
	if c.SearchHotkey != nil {
		return d.changeHotkey(d.search, *c.SearchHotkey)
	}
	return nil
}

// changeHotkey takes the shortcut the page recorded, or keeps the one before
// if it cannot be had.
func (d *desktop) changeHotkey(h *hotkey, accel string) error {
	defer d.stopRecording()
	key, err := ui.ParseKeyShortcut(accel)
	if err != nil {
		return errHotkeyUnsupported
	}
	isFunction := key.Key >= ui.KeyF1 && key.Key <= ui.KeyF12
	if !key.IsZero() && !isFunction && key.Mods&^ui.Shift == 0 {
		return errHotkeyPlain // it would take the key from every app
	}
	for _, other := range d.hotkeys() {
		if other != h && !key.IsZero() && other.key.Peek() == key {
			return errHotkeyDuplicate
		}
	}
	before := h.key.Peek()
	d.stopRecording()
	h.key.Set(key)
	d.registerHotkey(h)
	if h.problem.Peek() != "" {
		h.key.Set(before)
		d.registerHotkey(h)
		return errHotkeyTaken
	}
	d.saveSettings()
	return nil
}

func (d *desktop) isRecording() bool {
	return d.recording != nil
}

// RecordHotkey lets go of the global shortcuts while the page records another:
// the system would run it before the page sees the keys.
func (b *Desktop) RecordHotkey(ctx context.Context, on bool) error {
	_, err := onMain(ctx, b.d, func() (struct{}, error) {
		if on {
			b.d.startRecording()
		} else {
			b.d.stopRecording()
		}
		return struct{}{}, nil
	})
	return err
}

func (d *desktop) startRecording() {
	d.releaseHotkeys()
	if d.recording != nil {
		d.recording.Stop()
	}
	d.recording = time.AfterFunc(recordingLimit, func() { d.post(d.stopRecording) })
}

// stopRecording takes the global shortcuts back, also when the page went away
// or the user turned to another window.
func (d *desktop) stopRecording() {
	if d.recording == nil {
		return
	}
	d.recording.Stop()
	d.recording = nil
	d.registerHotkeys()
}

// CheckUpdate looks for a newer version now. What comes of it shows as ever:
// in a toast, or in the card at the bottom right.
func (b *Desktop) CheckUpdate(ctx context.Context) error {
	_, err := onMain(ctx, b.d, func() (struct{}, error) {
		if b.d.canUpdate && !b.d.update.Peek().Checking {
			b.d.checkNow()
		}
		return struct{}{}, nil
	})
	return err
}

// OpenReleases shows every version on GitHub.
func (b *Desktop) OpenReleases() {
	openExternal(update.Releases)
}
