//go:build !android

package shell

import (
	"embed"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/Zker67/next-search-app/internal/bridge"
	"github.com/Zker67/next-search-app/internal/update"
)

//go:embed icons/*.svg
var iconFiles embed.FS

func mustIcon(name string) *ui.SVG {
	b, err := iconFiles.ReadFile("icons/" + name + ".svg")
	if err != nil {
		panic(err)
	}
	return ui.MustParseSVG(b)
}

var (
	logo         = mustIcon("logo")
	iconBack     = mustIcon("arrowleft")
	iconReload   = mustIcon("rotatecw")
	iconSettings = mustIcon("settings")
	iconClose    = mustIcon("x")
)

var font = defaultFont()

func defaultFont() string {
	if runtime.GOOS == "darwin" {
		return "-apple-system, PingFang SC, Hiragino Sans GB, Helvetica Neue"
	}
	return "Segoe UI Variable Text, Noto Sans SC, Microsoft YaHei UI, Segoe UI"
}

var (
	quick  = &ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}, Colors: true, Opacity: true}
	appear = &ui.Transition{Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}, Opacity: true, Pose: true, ExitDuration: 120 * time.Millisecond}

	line = s.Of(s.Direction(s.Horizontal), s.Align(s.Center))
	fill = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch))

	// What the pointer is over, on any background of the page's.
	hover = s.Palette.Text.Alpha(0.08)
	press = s.Palette.Text.Alpha(0.14)

	iconButtonStyle = s.Of(line, s.Justify(s.Center), s.Width(30), s.Height(28), s.Radius(6), s.NoShrink(true),
		s.TextColor(s.Palette.TextMuted), ui.Animate(quick),
		s.Hover(s.Background(hover), s.TextColor(s.Palette.Text)), s.Pressed(s.Background(press)))
	taskStyle = s.Of(line, s.Gap(8), s.Height(28), s.PaddingX(10), s.Radius(14), s.MinWidth(0), s.MaxWidth(360),
		s.FontSize(12), s.Background(hover), ui.Animate(appear), s.Enter(s.Opacity(0), s.Y(-4)), s.Exit(s.Opacity(0), s.Y(-4)),
		s.Hover(s.Background(press)))
	raised = s.Of(s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Text.Alpha(0.12)),
		s.Shadow(s.BoxShadow{Y: 8, Blur: 28, Color: s.RGBA(0, 0, 0, 0.22)}))
	dialogStyle = s.Of(raised, s.Width(400), s.Radius(12), s.Padding(18, 20, 20, 20), s.Gap(16),
		ui.Animate(appear), s.Enter(s.Opacity(0), s.Y(8)), s.Exit(s.Opacity(0), s.Y(8)))
	toastStyle = s.Of(raised, line, s.Gap(12), s.Padding(10, 14), s.Radius(10), s.FontSize(13),
		ui.Animate(appear), s.Enter(s.Opacity(0), s.Y(-8)), s.Exit(s.Opacity(0), s.Y(-8)))
	settingRow = s.Of(line, s.Gap(12), s.MinHeight(32))
)

func (d *desktop) view() {
	c := ui.Current()
	d.ctx = c
	if u := d.updater.State(); u.Phase != update.Idle { // found before the window first showed
		c.Post(func() { d.update.Set(u) })
	}
	ui.Watch(d.theme.Get, func(t, _ bridge.Theme) { applyTheme(c, t) })

	guard := func(fn func()) func() {
		return func() {
			if !d.isRecording() {
				fn()
			}
		}
	}
	if runtime.GOOS == "darwin" {
		ui.Shortcut(ui.Super, ui.KeyR, guard(d.reload))
		ui.Shortcut(ui.Super, ui.KeyLeft, guard(d.back))
		ui.Shortcut(ui.Super, ui.KeyComma, guard(d.openSettings))
	} else {
		ui.Shortcut(0, ui.KeyF5, guard(d.reload))
		ui.Shortcut(ui.Ctrl, ui.KeyR, guard(d.reload))
		ui.Shortcut(ui.Alt, ui.KeyLeft, guard(d.back))
		ui.Shortcut(ui.Ctrl, ui.KeyComma, guard(d.openSettings))
	}

	ui.Column().Style(fill, s.Background(s.Palette.Background)).Children(func() {
		ui.Show(func() bool { return !d.webShell.Get() }, d.titleBar)
		ui.Dynamic(func() {
			if v := d.page.Get(); v != nil {
				ui.WebView(v).Style(s.Grow(1))
			}
		})
		d.updateCard()
	})
	d.settingsDialog()
	ui.ToastViewportBase(func(v ui.Element) {
		v.Style(s.Attach(s.AnchorTop, s.AnchorTop), s.Top(titleBarHeight+12), s.Gap(8), s.Align(s.Center))
	}, toast)
}

// applyTheme gives the title bar and what opens over the page the page's own
// background.
func applyTheme(c *ui.Context, t bridge.Theme) {
	theme := ui.LightTheme()
	if t.IsDark {
		theme = ui.DarkTheme()
	}
	theme.Font = font
	theme.Background = s.Hex(t.Background)
	theme.Accent, theme.AccentText = theme.Text, theme.Background
	theme.AccentHover, theme.AccentPressed = theme.Text.Alpha(0.88), theme.Text.Alpha(0.8)
	theme.InactiveAccent = theme.Accent // gray looks disabled
	c.SetThemes(theme, theme)
}

