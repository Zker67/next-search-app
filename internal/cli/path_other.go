//go:build !windows

package cli

import "fmt"

// addToPath leaves the files of the user's shell alone and says what to do.
func addToPath(dir string) (bool, error) {
	if found, _ := lookPath(); found != "" {
		return false, nil
	}
	return false, fmt.Errorf("请在终端的配置文件里加一行 export PATH=\"%s:$PATH\"", dir)
}

func removeFromPath(string) (bool, error) { return false, nil }
