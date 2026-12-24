// Package skills holds the Skill that tells AI assistants how to use the
// command line. The folder next to it can also be installed from GitHub.
package skills

import (
	_ "embed"
	"path/filepath"
	"strings"
)

//go:embed next-search/SKILL.md
var NextSearch string

const notFound = "- 找不到命令："

// For is the Skill with the place of program in it: an assistant that was
// open before the installation does not have it in its PATH yet.
func For(program string) string {
	if program == "" {
		return NextSearch
	}
	// Forward slashes work in every shell on Windows.
	program = filepath.ToSlash(program)
	if strings.Contains(program, " ") {
		program = `"` + program + `"`
	}
	return strings.Replace(NextSearch, notFound, notFound+"把 `next-search` 换成 `"+program+"`。还不行就", 1)
}
