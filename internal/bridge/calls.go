package bridge

import (
	"context"

	"github.com/egoist/mygo"

	"github.com/Zker67/next-search-app/plugins/deviceinfo"
)

// ClientReady tells that the page listens to the client's events.
func (b *ClientBridge) ClientReady(ctx context.Context) {
	b.hooks.Ready(mygo.CallerPage(ctx))
	updateAssistants()
}

// Retry loads the site again, from the offline page.
func (b *ClientBridge) Retry() { b.hooks.Retry() }

// Device is what the site's list of signed-in devices shows of this one.
type Device struct {
	Name string `json:"name"`
}

// DeviceInfo tells what a web page cannot find out by itself.
func (b *ClientBridge) DeviceInfo(ctx context.Context) (Device, error) {
	name, err := deviceinfo.Name(ctx)
	return Device{Name: clip(name, maxName)}, err
}
