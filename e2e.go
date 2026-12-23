//go:build e2e

package main

// The automation plugin lets a test read and press the title bar from outside
// (docs/README.md). Releases leave it out.
import _ "github.com/egoist/mygo/plugins/automation"
