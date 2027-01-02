package bridge

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type recorder struct {
	active  []Task
	results []Result
}

func newBridge() (*ClientBridge, *recorder) {
	r := &recorder{}
	tasks := NewTasks(func(a []Task) { r.active = a }, func(res Result) { r.results = append(r.results, res) })
	return New(tasks, Hooks{Theme: func(Theme) {}}), r
}

func (r *recorder) ids() []string {
	var ids []string
	for _, t := range r.active {
		ids = append(ids, t.ID)
	}
	return ids
}

func start(t *testing.T, b *ClientBridge, id, message string) {
	t.Helper()
	path := "/search/chat-" + id
	if err := b.StartTask(StartPayload{TaskID: id, UserMessageID: message, Title: "问题", Path: &path}); err != nil {
		t.Fatal(err)
	}
}

func TestTaskLifecycle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, r := newBridge()
		start(t, b, "a", "m1")
		startedAt := time.Now()
		time.Sleep(2 * time.Second)
		if got := r.active[0]; got.Label != "思考中" || got.Path != "/search/chat-a" {
			t.Fatalf("started as %+v", got)
		}
		b.UpdateProgress(ProgressPayload{TaskID: "a", Stage: "searching", Label: "搜索中", Detail: "天气"})
		if !r.active[0].StartedAt.Equal(startedAt) {
			t.Fatal("stage change reset the elapsed time")
		}
		if got := r.active[0]; got.Label != "搜索中" || got.Detail != "天气" {
			t.Fatalf("updated to %+v", got)
		}
		b.FinishTask(FinishPayload{TaskID: "a", Status: Completed, Title: "北京天气", Preview: "晴"})
		b.FinishTask(FinishPayload{TaskID: "a", Status: Failed})
		b.UpdateProgress(ProgressPayload{TaskID: "a", Stage: "writing"})
		if len(r.active) != 0 || len(r.results) != 1 {
			t.Fatalf("active %v, results %+v", r.active, r.results)
		}
		if got := r.results[0]; got.Status != Completed || got.Title != "北京天气" || got.Preview != "晴" || got.Path != "/search/chat-a" {
			t.Fatalf("result %+v", got)
		}
		time.Sleep(2 * SilenceLimit)
		if len(r.results) != 1 {
			t.Fatal("the watchdog ended a task again")
		}
	})
}

func TestReopenedChatTakesOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, r := newBridge()
		start(t, b, "a", "m1")
		startedAt := time.Now()
		time.Sleep(2 * time.Second)
		start(t, b, "b", "m1")
		if !r.active[0].StartedAt.Equal(startedAt) {
			t.Fatal("reopening reset the elapsed time")
		}
		b.FinishTask(FinishPayload{TaskID: "a", Status: Completed})
		if len(r.results) != 0 || !slices.Equal(r.ids(), []string{"b"}) {
			t.Fatalf("active %v, results %+v", r.ids(), r.results)
		}
		b.FinishTask(FinishPayload{TaskID: "b", Status: Completed})
		if len(r.results) != 1 {
			t.Fatalf("results %+v", r.results)
		}
	})
}

func TestLastChangedComesFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, r := newBridge()
		start(t, b, "a", "m1")
		start(t, b, "b", "m2")
		b.UpdateProgress(ProgressPayload{TaskID: "a", Stage: "writing", Label: "生成中"})
		if !slices.Equal(r.ids(), []string{"a", "b"}) {
			t.Fatal(r.ids())
		}
		b.tasks.Disconnect()
		if len(r.results) != 2 || r.results[0].Status != Disconnected || len(r.active) != 0 {
			t.Fatalf("results %+v", r.results)
		}
	})
}

func TestWatchdog(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, r := newBridge()
		start(t, b, "a", "m1")
		for range 20 { // heartbeats keep it
			time.Sleep(SilenceLimit - time.Second)
			b.UpdateProgress(ProgressPayload{TaskID: "a", Stage: "thinking", Label: "思考中"})
		}
		if len(r.results) != 0 {
			t.Fatal("ended in spite of the heartbeats")
		}
		time.Sleep(SilenceLimit + time.Second)
		synctest.Wait()
		if len(r.results) != 1 || r.results[0].Status != Disconnected || r.results[0].Title != "问题" {
			t.Fatalf("results %+v", r.results)
		}
	})
}