func iconButton(icon *ui.SVG, label, tip string, click func()) ui.Element {
	return ui.ButtonBase().Label(label).Tooltip(tip).Style(iconButtonStyle).OnClick(click).Children(func() {
		ui.Icon(icon).Style(s.Width(16), s.Height(16))
	})
}

func (d *desktop) titleBar() {
	bar := ui.Current().TitleBar()
	ui.Row().DragWindow().Style(line, s.Gap(4), s.NoShrink(true), s.Dynamic(func() s.Attr {
		b := bar.Get()
		return s.Of(s.Height(max(b.Height, titleBarHeight)), s.Padding(0, b.Right+6, 0, b.Left+12))
	})).Children(func() {
		ui.Image(logo).Style(s.Width(18), s.Height(18), s.NoShrink(true))
		ui.Text(appName).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.NoWrap(true), s.Margin(0, 8, 0, 4))
		backTip, reloadTip, settingsTip := "后退（Alt+←）", "刷新（F5）", "设置（Ctrl+,）"
		if runtime.GOOS == "darwin" {
			backTip, reloadTip, settingsTip = "后退（⌘←）", "刷新（⌘R）", "设置（⌘,）"
		}
		iconButton(iconBack, "后退", backTip, d.back)
		iconButton(iconReload, "刷新", reloadTip, d.reload)
		ui.Row().Style(line, s.Grow(1), s.Basis(0), s.MinWidth(0), s.Justify(s.Center)).Children(d.taskChip)
		iconButton(iconSettings, "设置", settingsTip, func() { d.settingsOpen.Set(true) })
	})
}

// taskChip says what the reply in progress does; a click opens its chat.
func (d *desktop) taskChip() {
	current := func() bridge.Task {
		if active := d.tasks.Get(); len(active) > 0 {
			return active[0]
		}
		return bridge.Task{}
	}
	ui.Show(func() bool { return current().ID != "" }, func() {
		// The chip keeps its last words as it leaves.
		shown := ui.NewSignal(ui.Untrack(current))
		ui.Watch(current, func(t, _ bridge.Task) {
			if t.ID != "" {
				shown.Set(t)
			}
		})
		ui.ButtonBase().Style(taskStyle).OnClick(func() {
			if p := shown.Peek().Path; p != "" {
				d.open(p)
			}
		}).Children(func() {
			ui.Spinner().Style(s.Width(14), s.Height(14), s.NoShrink(true))
			ui.Text(func() string { return shown.Get().Label }).Style(s.FontWeight(s.Medium), s.NoWrap(true), s.NoShrink(true))
			ui.Text(func() string {
				if t := shown.Get(); t.Detail != "" {
					return t.Detail
				}
				return shown.Get().Title
			}).Style(s.TextColor(s.Palette.TextMuted), s.MaxLines(1), s.Ellipsis("…"), s.MinWidth(0))
		})
	})
}

func (d *desktop) back() {
	if v := d.page.Peek(); v != nil && v.Page().CanGoBack() {
		v.Page().GoBack()
	}
}

func (d *desktop) settingsDialog() {
	ui.DialogBase(d.settingsOpen, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.32)), ui.Animate(quick), s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)))
		panel.Label("设置").Style(dialogStyle)
		ui.Row().Style(line).Children(func() {
			ui.Text("设置").Style(s.FontSize(16), s.FontWeight(s.Semibold), s.Grow(1))
			iconButton(iconClose, "关闭", "关闭（Esc）", func() { d.settingsOpen.Set(false) })
		})
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Row().Style(settingRow).Children(func() {
				ui.Text("呼出快捷键").Style(s.Grow(1))
				rec := ui.ShortcutRecorder(d.summon.key).Label("呼出快捷键").Placeholder("点击设置")
				rec.Style(s.Width(190))
				rec.OnRecording(func(on bool) {
					if on { // the system would run it before the field sees the keys
						d.releaseHotkeys()
					} else {
						d.registerHotkeys()
					}
				})
				rec.OnChange(func() {
					d.saveSettings()
					if !rec.Recording() { // the clear button
						d.registerHotkeys()
					}
				})
			})
			ui.Show(func() bool { return d.summon.problem.Get() != "" }, func() {
				ui.Text(d.summon.problem).Style(s.FontSize(12), s.TextColor(s.Palette.Danger), s.AlignSelf(s.End))
			})
			ui.Row().Style(settingRow).Children(func() {
				ui.Text("开机自启").Style(s.Grow(1))
				ui.Switch(d.openAtLogin, "").Label("开机自启")
				ui.Watch(d.openAtLogin.Get, func(on, _ bool) { d.setOpenAtLogin(on) })
			})
			d.updateSettings()
		})
	})
}

func version() string {
	if v := mygo.App.Version(); v != "" {
		return v
	}
	return "开发版"
}

func toast(t ui.ToastParts) {
	t.Root.Style(toastStyle)
	ui.Text(t.Title).Style(s.MaxLines(1), s.Ellipsis("…"), s.MaxWidth(320))
	if t.Action != "" {
		t.ActionButton().Style(s.PaddingX(8), s.Height(26), s.Radius(6), s.Justify(s.Center), s.Background(hover), ui.Animate(quick), s.Hover(s.Background(press))).Children(func() {
			ui.Text(t.Action).Style(s.NoWrap(true), s.FontWeight(s.Medium))
		})
	}
}
