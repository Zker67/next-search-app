package shell

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/Zker67/next-search-app/internal/bridge"
	"github.com/Zker67/next-search-app/plugins/liveupdate"
)

// Keep the short chip independent of both the question and the expanded card.
// The first task is always the one the PendingIntent opens.
func progress(active []bridge.Task) liveupdate.Progress {
	t := active[0]
	card := phoneCard(t)
	chip := t.Label
	switch t.Stage {
	case "searching":
		card.Title = "正在搜索网页"
		if chip == "" {
			chip = "搜索中"
		}
		if query := searchDetail(t.Detail); query != "" && query != card.Text {
			card.Detail = "搜索词　" + query
		}
	case "reading":
		card.Title = "正在阅读网页"
		if chip == "" {
			chip = "阅读中"
		}
		if host := sourceHost(t.Detail); host != "" {
			card.Detail = "来源　" + host
		}
	case "writing":
		card.Title = "正在撰写回答"
		if chip == "" {
			chip = "生成中"
		}
	default:
		card.Title = "正在分析问题"
		if chip == "" {
			chip = "思考中"
		}
	}
	if len(active) > 1 {
		card.Subtext = fmt.Sprintf("%d 项进行中", len(active))
		lines := []string{}
		if card.Detail != "" {
			lines = append(lines, card.Detail)
		}
		for _, other := range active[1:min(len(active), 3)] {
			label := other.Label
			if label == "" {
				label = "进行中"
			}
			lines = append(lines, label+"　"+shortTopic(phoneCard(other).Text))
		}
		card.Detail = strings.Join(lines, "\n")
	}
	return liveupdate.Progress{Card: card, Chip: chip, StartedAt: t.StartedAt.UnixMilli()}
}

func phoneCard(t bridge.Task) liveupdate.Card {
	card := liveupdate.Card{NotificationID: notePrefix + t.Path, Text: t.Title}
	if t.Path == "" {
		card.Subtext = "临时对话"
	}
	if card.Text == "" {
		card.Text = "当前提问"
	}
	return card
}

func shortTopic(title string) string {
	runes := []rune(title)
	if len(runes) > 18 {
		return string(runes[:18]) + "…"
	}
	return title
}

// Tool URLs may contain credentials, private paths and signed query strings.
func sourceHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

func searchDetail(query string) string {
	if strings.Contains(query, "://") {
		return sourceHost(query)
	}
	return query
}

func replyCard(r bridge.Result) liveupdate.Card {
	card := phoneCard(r.Task)
	card.Status = string(r.Status)
	switch r.Status {
	case bridge.Failed:
		card.Title = "回答未能生成"
		card.Detail = "打开对话后可重新尝试"
		if r.Path == "" {
			card.Detail = "请返回应用重试"
		}
	case bridge.Disconnected:
		card.Title = "连接已中断"
		card.Detail = "回答可能仍在生成，打开对话查看进度"
		if r.Path == "" {
			card.Detail = "回答状态暂时未知"
		}
	case bridge.Completed:
		card.Title = "回答已完成"
		if r.Preview != card.Text {
			card.Detail = r.Preview
		}
	}
	return card
}
