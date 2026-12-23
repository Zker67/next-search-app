//go:build android

package shell

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/Zker67/next-search-app/internal/bridge"
	"github.com/Zker67/next-search-app/plugins/liveupdate"
)

// phone is the app on Android: the site's page fills the screen, and a Live
// Update tells of its replies.
type phone struct {
	*shell
	win *mygo.Window

	mu      sync.Mutex
	latest  *bridge.Task // to show; nil to show nothing
	pending chan struct{}
	asked   bool
}

func newSurface(s *shell) surface {
	return &phone{shell: s, pending: make(chan struct{}, 1)}
}

func (p *phone) start() {
	p.win = mygo.NewWindow(mygo.WindowOptions{
		Title:           appName,
		URL:             p.startURL(),
		Page:            p.pageOptions(),
		BackgroundColor: pageColors,
	})
	p.attach(p.win.Page())
	liveupdate.OnTimeout(func() { log.Println("live update: out of time") })
	go p.showUpdates()
}

func (p *phone) show() {
	if p.win != nil {
		p.win.Show()
	}
}

func (p *phone) inFront() bool { return mygo.App.IsActive() }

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
	p.latest = nil
	if len(active) > 0 {
		p.latest = &active[0]
	}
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
		t := p.latest
		p.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if t == nil {
			if err := liveupdate.Stop(ctx); err != nil {
				log.Println("live update:", err)
			}
		} else if err := liveupdate.Show(ctx, progress(*t)); err != nil {
			log.Println("live update:", err)
		}
		cancel()
		if t != nil && !p.asked {
			p.asked = true
			go checkPermissions()
		}
	}
}

func progress(t bridge.Task) liveupdate.Progress {
	text := t.Label
	if t.Detail != "" {
		text += " · " + t.Detail
	}
	title := t.Title
	if title == "" {
		title = appName
	}
	return liveupdate.Progress{Title: title, Text: text, Chip: t.Label, NotificationID: notePrefix + t.Path}
}

// checkPermissions asks to post notifications with the first question, when
// what they are for is plain, and logs what the system lets the app show.
func checkPermissions() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	st, err := liveupdate.Check(ctx)
	log.Printf("live update: %+v, %v", st, err)
}
