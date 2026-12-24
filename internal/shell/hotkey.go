//go:build !android

package shell

import (
	"log"

	"github.com/egoist/mygo/ui"
)

// hotkey is a global shortcut the user can change. Main thread only.
type hotkey struct {
	name       string // as the user knows it
	run        func()
	key        *ui.Signal[ui.KeyShortcut]
	problem    *ui.Signal[string] // why it does not work, or ""
	registered string             // what the system has, or ""
}

func newHotkey(name string, run func()) *hotkey {
	return &hotkey{name: name, run: run, key: ui.NewSignal(ui.KeyShortcut{}), problem: ui.NewSignal("")}
}

// load takes the shortcut saved, or the default if it cannot be read.
func (h *hotkey) load(saved, standard string) {
	key, err := ui.ParseKeyShortcut(saved)
	if err != nil {
		log.Println("hotkey:", err)
		key, _ = ui.ParseKeyShortcut(standard)
	}
	h.key.Set(key)
}

func (d *desktop) hotkeys() []*hotkey { return []*hotkey{d.summon, d.search} }

func (d *desktop) registerHotkeys() {
	for _, h := range d.hotkeys() {
		d.registerHotkey(h)
	}
}

func (d *desktop) releaseHotkeys() {
	for _, h := range d.hotkeys() {
		d.releaseHotkey(h)
	}
}

// registerHotkey takes the shortcut chosen in place of the one before.
func (d *desktop) registerHotkey(h *hotkey) {
	d.releaseHotkey(h)
	h.problem.Set("")
	accel := h.key.Peek().Accelerator()
	if accel == "" {
		return
	}
	if err := d.register(accel, h.run); err != nil {
		log.Println("hotkey:", err)
		h.problem.Set(errHotkeyTaken.Error())
		return
	}
	h.registered = accel
}

func (d *desktop) releaseHotkey(h *hotkey) {
	if h.registered != "" {
		d.unregister(h.registered)
		h.registered = ""
	}
}
