package shell

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Zker67/next-search-app/internal/bridge"
)

func TestPhoneProgress(t *testing.T) {
	start := time.UnixMilli(1700000000000)
	for _, c := range []struct{ stage, label, detail, title, expanded string }{
		{"thinking", "思考中", "", "正在分析问题", ""},
		{"searching", "搜索中", "首班车 时间", "正在搜索网页", "搜索词　首班车 时间"},
		{"searching", "搜索中", "地铁时刻", "正在搜索网页", ""},
		{"searching", "搜索中", "https://site.example/p?q=private", "正在搜索网页", "搜索词　site.example"},
		{"reading", "阅读中", "https://user:secret@www.site.example/a?id=hidden", "正在阅读网页", "来源　site.example"},
		{"reading", "阅读中", "not a URL", "正在阅读网页", ""},
		{"writing", "生成中", "stale", "正在撰写回答", ""},
	} {
		task := bridge.Task{Title: "地铁时刻", Path: "/search/x", Stage: c.stage, Label: c.label, Detail: c.detail, StartedAt: start}
		got := progress([]bridge.Task{task})
		if got.Chip != c.label || got.Title != c.title || got.Text != task.Title || got.Detail != c.expanded || got.NotificationID != "reply:/search/x" || got.StartedAt != start.UnixMilli() {
			t.Errorf("%s: %+v", c.stage, got)
		}
		// Kotlin reads the flattened card fields on the top-level JSON object.
		b, err := json.Marshal(got)
		var fields map[string]any
		if err != nil || json.Unmarshal(b, &fields) != nil || fields["chip"] != c.label || fields["title"] != c.title || fields["notificationId"] != got.NotificationID || fields["startedAt"] != float64(start.UnixMilli()) {
			t.Errorf("invalid live update payload %s", b)
		}
	}
}

func TestPhoneParallelAndTemporary(t *testing.T) {
	tasks := []bridge.Task{
		{Title: "车票", Stage: "reading", Path: "/search/a"},
		{Title: strings.Repeat("花", 30), Label: "生成中", Path: "/search/b"},
		{Title: "餐厅", Label: "搜索中"},
		{Title: "景点", Label: "思考中"},
	}
	got := progress(tasks)
	if got.Chip != "阅读中" || got.Subtext != "4 项进行中" || got.Text != "车票" || got.Detail != "生成中　"+strings.Repeat("花", 18)+"…\n搜索中　餐厅" || got.NotificationID != "reply:/search/a" {
		t.Fatalf("parallel: %+v", got)
	}
	one := progress(tasks[2:3])
	if one.Subtext != "临时对话" || one.NotificationID != "reply:" || one.Detail != "" {
		t.Fatalf("temporary: %+v", one)
	}
}

func TestPhoneResults(t *testing.T) {
	for _, c := range []struct {
		status                       bridge.Status
		path, preview, title, detail string
	}{
		{bridge.Completed, "/search/a", "晴", "回答已完成", "晴"},
		{bridge.Completed, "/search/a", "天气", "回答已完成", ""},
		{bridge.Completed, "", "", "回答已完成", ""},
		{bridge.Failed, "/search/a", "partial", "回答未能生成", "打开对话后可重新尝试"},
		{bridge.Failed, "", "partial", "回答未能生成", "请返回应用重试"},
		{bridge.Disconnected, "/search/a", "partial", "连接已中断", "回答可能仍在生成，打开对话查看进度"},
		{bridge.Disconnected, "", "partial", "连接已中断", "回答状态暂时未知"},
	} {
		got := replyCard(bridge.Result{Task: bridge.Task{Path: c.path, Title: "天气"}, Status: c.status, Preview: c.preview})
		if got.Title != c.title || got.Detail != c.detail || got.Text != "天气" || got.Status != string(c.status) || got.NotificationID != notePrefix+c.path || (got.Subtext == "临时对话") != (c.path == "") {
			t.Errorf("%s: %+v", c.status, got)
		}
	}
}
