//go:build !android

package shell

import (
	_ "embed"
	"fmt"
	"log"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/Zker67/next-search-app/internal/bridge"
	"github.com/Zker67/next-search-app/internal/settings"
	"github.com/Zker67/next-search-app/internal/update"
)

//go:embed tray.png
var trayIcon []byte

const titleBarHeight = 40

func (d *desktop) notifyReply(r bridge.Result) error {
	return mygo.NewNotification(noteOptions(r)).Show()
}

// desktop is the window, which the site's page draws to the top, and what the
// desktop shows of it. Over a page without a title bar it draws one itself.
type desktop struct {
	*shell
	win        *mygo.Window
	quickWin   *mygo.Window
	quickPage  *mygo.Page
	quickReady bool
	tray       *mygo.Tray
	ctx        *ui.Context // the window's view, once it runs
	file       string      // the settings
	quitting   atomic.Bool
	updater    *update.Updater

	// The view's state. Main thread only.
	page         *ui.Signal[*mygo.WebView]
	theme        *ui.Signal[bridge.Theme]
	tasks        *ui.Signal[[]bridge.Task]
	settingsOpen *ui.Signal[bool]
	openAtLogin  *ui.Signal[bool]
	summon       *hotkey          // shows and hides the window
	search       *hotkey          // opens the page's search
	recording    *time.Timer      // ends the page's recording of a hotkey; nil while there is none
	webShell     *ui.Signal[bool] // the page draws the title bar
	atLogin      bool             // what the system has
	update       *ui.Signal[update.State]
	later        *ui.Signal[string] // the version put off until the next launch
	schedule     *ui.Signal[string] // an update.Schedule
	canUpdate    bool               // this copy can update itself

	// The system's, but in tests.
	register   func(accel string, fn func()) error
	unregister func(accel string)
}

func newSurface(s *shell) surface {
	d := &desktop{
		shell:        s,
		page:         ui.NewSignal[*mygo.WebView](nil),
		theme:        ui.NewSignal(bridge.Theme{}),
		tasks:        ui.NewSignalFunc[[]bridge.Task](nil, nil),
		settingsOpen: ui.NewSignal(false),
		openAtLogin:  ui.NewSignal(false),
		update:       ui.NewSignal(update.State{}),
		later:        ui.NewSignal(""),
		schedule:     ui.NewSignal(string(update.Daily)),
		webShell:     ui.NewSignal(true), // the site does; a page that does not tells once it loads
		register:     mygo.GlobalShortcut.Register,
		unregister:   func(accel string) { mygo.GlobalShortcut.Unregister(accel) },
	}
	d.summon, d.search = newHotkey("呼出快捷键", d.toggle), newHotkey("搜索快捷键", d.showSearch)
	d.updater = update.New(findUpdate, func() { mygo.App.Relaunch() }, d.updateChanged)
	return d
}

func (d *desktop) bind() { mygo.BindAs("Desktop", &Desktop{d}) }

func (d *desktop) start() {
	d.theme.Set(defaultTheme(mygo.Theme.IsDark()))
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { d.quitting.Store(true) })
	mygo.App.OnWindowAllClosed(func() {}) // stays in the tray
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if !hasVisibleWindows {
			d.show()
		}
	})
	if runtime.GOOS == "darwin" {
		d.setAppMenu()
	}

	d.win = mygo.NewWindow(mygo.WindowOptions{
		Title:           appName,
		Width:           1180,
		Height:          800,
		MinWidth:        420,
		MinHeight:       480,
		StateKey:        "main",
		Hidden:          true,
		TitleBarStyle:   mygo.TitleBarHidden,
		TitleBarHeight:  titleBarHeight,
		BackgroundColor: pageColors,
		Content:         ui.View(d.view),
	})
	d.win.OnClose(func(e *mygo.CloseEvent) {
		if !d.quitting.Load() {
			e.PreventDefault()
			d.win.Hide()
		}
	})

	d.win.OnBlur(func() { d.post(d.stopRecording) })

	page := d.pageOptions()
	page.PreloadScript = preload()
	v, err := d.win.NewWebView(mygo.WebViewOptions{URL: d.startURL(), Page: page, BackgroundColor: pageColors})
	if err != nil {
		log.Println(err)
		go func() {
			mygo.Dialog.Error(appName+" 无法启动", err.Error())
			mygo.App.Quit()
		}()
		return
	}
	d.attach(v.Page())
	v.Page().OnDownloadDone(d.downloaded)
	v.Page().OnDOMReady(func() { go d.lookForShell(v.Page()) })
	v.Page().OnDidNavigate(func(string) { d.post(d.stopRecording) })
	d.page.Set(v)

	d.loadSettings()
	d.startUpdates()
	d.makeTray()
	d.initQuickSearch()
	if !mygo.App.WasOpenedAtLogin() {
		d.win.Show()
	}
}

