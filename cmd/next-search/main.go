// Command next-search searches with next-search from a terminal, for people
// and for AI assistants. It talks to the server itself: the desktop client,
// which has the same name, need not run or even be installed.
package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/Zker67/next-search-app/internal/cli"
)

// version is set by scripts/build-cli.sh.
var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := cli.New(version).Run(ctx, os.Args[1:])
	stop()
	os.Exit(code)
}
