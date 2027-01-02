package bridge

import (
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"
)

// SavePayload is a file the page made, as an export.
type SavePayload struct {
	Name string `json:"name"`
	Data []byte `json:"data"` // base64
}

const (
	maxFile      = 50 << 20
	maxFileName  = 100
	maxNameBytes = 240 // leave room below Android's 255-byte filename limit
	shareTTL     = time.Hour
)

// SaveFile has the user choose where the file goes and reports whether it was
// saved, not canceled. Android's web view downloads nothing by itself;
// desktops need no such thing.
func (b *ClientBridge) SaveFile(p SavePayload) (bool, error) {
	if len(p.Data) == 0 || len(p.Data) > maxFile {
		return false, errPayload
	}
	dir, err := os.MkdirTemp("", "save-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(dir)
	name := cleanFileName(p.Name)
	file := filepath.Join(dir, "file"+filepath.Ext(name))
	if err := os.WriteFile(file, p.Data, 0o600); err != nil {
		return false, err
	}
	saved, err := mygo.Dialog.SaveCopy(file, name)
	return saved != "", err
}

// ShareFile writes the exported file into the app's FileProvider-accessible
// cache directory and opens the system share sheet (Android ACTION_SEND).
// Files stay until pruned on later shares because Android's chooser hands the
// URI to the chosen app asynchronously after Share returns.
func (b *ClientBridge) ShareFile(p SavePayload) (bool, error) {
	if len(p.Data) == 0 || len(p.Data) > maxFile {
		return false, errPayload
	}
	root, err := shareCacheDir()
	if err != nil {
		return false, err
	}
	pruneOldShares(root, shareTTL)

	dir, err := os.MkdirTemp(root, "s-")
	if err != nil {
		return false, err
	}
	name := cleanFileName(p.Name)
	file := filepath.Join(dir, name)
	if err := os.WriteFile(file, p.Data, 0o600); err != nil {
		os.RemoveAll(dir)
		return false, err
	}
	if err := mygo.Share(mygo.ShareOptions{
		Files: []string{file},
		Title: name,
	}); err != nil {
		os.RemoveAll(dir)
		return false, err
	}
	return true, nil
}

func shareCacheDir() (string, error) {
	base, err := mygo.App.Path(mygo.PathCache)
	if err != nil || base == "" {
		base = os.TempDir()
	}
	root := filepath.Join(base, "next-search-share")
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", err
	}
	return root, nil
}

// pruneOldShares deletes share directories older than maxAge so temporary
// shared exports do not accumulate on the device.
func pruneOldShares(root string, maxAge time.Duration) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-maxAge)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		_ = os.RemoveAll(filepath.Join(root, entry.Name()))
	}
}

// cleanFileName leaves nothing in name that leads to another folder or that
// file systems refuse.
func cleanFileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(name, ". ")
	ext := filepath.Ext(name)
	// A very long suffix is part of the title, not a file extension.
	if len(ext) > 24 {
		ext = ""
	}
	stem := strings.TrimSuffix(name, ext)
	for i, count := 0, 0; i < len(stem); count++ {
		_, n := utf8.DecodeRuneInString(stem[i:])
		if count >= maxFileName || i+n+len(ext) > maxNameBytes {
			stem = stem[:i]
			break
		}
		i += n
	}
	name = strings.Trim(stem+ext, ". ")
	if name == "" {
		return "next-search"
	}
	return name
}
