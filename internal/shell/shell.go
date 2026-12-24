// Package shell is the app around the next-search page: its window, and what
// the system shows of it. shell.go is shared; desktop.go and view.go are the
// desktop's, android.go is the phone's.
package shell

import (
	_ "embed"
	"log"
	"net/url"
	"os"
	"strings"
	"sync"

	"github.com/egoist/mygo"

	"github.com/Zker67/next-search-app/internal/bridge"
)

const (
	appName = "next-search"
	siteURL = "https://search.zker67.com"
	devURL  = "http://localhost:3000"

	// pageColors show until the page paints: its own backgrounds.
	pageColors = "light-dark(#f9f9f9, #111111)"
	// notePrefix starts the ID of a reply's notification; the rest is the
	// path a click opens, which outlives the process.
	notePrefix = "reply:"
)

// isLoadCancelled reports whether a load error is a navigation cancelled by
// another load: WebView2 uses 9, macOS WKWebView uses NSURLErrorCancelled (-999).
func isLoadCancelled(code int) bool {
	return code == 9 || code == -999
}

//go:embed offline.html
var offlineHTML string

// surface is the platform's part.
type surface interface {
	// bind gives the page what only this platform has.
	bind()
	start()
	// show brings the app to the front.
	show()
	// inFront tells whether the user sees the app.
	inFront() bool
	tasksChanged(active []bridge.Task)
	themeChanged(bridge.Theme)
}

type shell struct {
	origin string
	tasks  *bridge.Tasks
	surface

	mu      sync.Mutex
	page    *mygo.Page
	ready   bool   // the page listens to events
	offline bool   // the offline page shows
	next    string // where the page goes first, or again once online
}

// Run is the program; it returns the exit code.
func Run() int {
	mygo.App.SetName(appName)
	if mygo.IsDev() {
		mygo.App.SetName(appName + " Dev") // beside the installed app
	}
	s := &shell{origin: origin(), next: "/"}
	s.surface = newSurface(s)
	s.tasks = bridge.NewTasks(s.tasksChanged, s.finished)
	mygo.Bind(bridge.New(s.tasks, bridge.Hooks{Ready: s.pageReady, Theme: s.themeChanged, Retry: s.retry}))
	s.surface.bind()
	if !mygo.App.RequestSingleInstanceLock() {
		return 0 // the running app comes to the front
	}
	mygo.App.OnSecondInstance(func([]string, string) { s.show() })
	mygo.App.OnNotificationClick(s.notificationClicked)
	mygo.Network.OnChanged(func(st mygo.NetworkStatus) {
		s.mu.Lock()
		again := s.offline && st.Online
		s.mu.Unlock()
		if again {
			s.retry()
		}
	})
	mygo.App.WhenReady(s.start)
	if err := mygo.App.Run(); err != nil {
		log.Println(err)
		return 1
	}
	return 0
}

// origin is the site. Development builds show a local one.
func origin() string {
	if !mygo.IsDev() {
		return siteURL
	}
	if u := os.Getenv("NEXT_SEARCH_URL"); u != "" {
		return strings.TrimRight(u, "/")
	}
	return devURL
}

func (s *shell) pageOptions() mygo.PageOptions {
	return mygo.PageOptions{
		TrustedOrigins: []string{s.origin},
		// A hidden window's page goes on receiving its reply.
		BackgroundThrottling: mygo.ThrottlingOff,
		ZoomControl:          true,
	}
}

// startURL is the page the window opens with.
func (s *shell) startURL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.origin + s.next
}

