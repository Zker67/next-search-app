// Package skills holds the Skill that tells AI assistants how to use the
// command line. The folder next to it can also be installed from GitHub.
package skills

import _ "embed"

//go:embed next-search/SKILL.md
var NextSearch string
