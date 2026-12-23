package bridge

import (
	"context"

	"github.com/egoist/mygo"
)

// ClientReady tells that the page listens to the client's events.
func (b *ClientBridge) ClientReady(ctx context.Context) { b.hooks.Ready(mygo.CallerPage(ctx)) }

// Retry loads the site again, from the offline page.
func (b *ClientBridge) Retry() { b.hooks.Retry() }
