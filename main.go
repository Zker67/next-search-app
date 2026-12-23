// next-search-app is the client of next-search: the website in a window of
// its own on Windows, and an app on Android.
package main

import (
	"os"

	"github.com/Zker67/next-search-app/internal/shell"
)

func main() { os.Exit(shell.Run()) }
