// Package gallery publishes images to the phone's photo library.
package gallery

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
)

// Available reports whether saving needs neither a picker nor a permission.
func Available(ctx context.Context) bool {
	p := mygo.Native("gallery")
	var supported bool
	return p.Available() && p.Call(ctx, "available", nil, &supported) == nil && supported
}

// Save sends the plugin only a cache filename. Passing the image a second
// time as base64 would make the Android UI thread parse a large JSON string.
func Save(ctx context.Context, name string, data []byte) error {
	p := mygo.Native("gallery")
	if !p.Available() {
		return errors.ErrUnsupported
	}
	cache, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(cache, "gallery-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if closeErr := f.Close(); err != nil {
		return err
	} else if closeErr != nil {
		return closeErr
	}
	args := map[string]string{"file": filepath.Base(f.Name()), "name": name}
	return p.Call(ctx, "save", args, nil)
}
