//go:build !android

package shell

import (
	"context"
	"errors"
	"log"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
)

const (
	quickSearchWidth       = 600
	quickSearchHeight      = 460
	quickSearchPath        = "/quick-search"
	quickSearchMark        = `document.querySelector("[data-quick-search]") !== null`
	maxQuickQuestionRunes  = 4000
	maxQuickIdentifierSize = 64
)

var (
	quickSearchOpen = mygo.NewEvent[struct{}]("desktop:quick-search-open")
	quickAction     = mygo.NewEvent[QuickSearchAction]("desktop:quick-action")

	errQuickAction = errors.New("不支持的操作")
	safeNavPathRe  = regexp.MustCompile(`^/(?:searches|search/[\w-]+)?$`)
	safeIdentRe    = regexp.MustCompile(`^[a-z0-9_-]+$`)
)

// QuickSearchAction is chosen in the standalone floating search panel and run
// by the main window.
type QuickSearchAction struct {
	Type     string `json:"type"`
	Path     string `json:"path,omitempty"`
	Question string `json:"question,omitempty"`
	Mode     string `json:"mode,omitempty"`
	Tab      string `json:"tab,omitempty"`
	ID       string `json:"id,omitempty"`
}

func preloadQuickSearch() string {
	return "window.__NEXT_SEARCH_QUICK_SEARCH__=true;"
}

func (d *desktop) initQuickSearch() {
	page := d.pageOptions()
	page.PreloadScript = preloadQuickSearch()
	page.ZoomControl = false

	w := mygo.NewWindow(mygo.WindowOptions{
		Title:           appName + " 搜索",
		Panel:           true,
		Hidden:          true,
		Frameless:       true,
		Transparent:     true,
		CornerRadius:    12,
		Width:           quickSearchWidth,
		Height:          quickSearchHeight,
		DisableResize:   true,
		BackgroundColor: pageColors,
		URL:             d.origin + quickSearchPath,
		Page:            page,
	})
	w.OnClose(func(e *mygo.CloseEvent) {
		if !d.quitting.Load() {
			e.PreventDefault()
			w.Hide()
		}
	})
	w.OnBlur(func() { w.Hide() })

	p := w.Page()
	p.SetPermissionHandler(func(mygo.PermissionRequest) bool { return false })
	p.OnWillNavigate(func(e *mygo.NavigateEvent) {
		if d.isSite(e.URL) {
			return
		}
		e.PreventDefault()
		openExternal(e.URL)
	})
	p.OnDidNavigate(func(string) { d.post(func() { d.quickReady = false }) })
	p.OnDidFailLoad(func(err *mygo.LoadError) {
		if isLoadCancelled(err.Code) {
			return
		}
		log.Println("quick-search load:", err.Code, err.Description)
		d.post(func() { d.quickReady = false })
	})
	p.OnDOMReady(func() { go d.lookForQuickSearch(p) })

	d.quickWin = w
	d.quickPage = p
}

func (d *desktop) lookForQuickSearch(p *mygo.Page) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	found, err := p.EvalContext(ctx, quickSearchMark)
	if err != nil {
		return
	}
	d.post(func() { d.quickReady = found == true })
}

func (d *desktop) hideQuickSearch() {
	if d.quickWin != nil && d.quickWin.IsVisible() {
		d.quickWin.Hide()
	}
}

func (d *desktop) showQuickSearch() {
	if d.quickWin == nil {
		return
	}
	disp := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	if disp.WorkArea.Width > 0 && disp.WorkArea.Height > 0 {
		x := disp.WorkArea.X + (disp.WorkArea.Width-quickSearchWidth)/2
		y := disp.WorkArea.Y + (disp.WorkArea.Height-quickSearchHeight)/4
		d.quickWin.SetPosition(x, y)
	}
	d.quickWin.Show()
	d.quickWin.Focus()
	if d.quickPage != nil {
		d.report(quickSearchOpen.EmitPage(d.quickPage, struct{}{}))
	}
}

// cleanQuickAction validates an action sent from the quick-search page.
func cleanQuickAction(a QuickSearchAction) (QuickSearchAction, bool) {
	switch a.Type {
	case "navigate":
		if !safeNavPathRe.MatchString(a.Path) {
			return QuickSearchAction{}, false
		}
		return QuickSearchAction{Type: "navigate", Path: a.Path}, true
	case "ask":
		q := strings.TrimSpace(a.Question)
		if q == "" || utf8.RuneCountInString(q) > maxQuickQuestionRunes {
			return QuickSearchAction{}, false
		}
		if a.Mode != "" && (len(a.Mode) > maxQuickIdentifierSize || !safeIdentRe.MatchString(a.Mode)) {
			return QuickSearchAction{}, false
		}
		return QuickSearchAction{Type: "ask", Question: q, Mode: a.Mode}, true
	case "settings":
		if a.Tab != "" && (len(a.Tab) > maxQuickIdentifierSize || !safeIdentRe.MatchString(a.Tab)) {
			return QuickSearchAction{}, false
		}
		return QuickSearchAction{Type: "settings", Tab: a.Tab}, true
	case "new-chat":
		return QuickSearchAction{Type: "new-chat"}, true
	case "command":
		if a.ID == "" || len(a.ID) > maxQuickIdentifierSize || !safeIdentRe.MatchString(a.ID) {
			return QuickSearchAction{}, false
		}
		return QuickSearchAction{Type: "command", ID: a.ID}, true
	default:
		return QuickSearchAction{}, false
	}
}

func (d *desktop) runQuickAction(a QuickSearchAction) error {
	clean, ok := cleanQuickAction(a)
	if !ok {
		return errQuickAction
	}
	d.hideQuickSearch()
	d.show()
	if v := d.page.Peek(); v != nil {
		v.Focus()
	}
	if p, ready := d.listening(); ready && d.webShell.Peek() {
		d.report(quickAction.EmitPage(p, clean))
		return nil
	}
	switch clean.Type {
	case "navigate":
		d.open(clean.Path)
	case "new-chat":
		d.newChat()
	case "settings":
		d.openSettings()
	}
	return nil
}

// HideQuickSearch hides the floating search panel.
func (b *Desktop) HideQuickSearch(ctx context.Context) error {
	_, err := onMain(ctx, b.d, func() (struct{}, error) {
		b.d.hideQuickSearch()
		return struct{}{}, nil
	})
	return err
}

// QuickSearchAction hides the floating search panel and hands the chosen
// action to the main window.
func (b *Desktop) QuickSearchAction(ctx context.Context, action QuickSearchAction) error {
	_, err := onMain(ctx, b.d, func() (struct{}, error) {
		return struct{}{}, b.d.runQuickAction(action)
	})
	return err
}
