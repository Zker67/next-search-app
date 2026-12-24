//go:build !android

package shell

import (
	"context"
	"fmt"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/Zker67/next-search-app/internal/update"
)

var (
	iconDownload = mustIcon("download")
	iconExternal = mustIcon("externallink")

	updateCardStyle = s.Of(raised, s.Attach(s.AnchorBottomRight, s.AnchorBottomRight), s.Right(16), s.Bottom(16),
		s.Width(320), s.Radius(12), s.Padding(14, 16), s.Gap(10), s.FontSize(13),
		ui.Animate(appear), s.Enter(s.Opacity(0), s.Y(8)), s.Exit(s.Opacity(0), s.Y(8)))
	buttonStyle = s.Of(line, s.Gap(6), s.Justify(s.Center), s.Height(30), s.PaddingX(12), s.Radius(8), s.NoShrink(true),
		s.FontSize(13), s.Background(hover), ui.Animate(quick), s.Hover(s.Background(press)), s.Disabled(s.Opacity(0.5)))
	mainButtonStyle = s.Of(buttonStyle, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText),
		s.Hover(s.Background(s.Palette.AccentHover)))
)

// findUpdate asks for a version newer than the one running.
func findUpdate(ctx context.Context) (*update.Release, error) {
	up, err := mygo.Updater.Check(ctx)
	if up == nil || err != nil {
		return nil, err
	}
	return &update.Release{Version: up.Version, Install: up.Install}, nil
}

func (d *desktop) startUpdates() {
	if !mygo.Updater.Enabled() {
		return
	}
	d.canUpdate = true
	mygo.Updater.SetSource(update.Source())
	mygo.Updater.ConfirmStart() // opened at login, it shows no window
	go d.updater.Watch(context.Background())
}

func (d *desktop) updateChanged(u update.State) { d.post(func() { d.update.Set(u); d.changed() }) }

// checkNow checks as the user asked, and says what came of it.
func (d *desktop) checkNow() {
	d.later.Set("")
	go func() {
		err := d.updater.Check(context.Background())
		found := d.updater.State().Phase != update.Idle
		d.post(func() {
			switch {
			case err != nil:
				d.ctx.Toast("检查更新失败：" + update.Problem(err))
			case found:
				d.settingsOpen.Set(false) // the card is under it
			default:
				d.ctx.Toast("已是最新版本")
			}
		})
	}()
}

func scheduleName(v string) string {
	switch update.Schedule(v) {
	case update.Off:
		return "不自动检查"
	case update.Launch:
		return "打开时检查"
	case update.Hourly:
		return "每小时检查"
	case update.SixHours:
		return "每 6 小时检查"
	}
	return "每天检查"
}

func (d *desktop) updateSettings() {
	if d.canUpdate {
		names := make([]string, len(update.Schedules))
		for i, v := range update.Schedules {
			names[i] = string(v)
		}
		ui.Row().Style(settingRow).Children(func() {
			ui.Text("自动检查更新").Style(s.Grow(1))
			ui.SelectNamed(d.schedule, names, scheduleName).Label("自动检查更新").Style(s.Width(190))
			ui.Watch(d.schedule.Get, func(v, old string) {
				if v != old {
					d.updater.SetSchedule(update.Schedule(v))
					d.saveSettings()
				}
			})
		})
	}
	ui.Row().Style(settingRow).Children(func() {
		ui.Text("版本").Style(s.NoShrink(true))
		ui.Text(version()).Style(s.Grow(1), s.TextColor(s.Palette.TextMuted))
		iconButton(iconExternal, "GitHub", "在 GitHub 查看所有版本", func() { openExternal(update.Releases) })
		if d.canUpdate {
			checking := func() bool { return d.update.Get().Checking }
			ui.ButtonBase().Style(buttonStyle).Disabled(checking).OnClick(d.checkNow).Children(func() {
				ui.Show(checking, func() {
					ui.Spinner().Style(s.Width(14), s.Height(14))
				}, func() {
					ui.Icon(iconReload).Style(s.Width(14), s.Height(14))
				})
				ui.Text("检查更新").Style(s.NoWrap(true))
			})
		}
	})
}

// updateCard tells of a newer version at the bottom right, over the page.
func (d *desktop) updateCard() {
	visible := func() bool {
		u := d.update.Get()
		return u.Phase != update.Idle && u.Version != d.later.Get()
	}
	ui.Show(visible, func() {
		// The card keeps its last words as it leaves.
		shown := ui.NewSignal(ui.Untrack(d.update.Get))
		ui.Watch(d.update.Get, func(u, _ update.State) {
			if u.Phase != update.Idle {
				shown.Set(u)
			}
		})
		in := func(phases ...update.Phase) func() bool {
			return func() bool {
				for _, p := range phases {
					if shown.Get().Phase == p {
						return true
					}
				}
				return false
			}
		}
		button := func(style s.Attr, icon *ui.SVG, label string, click func()) {
			ui.ButtonBase().Style(style).OnClick(click).Children(func() {
				if icon != nil {
					ui.Icon(icon).Style(s.Width(14), s.Height(14))
				}
				ui.Text(label).Style(s.NoWrap(true))
			})
		}
		later := func() { d.later.Set(shown.Peek().Version) }
		install := func() { go d.updater.Install(context.Background()) }

		ui.Column().Style(updateCardStyle).Children(func() {
			ui.Row().Style(line, s.Gap(8)).Children(func() {
				ui.Text(func() string { return updateTitle(shown.Get()) }).Style(s.Grow(1), s.FontSize(14), s.FontWeight(s.Semibold))
				ui.Show(in(update.Failed), func() { iconButton(iconClose, "关闭", "关闭", later) })
			})
			ui.Text(func() string { return updateDetail(shown.Get()) }).Style(s.TextColor(s.Palette.TextMuted))
			ui.Show(in(update.Downloading, update.Restarting), func() {
				ui.ProgressBar(func() float64 { return shown.Get().Progress }).Label("更新进度")
			})
			ui.Show(in(update.Available), func() {
				ui.Row().Style(line, s.Gap(8), s.Justify(s.End)).Children(func() {
					button(buttonStyle, nil, "稍后", later)
					button(mainButtonStyle, iconDownload, "去更新", install)
				})
			})
			ui.Show(in(update.Failed), func() {
				ui.Row().Style(line, s.Gap(8), s.Justify(s.End)).Children(func() {
					button(buttonStyle, iconExternal, "去 GitHub", func() { openExternal(update.Releases); later() })
					button(mainButtonStyle, iconReload, "重试", install)
				})
			})
		})
	})
}

func updateTitle(u update.State) string {
	switch u.Phase {
	case update.Downloading:
		return "正在更新到 " + u.Version
	case update.Restarting:
		return "马上重新打开"
	case update.Failed:
		return "更新失败"
	}
	return "发现新版本 " + u.Version
}

func updateDetail(u update.State) string {
	switch u.Phase {
	case update.Downloading:
		return fmt.Sprintf("已下载 %d%%", int(u.Progress*100))
	case update.Restarting:
		return "已更新到 " + u.Version
	case update.Failed:
		return u.Problem
	}
	return "当前 " + version() + "，更新后自动重新打开"
}