func defaultTheme(dark bool) bridge.Theme {
	if dark {
		return bridge.Theme{IsDark: true, Background: "#111111"}
	}
	return bridge.Theme{Background: "#f9f9f9"}
}

func (d *desktop) setAppMenu() {
	item := func(label, accel string, click func()) *mygo.MenuItem {
		return &mygo.MenuItem{
			Label:       label,
			Accelerator: accel,
			Click:       func(*mygo.MenuItem, *mygo.Window) { click() },
		}
	}
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{
			Label: appName,
			Submenu: []*mygo.MenuItem{
				{Role: mygo.RoleAbout},
				mygo.Separator(),
				item("设置…", "CmdOrCtrl+,", func() { d.show(); d.openSettings() }),
				item("检查更新…", "", func() { d.show(); d.checkNow() }),
				mygo.Separator(),
				{Role: mygo.RoleServices},
				mygo.Separator(),
				{Role: mygo.RoleHide},
				{Role: mygo.RoleHideOthers},
				{Role: mygo.RoleUnhide},
				mygo.Separator(),
				{Role: mygo.RoleQuit},
			},
		},
		{
			Label: "文件",
			Submenu: []*mygo.MenuItem{
				item("新对话", "CmdOrCtrl+N", func() { d.show(); d.newChat() }),
				item("搜索或提问", "CmdOrCtrl+K", d.showSearch),
				mygo.Separator(),
				{Role: mygo.RoleClose},
			},
		},
		{Role: mygo.RoleEditMenu},
		{
			Label: "显示",
			Submenu: []*mygo.MenuItem{
				item("后退", "CmdOrCtrl+[", d.back),
				item("刷新", "CmdOrCtrl+R", d.reload),
				mygo.Separator(),
				{Role: mygo.RoleResetZoom},
				{Role: mygo.RoleZoomIn},
				{Role: mygo.RoleZoomOut},
				mygo.Separator(),
				{Role: mygo.RoleToggleFullScreen},
			},
		},
		{Role: mygo.RoleWindowMenu},
	}))
}

func (d *desktop) makeTray() {
	item := func(label string, click func()) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Click: func(*mygo.MenuItem, *mygo.Window) { click() }}
	}
	menu := mygo.NewMenu([]*mygo.MenuItem{
		item("打开 "+appName, d.show),
		item("新对话", func() { d.show(); d.newChat() }),
		item("设置", func() { d.show(); d.openSettings() }),
		mygo.Separator(),
		item("退出", mygo.App.Quit),
	})
	opts := mygo.TrayOptions{Icon: trayIcon, ToolTip: appName}
	if runtime.GOOS == "darwin" {
		opts.ID = "main"
		opts.Menu = menu
	}
	// No ID on Windows: MyGo numbers an ID'd icon with the high bit set, which
	// MyDockFinder's top bar draws blank. The only icon gets number 1.
	tray, err := mygo.NewTray(opts)
	if err != nil {
		log.Println("tray:", err)
		return
	}
	if runtime.GOOS != "darwin" {
		tray.OnClick(d.show)
		tray.OnRightClick(func() { // a menu set for good would open on a click too
			tray.SetMenu(menu)
			tray.PopUpMenu()
			tray.SetMenu(nil)
		})
	}
	d.tray = tray
}

func (d *desktop) show() {
	if d.win == nil {
		return
	}
	d.win.Show()
	if d.win.IsMinimized() {
		d.win.Restore()
	}
	d.win.Focus()
}

func (d *desktop) inFront() bool {
	return d.win != nil && d.win.IsVisible() && !d.win.IsMinimized() && d.win.IsFocused()
}

