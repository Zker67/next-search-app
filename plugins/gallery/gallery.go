// Package gallery publishes images to the phone's photo library.
package gallery

import (
	"context"
	"errors"
	"os"

	"github.com/egoist/mygo"
)

// Available reports whether saving needs neither a picker nor a permission.
func Available(ctx context.Context) bool {
	p := mygo.Native("gallery")
	var supported bool
	return p.Available() && p.Call(ctx, "available", nil, &supported) == nil && supported
}

var errCache = errors.New("GalleryCache")

// Save hands the plugin the path generated here, never a path from the page.
func Save(ctx context.Context, name string, data []byte) error {
	p := mygo.Native("gallery")
	if !p.Available() {
		return errors.ErrUnsupported
	}
	cache, err := mygo.App.Path(mygo.PathCache)
	if err != nil || cache == "" {
		return errCache
	}
	return withImageFile(cache, name, data, func(args map[string]string) error {
		return p.Call(ctx, "save", args, nil)
	})
}

func withImageFile(cache, name string, data []byte, consume func(map[string]string) error) error {
	f, err := os.CreateTemp(cache, "gallery-")
	if err != nil {
		return errCache
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if closeErr := f.Close(); err != nil || closeErr != nil {
		return errCache
	}
	// PathCache includes the app name below Android's cacheDir.
	return consume(map[string]string{"file": f.Name(), "name": name})
}
