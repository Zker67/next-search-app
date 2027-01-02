package gallery

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestImageHandoff(t *testing.T) {
	cache := t.TempDir()
	app := filepath.Join(cache, "next-search")
	if err := os.Mkdir(app, 0700); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join("..", "..", "resources", "icon.png"))
	if err != nil {
		t.Fatal(err)
	}
	for _, result := range []error{nil, errors.New("native failure")} {
		var path string
		err = withImageFile(app, "image", data, func(args map[string]string) error {
			path = args["file"]
			if args["name"] != "image" || filepath.Dir(path) != app {
				t.Fatalf("lost the private cache subdirectory: %q", path)
			}
			got, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(got, data) {
				t.Fatalf("temporary image unreadable or changed: %v", err)
			}
			if cp := os.Getenv("GALLERY_TEST_CLASSPATH"); cp != "" && result == nil {
				out := filepath.Join(t.TempDir(), "saved.png")
				cmd := exec.CommandContext(t.Context(), "java", "-cp", cp, "dev.mygo.ImageFileTestKt", cache, path, out)
				if msg, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("Kotlin handoff: %v: %s", err, msg)
				}
				saved, err := os.ReadFile(out)
				if err != nil || !bytes.Equal(saved, data) {
					t.Fatalf("Kotlin output missing or changed: %v", err)
				}
				t.Logf("Go to Kotlin: %d bytes identical", len(saved))
			}
			return result
		})
		if err != result || path == "" {
			t.Fatalf("unexpected handoff result: %v", err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("temporary file not cleaned up: %v", err)
		}
	}
}

func TestCacheFailure(t *testing.T) {
	err := withImageFile(filepath.Join(t.TempDir(), "missing"), "image", []byte("test"), func(map[string]string) error {
		t.Fatal("tried to save a missing file")
		return nil
	})
	if err != errCache {
		t.Fatalf("expected a safe cache error, got %v", err)
	}
}
