package bridge

import (
	"errors"
	"regexp"

	"github.com/egoist/mygo"
)

// The events the client sends to the page.
var (
	navigate   = mygo.NewEvent[navigatePayload]("client:navigate")
	newChat    = mygo.NewEvent[struct{}]("client:new-chat")
	focusInput = mygo.NewEvent[struct{}]("client:focus-input")
)

type navigatePayload struct {
	Path string `json:"path"`
}

// Navigate has the page go to one of the site's paths (CleanPath).
func Navigate(p *mygo.Page, path string) error {
	return navigate.EmitPage(p, navigatePayload{path})
}

func NewChat(p *mygo.Page) error    { return newChat.EmitPage(p, struct{}{}) }
func FocusInput(p *mygo.Page) error { return focusInput.EmitPage(p, struct{}{}) }

// StartPayload, ProgressPayload, FinishPayload and Theme are what the page
// sends. Fields may be added, never changed: the page updates before the
// client.
type StartPayload struct {
	TaskID        string  `json:"taskId"`
	ChatID        string  `json:"chatId"`
	UserMessageID string  `json:"userMessageId"`
	Title         string  `json:"title"`
	Path          *string `json:"path"`
}

type ProgressPayload struct {
	TaskID string `json:"taskId"`
	Stage  string `json:"stage"`
	Label  string `json:"label"`
	Detail string `json:"detail"`
}

type FinishPayload struct {
	TaskID  string  `json:"taskId"`
	Status  Status  `json:"status"`
	Title   string  `json:"title"`
	Preview string  `json:"preview"`
	Path    *string `json:"path"`
}

// Theme is the page's background, as #rrggbb, and whether it is dark.
type Theme struct {
	IsDark     bool   `json:"isDark"`
	Background string `json:"background"`
}

const (
	maxID      = 64
	maxTitle   = 80
	maxLabel   = 12
	maxDetail  = 120
	maxPreview = 200
	maxName    = 60
)

var (
	errPayload = errors.New("bad payload")
	chatPath   = regexp.MustCompile(`^/search/[A-Za-z0-9_-]{1,64}$`)
	hexColor   = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// CleanPath returns path if it is the home page or a chat's, else "".
func CleanPath(path string) string {
	if path == "/" || chatPath.MatchString(path) {
		return path
	}
	return ""
}

func cleanPath(path *string) string {
	if path == nil {
		return ""
	}
	return CleanPath(*path)
}

// Hooks are what the client does as the page calls.
type Hooks struct {
	Ready func(*mygo.Page) // the page listens to events
	Theme func(Theme)
	Retry func() // the offline page's button
}

// ClientBridge is bound for the page as window.mygo's "ClientBridge.…". The
// page is a website: nothing it sends is taken as is.
type ClientBridge struct {
	tasks *Tasks
	hooks Hooks
}

func New(tasks *Tasks, hooks Hooks) *ClientBridge { return &ClientBridge{tasks, hooks} }

func (b *ClientBridge) StartTask(p StartPayload) error {
	if p.TaskID == "" || len(p.TaskID) > maxID || len(p.UserMessageID) > maxID {
		return errPayload
	}
	b.tasks.Start(Task{
		ID: p.TaskID, MessageID: p.UserMessageID, Title: clip(p.Title, maxTitle),
		Stage: "thinking", Label: "思考中", Path: cleanPath(p.Path),
	})
	return nil
}

func (b *ClientBridge) UpdateProgress(p ProgressPayload) error {
	switch p.Stage {
	case "thinking", "searching", "reading", "writing":
	default:
		return errPayload
	}
	b.tasks.Update(p.TaskID, p.Stage, clip(p.Label, maxLabel), clip(p.Detail, maxDetail))
	return nil
}

func (b *ClientBridge) FinishTask(p FinishPayload) error {
	switch p.Status {
	case Completed, Failed, Stopped, Disconnected:
	default:
		return errPayload
	}
	b.tasks.Finish(Result{
		Task:   Task{ID: p.TaskID, Title: clip(p.Title, maxTitle)},
		Status: p.Status, Preview: clip(p.Preview, maxPreview),
	})
	return nil
}

func (b *ClientBridge) SyncTheme(t Theme) error {
	if !hexColor.MatchString(t.Background) {
		return errPayload
	}
	b.hooks.Theme(t)
	return nil
}
