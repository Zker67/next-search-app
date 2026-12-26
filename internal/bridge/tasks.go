// Package bridge is what the next-search page and the client tell each
// other: the page reports its replies in progress and its colors, the
// client asks it to go somewhere. The page's side is lib/mygo-bridge.ts of
// the next-search repository.
package bridge

import (
	"slices"
	"strings"
	"sync"
	"time"
)

// SilenceLimit is how long a task may go without a word from the page, which
// sends one every 15 seconds, before the page counts as gone.
const SilenceLimit = 180 * time.Second

// Status is how a task ended.
type Status string

const (
	Completed Status = "completed"
	Failed    Status = "failed"
	Stopped   Status = "stopped"
	// Disconnected: the page lost the reply, which the server may still be
	// writing. It is not a failure.
	Disconnected Status = "disconnected"
)

// Task is a reply in progress.
type Task struct {
	StartedAt time.Time // local start of this answer, unchanged by progress updates
	ID        string
	MessageID string // the question it answers
	Title     string
	Stage     string // thinking, searching, reading or writing
	Label     string // the stage as shown, such as 搜索中
	Detail    string // what it searches or reads, or ""
	Path      string // the chat's page, "" for a temporary chat
}

// Result is a task that ended.
type Result struct {
	Task
	Status  Status
	Preview string
}

type entry struct {
	Task
	watchdog *time.Timer
}

// Tasks keeps the replies in progress. Its callbacks run one at a time, in
// order, and must not call its methods. A call may wait for a callback, and
// callbacks for the main thread: do not call its methods there.
type Tasks struct {
	onChange func(active []Task) // the one that last changed comes first
	onFinish func(Result)

	mu     sync.Mutex
	active []*entry
}

func NewTasks(onChange func([]Task), onFinish func(Result)) *Tasks {
	return &Tasks{onChange: onChange, onFinish: onFinish}
}

// Start begins a task. One already answering the same question gives way
// without a word: the user opened the chat again, and its new page took the
// reply over.
func (t *Tasks) Start(task Task) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if task.ID == "" || t.find(task.ID) >= 0 {
		return
	}
	task.StartedAt = time.Now()
	if task.MessageID != "" {
		if i := slices.IndexFunc(t.active, func(e *entry) bool { return e.MessageID == task.MessageID }); i >= 0 {
			task.StartedAt = t.active[i].StartedAt
			t.remove(i)
		}
	}
	e := &entry{Task: task}
	e.watchdog = time.AfterFunc(SilenceLimit, func() { t.Finish(Result{Task: Task{ID: task.ID}, Status: Disconnected}) })
	t.active = slices.Insert(t.active, 0, e)
	t.changed()
}

// Update tells the stage of a task; of one unknown or ended, nothing.
func (t *Tasks) Update(id, stage, label, detail string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := t.find(id)
	if i < 0 {
		return
	}
	e := t.active[i]
	e.watchdog.Reset(SilenceLimit)
	if e.Stage == stage && e.Label == label && e.Detail == detail {
		return // a heartbeat
	}
	e.Stage, e.Label, e.Detail = stage, label, detail
	t.active = slices.Insert(slices.Delete(t.active, i, i+1), 0, e)
	t.changed()
}

// Finish ends a task once. The title given, if any, replaces the task's.
func (t *Tasks) Finish(r Result) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if i := t.find(r.ID); i >= 0 {
		t.finish(i, r)
	}
}

// Disconnect ends every task, as the page's process is gone.
func (t *Tasks) Disconnect() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for len(t.active) > 0 {
		t.finish(0, Result{Status: Disconnected})
	}
}

func (t *Tasks) finish(i int, r Result) {
	task := t.remove(i)
	if r.Title != "" {
		task.Title = r.Title
	}
	r.Task = task
	t.changed()
	t.onFinish(r)
}

func (t *Tasks) find(id string) int {
	return slices.IndexFunc(t.active, func(e *entry) bool { return e.ID == id })
}

func (t *Tasks) remove(i int) Task {
	e := t.active[i]
	e.watchdog.Stop()
	t.active = slices.Delete(t.active, i, i+1)
	return e.Task
}

func (t *Tasks) changed() {
	active := make([]Task, len(t.active))
	for i, e := range t.active {
		active[i] = e.Task
	}
	t.onChange(active)
}

// clip makes text one line of at most n characters.
func clip(text string, n int) string {
	runes := []rune(strings.Join(strings.Fields(text), " "))
	if len(runes) > n {
		return string(runes[:n]) + "…"
	}
	return string(runes)
}
