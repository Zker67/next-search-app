// Package deviceinfo tells the name of the device the app runs on.
package deviceinfo

import (
	"context"
	"os"

	"github.com/egoist/mygo"
)

// Name is the computer's name, or the phone's as its settings show it.
func Name(ctx context.Context) (string, error) {
	p := mygo.Native("deviceinfo")
	if !p.Available() {
		return os.Hostname()
	}
	var name string
	err := p.Call(ctx, "name", nil, &name)
	return name, err
}