// toggle is the global shortcut: it shows the window ready to type in, or
// hides it.
func (d *desktop) toggle() {
	if d.inFront() {
		d.win.Hide()
		return
	}
	d.show()
	if v := d.page.Peek(); v != nil && !d.settingsOpen.Peek() {
		v.Focus()
		d.focusInput()
	}
}

// showSearch is the global shortcut that opens search: inside the app it opens
// the centered command palette; elsewhere it toggles the floating panel,
// falling back to the main window when the panel page is not ready.
func (d *desktop) showSearch() {
	if !d.inFront() && d.quickWin != nil && d.quickReady {
		if d.quickWin.IsVisible() {
			d.hideQuickSearch()
		} else {
			d.showQuickSearch()
		}
		return
	}
	d.hideQuickSearch()
	d.show()
	if v := d.page.Peek(); v != nil {
		v.Focus()
	}
	if p, ready := d.listening(); ready && d.webShell.Peek() {
		d.report(openSearch.EmitPage(p, struct{}{}))
		return
	}
	d.focusInput()
}

// post runs fn on the main thread once the view runs, for its signals.
func (d *desktop) post(fn func()) {
	if d.ctx != nil {
		d.ctx.Post(fn)
	}
}

func (d *desktop) themeChanged(t bridge.Theme) {
	d.post(func() {
		d.theme.Set(t)
		// The page has a look of its own, whatever the system's: only the
		// window buttons follow it. Theme.SetSource would answer for the
		// system to a page that follows it.
		buttons := mygo.ThemeLight
		if t.IsDark {
			buttons = mygo.ThemeDark
		}
		d.win.SetWindowButtonsTheme(buttons)
		if err := d.win.SetBackgroundColor(t.Background); err != nil {
			log.Println(err)
		}
		if d.quickWin != nil {
			if err := d.quickWin.SetBackgroundColor(t.Background); err != nil {
				log.Println(err)
			}
		}
	})
}

func (d *desktop) tasksChanged(active []bridge.Task) {
	d.post(func() {
		d.tasks.Set(active)
		tip, bar := appName, mygo.ProgressBar{}
		if len(active) > 0 {
			tip = fmt.Sprintf("%s · %s", appName, active[0].Label)
			bar.State = mygo.ProgressIndeterminate
		}
		if d.tray != nil {
			d.tray.SetToolTip(tip)
		}
		d.win.SetProgressBar(bar)
	})
}

func (d *desktop) downloaded(f *mygo.Download) {
	if f.Err != nil {
		d.ctx.Toast("下载失败")
		return
	}
	d.ctx.ToastAction("已保存 "+filepath.Base(f.Path), "打开位置", func() { mygo.Shell.ShowItemInFolder(f.Path) })
}

// ---- Settings ----

func (d *desktop) loadSettings() {
	d.atLogin = mygo.App.OpenAtLogin()
	d.openAtLogin.Set(d.atLogin)
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		log.Println(err)
		return
	}
	d.file = filepath.Join(dir, "settings.json")
	saved, err := settings.Load(d.file)
	if err != nil {
		log.Println("settings:", err)
	}
	d.summon.load(saved.Hotkey, settings.DefaultHotkey)
	d.search.load(saved.SearchHotkey, settings.DefaultSearchHotkey)
	d.schedule.Set(string(saved.UpdateCheck))
	d.updater.SetSchedule(saved.UpdateCheck)
	d.registerHotkeys()
	for _, h := range d.hotkeys() {
		if h.problem.Peek() != "" {
			d.post(func() {
				d.ctx.ToastAction(h.name+" "+h.key.Peek().String()+" 已被占用", "更换", d.openSettings)
			})
		}
	}
}

func (d *desktop) setOpenAtLogin(on bool) {
	if on == d.atLogin {
		return
	}
	if err := mygo.App.SetOpenAtLogin(on); err != nil {
		log.Println("open at login:", err)
		d.openAtLogin.Set(d.atLogin)
		d.ctx.Toast("开机自启设置失败")
		return
	}
	d.atLogin = on
}

func (d *desktop) saveSettings() {
	if err := settings.Save(d.file, settings.Settings{
		Hotkey:       d.summon.key.Peek().Accelerator(),
		SearchHotkey: d.search.key.Peek().Accelerator(),
		UpdateCheck:  update.Schedule(d.schedule.Peek()),
	}); err != nil {
		log.Println("settings:", err)
		d.ctx.Toast("设置没有保存")
	}
}
