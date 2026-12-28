// Package imagepicker gives Android's WebView the complete photo selection.
package imagepicker

import (
	"context"
	"log"
	"time"

	"github.com/egoist/mygo"
)

// Attach announces support only after the native handler is in place. A
// navigation creates a new JS context even when the WebView stays the same.
func Attach(win *mygo.Window, origin string) {
	// MyGo's Android backend uses the native window handle as HostImpl's key.
	args := map[string]any{"window": win.NativeHandle(), "origin": origin}
	win.Page().OnDidFinishLoad(func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := mygo.Native("imagepicker").Call(ctx, "attach", args, nil); err != nil {
				log.Println("attach image picker:", err)
			}
		}()
	})
}