// attach follows the site's page.
func (s *shell) attach(p *mygo.Page) {
	s.mu.Lock()
	s.page = p
	s.mu.Unlock()

	// The site asks for no camera, microphone or location.
	p.SetPermissionHandler(func(mygo.PermissionRequest) bool { return false })
	p.OnWillNavigate(func(e *mygo.NavigateEvent) {
		if s.isSite(e.URL) {
			return
		}
		e.PreventDefault()
		openExternal(e.URL)
	})
	p.OnDidNavigate(func(string) {
		s.mu.Lock()
		s.ready = false
		s.mu.Unlock()
	})
	p.OnDidFailLoad(func(err *mygo.LoadError) {
		if isLoadCancelled(err.Code) {
			return // the offline page would replace that load too, and so on
		}
		log.Println("load:", err.Code, err.Description)
		s.mu.Lock()
		s.offline = true
		if u, e := url.Parse(err.URL); e == nil && s.isSite(err.URL) {
			s.next = pathOr(u.Path, s.next)
		}
		s.mu.Unlock()
		p.LoadHTML(offlineHTML, "")
	})
	p.OnRenderProcessGone(func(reason string) {
		log.Println("page process gone:", reason)
		go s.tasks.Disconnect() // its callbacks wait for this thread
		p.Reload()
	})
}

func pathOr(path, other string) string {
	if p := bridge.CleanPath(path); p != "" {
		return p
	}
	return other
}

func (s *shell) isSite(rawURL string) bool {
	u, err := url.Parse(rawURL)
	return err == nil && u.Scheme+"://"+u.Host == s.origin
}

// openExternal opens a link in the browser or the mail app.
func openExternal(rawURL string) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "mailto") {
		return
	}
	go func() {
		if err := mygo.Shell.OpenExternal(rawURL); err != nil {
			log.Println("open link:", err)
		}
	}()
}

func (s *shell) pageReady(p *mygo.Page) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p != nil && p == s.page {
		s.ready, s.offline = true, false
	}
}

// listening returns the page, and whether it listens to events: not while it
// loads, nor on a site without the bridge.
func (s *shell) listening() (*mygo.Page, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.page, s.ready
}

// open shows a path of the site, without loading the page again if it can.
func (s *shell) open(path string) {
	p, ready := s.listening()
	if ready {
		s.report(bridge.Navigate(p, path))
		return
	}
	s.mu.Lock()
	s.next = path
	s.mu.Unlock()
	if p != nil {
		s.report(p.LoadURL(s.origin + path))
	}
}

func (s *shell) newChat() {
	if p, ready := s.listening(); ready {
		s.report(bridge.NewChat(p))
	} else {
		s.open("/")
	}
}

func (s *shell) focusInput() {
	if p, ready := s.listening(); ready {
		s.report(bridge.FocusInput(p))
	}
}

// reload loads the page again, or the site again from the offline page.
func (s *shell) reload() {
	s.mu.Lock()
	p, offline := s.page, s.offline
	s.mu.Unlock()
	if offline {
		s.retry()
	} else if p != nil {
		p.Reload()
	}
}

func (s *shell) retry() {
	s.mu.Lock()
	p, u := s.page, s.origin+s.next
	s.offline = false
	s.mu.Unlock()
	if p != nil {
		s.report(p.LoadURL(u))
	}
}

func (s *shell) report(err error) {
	if err != nil {
		log.Println("page:", err)
	}
}

// finished tells of a reply that ended while the user was elsewhere.
func (s *shell) finished(r bridge.Result) {
	if r.Status == bridge.Stopped || s.inFront() {
		return
	}
	n := mygo.NewNotification(noteOptions(r))
	go func() { // the first may wait for the user's permission
		if err := n.Show(); err != nil {
			log.Println("notification:", err)
		}
	}()
}

func noteOptions(r bridge.Result) mygo.NotificationOptions {
	o := mygo.NotificationOptions{ID: notePrefix + r.Path, Title: r.Title}
	if o.Title == "" {
		o.Title = appName
	}
	switch r.Status {
	case bridge.Failed:
		o.Body = "回答生成失败"
	case bridge.Disconnected:
		o.Body = "连接中断，打开查看结果"
	default:
		o.Body = r.Preview
		if o.Body == "" {
			o.Body = "回答已生成"
		}
	}
	return o
}

func (s *shell) notificationClicked(id string) {
	path, ok := strings.CutPrefix(id, notePrefix)
	if !ok {
		return
	}
	s.show()
	if path = bridge.CleanPath(path); path != "" {
		s.open(path)
	}
}
