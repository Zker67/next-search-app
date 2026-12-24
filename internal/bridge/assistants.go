//go:build !android

package bridge

import (
	"context"
	"errors"
	"net/url"
	"sync"

	"github.com/egoist/mygo"

	"github.com/Zker67/next-search-app/internal/cli"
)

// site is the server of the page that calls: the only one its token is for.
func site(ctx context.Context) (string, error) {
	if p := mygo.CallerPage(ctx); p != nil {
		if u, err := url.Parse(p.URL()); err == nil && u.Host != "" {
			return u.Scheme + "://" + u.Host, nil
		}
	}
	return "", errors.New("页面还没有准备好，请重试")
}

// Assistants tells the page's settings which AI assistants on this computer
// can search with next-search.
func (b *ClientBridge) Assistants(ctx context.Context) (cli.Assistants, error) {
	server, err := site(ctx)
	if err != nil {
		return cli.Assistants{}, err
	}
	return cli.InspectAssistants(ctx, server)
}

// ConnectAssistant installs the Skill for target ("" for none), after signing
// the command line in with token ("" keeps the one it has).
func (b *ClientBridge) ConnectAssistant(ctx context.Context, target, token string) error {
	server, err := site(ctx)
	if err != nil {
		return err
	}
	return cli.ConnectAssistant(server, target, token)
}

// RemoveAssistant takes the Skill of target away.
func (b *ClientBridge) RemoveAssistant(target string) error { return cli.RemoveAssistant(target) }

// updateAssistants runs once, as an update of the client brings a new Skill.
var updateAssistants = sync.OnceFunc(func() {
	if !mygo.IsDev() {
		go cli.UpdateAssistants()
	}
})
