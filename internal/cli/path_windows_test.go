package cli

import (
	"fmt"
	"os"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// The PATH of the person running the tests stays out of it: they use a key
// of their own.
func TestChangeUserPath(t *testing.T) {
	name := fmt.Sprintf(`Software\next-search-cli-test-%d`, os.Getpid())
	key, _, err := registry.CreateKey(registry.CURRENT_USER, name, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	defer registry.DeleteKey(registry.CURRENT_USER, name)
	defer key.Close()
	const before = `%USERPROFILE%\bin;C:\Tools`
	if err := key.SetExpandStringValue("Path", before); err != nil {
		t.Fatal(err)
	}
	const dir = `C:\Program Files\next-search\bin`
	for _, step := range []struct {
		add, changed bool
		want         string
	}{{true, true, before + ";" + dir}, {true, false, before + ";" + dir}, {false, true, before}, {false, false, before}} {
		changed, err := changeUserPath(registry.CURRENT_USER, name, dir, step.add)
		got, kind, _ := key.GetStringValue("Path")
		if err != nil || changed != step.changed || got != step.want || kind != registry.EXPAND_SZ {
			t.Fatalf("%+v: changed %v to %q (type %d), %v", step, changed, got, kind, err)
		}
	}
}