func TestBadInput(t *testing.T) {
	b, r := newBridge()
	if b.StartTask(StartPayload{}) == nil || b.StartTask(StartPayload{TaskID: strings.Repeat("a", 65)}) == nil {
		t.Error("took a bad task ID")
	}
	if b.UpdateProgress(ProgressPayload{TaskID: "a", Stage: "x"}) == nil {
		t.Error("took an unknown stage")
	}
	if b.FinishTask(FinishPayload{TaskID: "a", Status: "x"}) == nil {
		t.Error("took an unknown status")
	}
	for _, c := range []string{"", "red", "#fff", "#12345g", "#123456;"} {
		if b.SyncTheme(Theme{Background: c}) == nil {
			t.Errorf("took the color %q", c)
		}
	}
	long := strings.Repeat("长", 500)
	b.StartTask(StartPayload{TaskID: "a", Title: long + "\n" + long})
	if n := len([]rune(r.active[0].Title)); n != maxTitle+1 {
		t.Errorf("title of %d characters", n)
	}
	if r.active[0].Path != "" {
		t.Error("a temporary chat has a path")
	}
	b.tasks.Disconnect()
}

func TestCleanPath(t *testing.T) {
	for _, p := range []string{"/", "/search/01a23f76-a645-734a-9a33-7cb8ba1765ae"} {
		if CleanPath(p) != p {
			t.Errorf("refused %q", p)
		}
	}
	for _, p := range []string{"", "//evil.com", "https://evil.com", "/search/", "/search/a/b", "/search/../api", "/search/a?b", "/api/x", "/search/a\n"} {
		if got := CleanPath(p); got != "" {
			t.Errorf("%q gave %q", p, got)
		}
	}
}

func TestCleanFileName(t *testing.T) {
	for in, want := range map[string]string{
		"回答.pdf":                           "回答.pdf",
		"../../data/x.pdf":                 "_.._data_x.pdf",
		`C:\a\b.csv`:                       "C__a_b.csv",
		"a\nb\x00.md":                      "a_b_.md",
		"":                                 "next-search",
		" .. ":                             "next-search",
		strings.Repeat("长", 300) + ".md":   strings.Repeat("长", 79) + ".md",
		strings.Repeat("a", 300) + ".pdf":  strings.Repeat("a", maxFileName) + ".pdf",
		strings.Repeat("🌹", 120) + ".webp": strings.Repeat("🌹", 58) + ".webp",
		"a." + strings.Repeat("b", 500):    "a." + strings.Repeat("b", 98),
	} {
		if got := cleanFileName(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestSaveFileRefuses(t *testing.T) {
	b, _ := newBridge()
	for _, p := range []SavePayload{{Name: "a.pdf"}, {Name: "a.pdf", Data: make([]byte, maxFile+1)}} {
		if _, err := b.SaveFile(p); err != errPayload {
			t.Errorf("SaveFile %d bytes: %v", len(p.Data), err)
		}
		if _, err := b.ShareFile(p); err != errPayload {
			t.Errorf("ShareFile %d bytes: %v", len(p.Data), err)
		}
		if ok, err := b.SaveImageToGallery(t.Context(), p); ok || err != errPayload {
			t.Errorf("SaveImageToGallery %d bytes: %v, %v", len(p.Data), ok, err)
		}
	}
}

func TestGalleryName(t *testing.T) {
	for in, want := range map[string]string{
		"印象.春天.png":    "印象.春天",
		"../相册/图像.exe": "_相册_图像",
		".webp":        "next-search",
		"":             "next-search",
		"图像":           "图像",
	} {
		if got := galleryName(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
	if got := galleryName(strings.Repeat("🌹", 150) + ".webp"); len(".pending-1234567890-"+got+"-4294967295.webp") > 255 {
		t.Errorf("filename too long: %d bytes", len(got))
	}
}

func TestGalleryUnavailableOnDesktop(t *testing.T) {
	b, _ := newBridge()
	if b.CanSaveImageToGallery(t.Context()) {
		t.Fatal("desktop advertised Android photo support")
	}
	if ok, err := b.SaveImageToGallery(t.Context(), SavePayload{Data: []byte("data")}); ok || err == nil {
		t.Fatalf("unexpected gallery result: %v, %v", ok, err)
	}
}

func TestPruneOldShares(t *testing.T) {
	root := t.TempDir()
	oldDir := filepath.Join(root, "s-old")
	freshDir := filepath.Join(root, "s-fresh")
	if err := os.MkdirAll(oldDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(freshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(oldDir, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	pruneOldShares(root, time.Hour)
	if _, err := os.Stat(oldDir); !os.IsNotExist(err) {
		t.Errorf("old share dir still exists: %v", err)
	}
	if _, err := os.Stat(freshDir); err != nil {
		t.Errorf("fresh share dir was removed: %v", err)
	}
}

func TestDeviceInfo(t *testing.T) {
	b, _ := newBridge()
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	if d, err := b.DeviceInfo(t.Context()); err != nil || d.Name != clip(host, maxName) {
		t.Fatalf("%+v, %v; want %q", d, err, host)
	}
}
