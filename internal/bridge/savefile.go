package bridge

import (
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/egoist/mygo"
)

// SavePayload is a file the page made, as an export.
type SavePayload struct {
	Name string `json:"name"`
	Data []byte `json:"data"` // base64
}

const (
	maxFile     = 50 << 20
	maxFileName = 100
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
	if r := []rune(strings.TrimSuffix(name, ext)); len(r) > maxFileName {
		name = string(r[:maxFileName]) + ext
	}
	if name == "" {
		return "next-search"
	}
	return name
}
