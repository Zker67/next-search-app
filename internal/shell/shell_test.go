//go:build !android

package shell

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Zker67/next-search-app/internal/bridge"
	"github.com/Zker67/next-search-app/internal/settings"
	"github.com/Zker67/next-search-app/internal/update"
)

func newDesktop() *desktop {
	s := &shell{origin: siteURL, next: "/"}
	d := newSurface(s).(*desktop)
	s.surface = d
	d.theme.Set(defaultTheme(false))
	d.webShell.Set(false)
	d.register = func(string, func()) error { return nil }
	d.unregister = func(string) {}
	return d
}

func TestIsSite(t *testing.T) {
	s := &shell{origin: siteURL}
	for _, u := range []string{siteURL, siteURL + "/search/a?b=c", siteURL + "/sign-in"} {
		if !s.isSite(u) {
			t.Errorf("%s is the site's", u)
		}
	}
	for _, u := range []string{"http://search.zker67.com/", "https://search.zker67.com.evil.com/", "https://search.zker67.com@evil.com/", "https://zker67.com/", "javascript:alert(1)", "about:blank", ""} {
		if s.isSite(u) {
			t.Errorf("%s is not the site's", u)
		}
	}
}

func TestNoteOptions(t *testing.T) {
	task := bridge.Task{Title: "北京天气", Path: "/search/a"}
	for _, c := range []struct {
		r           bridge.Result
		title, body string
	}{
		{bridge.Result{Task: task, Status: bridge.Completed, Preview: "晴"}, "北京天气", "晴"},
		{bridge.Result{Task: task, Status: bridge.Completed}, "北京天气", "回答已生成"},
		{bridge.Result{Task: task, Status: bridge.Failed, Preview: "半截"}, "北京天气", "回答生成失败"},
		{bridge.Result{Task: task, Status: bridge.Disconnected, Preview: "半截"}, "北京天气", "连接中断，打开查看结果"},
		{bridge.Result{Status: bridge.Completed, Preview: "晴"}, appName, "晴"},
	} {
		if o := noteOptions(c.r); o.Title != c.title || o.Body != c.body || o.ID != notePrefix+c.r.Path {
			t.Errorf("%+v gave %+v", c.r, o)
		}
	}
}

func TestOpenBeforeThePageIsThere(t *testing.T) {
	d := newDesktop()
	d.open("/search/a")
	if u := d.startURL(); u != siteURL+"/search/a" {
		t.Fatalf("starts at %s", u)
	}
}

func TestTitleBarFollowsTasks(t *testing.T) {
	d := newDesktop()
	tt := ui.NewTester(d.view, 900, 600)
	if tt.HasText("搜索中") {
		t.Fatal("shows a task while idle")
	}
	d.tasks.Set([]bridge.Task{{ID: "a", Label: "搜索中", Title: "天气", Detail: "北京 天气", Path: "/search/a"}})
	tt.Advance(time.Second)
	if !tt.HasExactText("搜索中") || !tt.HasExactText("北京 天气") {
		t.Fatalf("texts %q", tt.Texts())
	}
	d.tasks.Set([]bridge.Task{{ID: "a", Label: "生成中", Title: "天气", Path: "/search/a"}})
	tt.Advance(time.Second)
	if !tt.HasExactText("生成中") || !tt.HasExactText("天气") {
		t.Fatalf("texts %q", tt.Texts())
	}
	if err := tt.Click("生成中"); err != nil {
		t.Fatal(err)
	}
	if u := d.startURL(); u != siteURL+"/search/a" {
		t.Fatalf("a click opened %s", u)
	}
	d.tasks.Set(nil)
	tt.Advance(time.Second)
	if tt.HasExactText("生成中") {
		t.Fatal("still shows the task that ended")
	}
	d.theme.Set(defaultTheme(true))
	tt.Advance(time.Second)
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestSettingsDialog(t *testing.T) {
	d := newDesktop()
	key, err := ui.ParseKeyShortcut(settings.DefaultHotkey)
	if err != nil {
		t.Fatal(err)
	}
	d.summon.key.Set(key)
	tt := ui.NewTester(d.view, 900, 600)
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	for _, want := range []string{"呼出快捷键", "开机自启", "版本"} {
		if !tt.HasExactText(want) {
			t.Errorf("no %s in %q", want, tt.Texts())
		}
	}
	d.summon.problem.Set("已被其他软件占用，请换一个")
	tt.Advance(time.Second)
	if !tt.HasText("已被其他软件占用") {
		t.Error("does not say the shortcut is taken")
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if tt.HasExactText("开机自启") {
		t.Error("the dialog stays")
	}
}

func TestUpdateCard(t *testing.T) {
	d := newDesktop()
	tt := ui.NewTester(d.view, 900, 600)
	has := func(want ...string) {
		t.Helper()
		tt.Advance(time.Second)
		for _, w := range want {
			if !tt.HasExactText(w) {
				t.Errorf("no %s in %q", w, tt.Texts())
			}
		}
	}
	d.update.Set(update.State{Phase: update.Downloading, Version: "2.0.0", Progress: 0.375})
	has("正在更新到 2.0.0", "已下载 37%")
	d.update.Set(update.State{Phase: update.Failed, Version: "2.0.0", Problem: "连不上 GitHub"})
	has("更新失败", "连不上 GitHub", "去 GitHub", "重试")
	d.update.Set(update.State{Phase: update.Available, Version: "2.0.0"})
	has("发现新版本 2.0.0", "去更新")
	if err := tt.Click("稍后"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if tt.HasText("新版本") {
		t.Error("the card stays when put off")
	}
	d.update.Set(update.State{Phase: update.Available, Version: "2.1.0"})
	has("发现新版本 2.1.0")
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestUpdateSettings(t *testing.T) {
	d := newDesktop()
	d.canUpdate = true
	d.file = filepath.Join(t.TempDir(), "settings.json")
	tt := ui.NewTester(d.view, 900, 600)
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasExactText("检查更新") || !tt.HasText("每天检查") {
		t.Fatalf("texts %q", tt.Texts())
	}
	d.schedule.Set(string(update.Launch))
	tt.Advance(time.Second)
	if s, err := settings.Load(d.file); err != nil || s.UpdateCheck != update.Launch {
		t.Fatalf("saved %+v, %v", s, err)
	}
}
