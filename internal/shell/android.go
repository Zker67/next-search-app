//go:build android

package shell

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"github.com/Zker67/next-search-app/internal/bridge"
	"github.com/Zker67/next-search-app/plugins/imagepicker"
	"github.com/Zker67/next-search-app/plugins/liveupdate"
)

// phone is the app on Android: the site's page fills the screen, and a Live
// Update tells of its replies.
type phone struct {
	*shell
	win  *mygo.Window
	away atomic.Bool // in the background

	mu      sync.Mutex
	active  []bridge.Task // immutable snapshot, most recently updated first
	pending chan struct{}
	asked   bool
}

func newSurface(s *shell) surface {
	return &phone{shell: s, pending: make(chan struct{}, 1)}
}

func (p *phone) bind() {}

func (p *phone) start() {
	mygo.Power.OnSuspend(func() { p.away.Store(true) })
	mygo.Power.OnResume(func() { p.away.Store(false) })
	p.win = mygo.NewWindow(mygo.WindowOptions{
		Title:           appName,
		URL:             p.startURL(),
		Page:            p.pageOptions(),
		BackgroundColor: pageColors,
	})
	p.attach(p.win.Page())
	imagepicker.Attach(p.win, p.origin)
	liveupdate.OnTimeout(func() { go p.outOfTime() })
	go p.showUpdates()
}

func (p *phone) show() {
	if p.win != nil {
		p.win.Show()
	}
}

// inFront goes by the lifecycle: on phones App.IsActive only tells that the
// app has a window.
func (p *phone) inFront() bool { return !p.away.Load() }

func (p *phone) themeChanged(t bridge.Theme) {
	icons := mygo.BarStyleDark
	if t.IsDark {
		icons = mygo.BarStyleLight
	}
	mygo.SystemBars.SetStyle(icons)
	if err := p.win.SetBackgroundColor(t.Background); err != nil { // the bars' own
		log.Println(err)
	}
}

func (p *phone) tasksChanged(active []bridge.Task) {
	p.mu.Lock()
	p.active = active
	p.mu.Unlock()
	select {
	case p.pending <- struct{}{}:
	default: // showUpdates has yet to look
	}
}

// showUpdates shows the latest state, one call at a time.
func (p *phone) showUpdates() {
	for range p.pending {
		p.mu.Lock()
		active := p.active
		p.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if len(active) == 0 {
			if err := liveupdate.Stop(ctx); err != nil {
				log.Println("live update:", err)
			}
		} else if err := liveupdate.Show(ctx, progress(active)); err != nil {
			log.Println("live update:", err)
		}
		cancel()
		if len(active) > 0 && !p.asked {
			p.asked = true
			go checkPermissions()
		}
	}
}

func (p *phone) notifyReply(r bridge.Result) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return liveupdate.Notify(ctx, replyCard(r))
}

// outOfTime tells that Android lets the app follow the reply no longer; the
// site goes on writing it.
func (p *phone) outOfTime() {
	p.mu.Lock()
	active := p.active
	p.mu.Unlock()
	if len(active) == 0 {
		return
	}
	card := replyCard(bridge.Result{Task: active[0], Status: bridge.Disconnected})
	card.Title = "后台跟踪已暂停"
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := liveupdate.Notify(ctx, card); err != nil {
		log.Println("notification:", err)
	}
}

// checkPermissions asks to post notifications with the first question, when
// what they are for is plain. What is still off after that, it offers once to
// turn on in the system's settings.
func checkPermissions() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	st, err := liveupdate.Check(ctx)
	log.Printf("live update: %+v, %v", st, err)
	if err != nil || st.Ready() || !firstTime("live-update-offered") {
		return
	}
	detail := "允许通知后，才能看到回答进度和完成提醒。"
	if st.Notifications {
		detail = "允许“实时更新”后，回答进度会显示在状态栏。"
	}
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Message:      "显示回答进度",
		Detail:       detail,
		Buttons:      []string{"去开启", "以后再说"},
		CancelButton: 1,
	})
	if err != nil || res.Button != 0 {
		return
	}
	if err := liveupdate.OpenSettings(ctx); err != nil {
		log.Println("live update:", err)
	}
}

// firstTime reports whether it was never asked name before, on this phone.
func firstTime(name string) bool {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return false
	}
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return false
	}
	f.Close()
	return true
}
