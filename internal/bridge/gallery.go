package bridge

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/Zker67/next-search-app/plugins/gallery"
)

// CanSaveImageToGallery lets the page offer a file picker on older systems.
func (b *ClientBridge) CanSaveImageToGallery(ctx context.Context) bool {
	return gallery.Available(ctx)
}

// SaveImageToGallery reports success only after Android publishes the image.
func (b *ClientBridge) SaveImageToGallery(ctx context.Context, p SavePayload) (bool, error) {
	if len(p.Data) == 0 || len(p.Data) > maxFile {
		return false, errPayload
	}
	err := gallery.Save(ctx, galleryName(p.Name), p.Data)
	return err == nil, err
}

func galleryName(name string) string {
	// Android derives the extension from the image. Leave room for it and
	// duplicate suffixes even when every character takes four UTF-8 bytes.
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	return cleanFileName(clip(stem, 58))
}
