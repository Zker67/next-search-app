package cli

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/Zker67/next-search-app/skills"
)

// Installing the Skill and PATH follow Vibe Atlas (internal/cli/setup.go
// there); fix problems they share in both.

// allTargets are the assistants with a folder for Skills.
var allTargets = []string{"claude", "codex"}

func targetName(target string) string {
	return map[string]string{"claude": "Claude Code", "codex": "Codex"}[target]
}

// targetsOf reads --for; nil when it is not given.
func targetsOf(args []string) ([]string, error) {
	var targets []string
	for i := 0; i < len(args); i++ {
		flag, value, inline := strings.Cut(args[i], "=")
		if flag != "--for" {
			return nil, usagef("没有 %s 这个参数", args[i])
		}
		if !inline {
			if i++; i == len(args) {
				return nil, usagef("--for 缺少值，可以写 claude 或 codex")
			}
			value = args[i]
		}
		for target := range strings.SplitSeq(value, ",") {
			if !slices.Contains(allTargets, target) {
				return nil, usagef("--for 没有 %s，可以写 claude 或 codex", target)
			}
			if !slices.Contains(targets, target) {
				targets = append(targets, target)
			}
		}
	}
	return targets, nil
}

// detectTargets returns the assistants that this user has.
func detectTargets() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	var found []string
	for _, target := range allTargets {
		dir := filepath.Join(home, "."+target)
		if target == "claude" && os.Getenv("CLAUDE_CONFIG_DIR") != "" {
			dir = os.Getenv("CLAUDE_CONFIG_DIR")
		}
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			found = append(found, target)
		}
	}
	return found
}

func skillPath(target string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	// Codex finds personal Skills in the shared .agents folder.
	base := filepath.Join(home, ".agents")
	if target == "claude" {
		if base = os.Getenv("CLAUDE_CONFIG_DIR"); base == "" {
			base = filepath.Join(home, ".claude")
		}
	}
	if !filepath.IsAbs(base) {
		return "", errors.New("CLAUDE_CONFIG_DIR 必须是绝对路径")
	}
	return filepath.Join(base, "skills", "next-search", "SKILL.md"), nil
}

const skillMark = "\n<!-- next-search-managed "

// managedSkill ends with the hash of what was installed, so a later version
// recognizes an older one that nobody edited.
func managedSkill(body string) string {
	return body + fmt.Sprintf("%s%x -->\n", skillMark, sha256.Sum256([]byte(body)))
}

type skillState int

const (
	skillMissing skillState = iota
	skillCurrent
	skillOutdated
	skillProtected // someone else's, edited, or unreadable: left alone
)

func (s skillState) String() string {
	return [...]string{"missing", "current", "outdated", "protected"}[s]
}

type skillStatus struct {
	state   skillState
	problem string
}

// inspectSkill compares with what program would install.
func inspectSkill(path, program string) skillStatus {
	protected := func(problem string) skillStatus { return skillStatus{skillProtected, problem} }
	if info, err := os.Lstat(filepath.Dir(path)); err == nil && !info.IsDir() {
		return protected("同名目录是链接或文件，已保留原样")
	}
	info, err := os.Lstat(path)
	switch {
	case os.IsNotExist(err):
		return skillStatus{state: skillMissing}
	case err != nil:
		return protected(err.Error())
	case !info.Mode().IsRegular() || info.Size() > 1<<20:
		return protected("已有同名文件或链接，已保留原样")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return protected(err.Error())
	}
	i := bytes.LastIndex(data, []byte(skillMark))
	switch {
	case i < 0 || managedSkill(string(data[:i])) != string(data):
		return protected("已有自己写的或改过的 SKILL.md，已保留原样")
	case string(data[:i]) != skills.For(program):
		return skillStatus{state: skillOutdated}
	}
	return skillStatus{state: skillCurrent}
}

func changeSkill(path, program string, install bool) error {
	current := inspectSkill(path, program)
	switch {
	case current.state == skillProtected:
		return errors.New(current.problem)
	case install && current.state == skillCurrent, !install && current.state == skillMissing:
		return nil
	case install:
		return writeFile(path, []byte(managedSkill(skills.For(program))))
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	_ = os.Remove(filepath.Dir(path)) // only when it is empty
	return nil
}

func programPath() (string, error) {
	program, err := os.Executable()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(program); err == nil {
		program = real
	}
	return program, nil
}

// lookPath is what typing next-search runs, or "".
func lookPath() (string, error) {
	found, err := exec.LookPath("next-search")
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(found); err == nil {
		found = real
	}
	return found, nil
}

func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// editPath adds dir to a PATH or takes it out, and leaves the spelling, order
// and variables of the other entries as they are.
func editPath(path, dir string, add bool) (string, error) {
	sep := string(os.PathListSeparator)
	if !filepath.IsAbs(dir) || strings.ContainsAny(dir, sep+"\"\r\n%") {
		return "", errors.New("这个位置不能安全地加入 PATH，请用完整路径运行")
	}
	var kept []string
	present := false
	for part := range strings.SplitSeq(path, sep) {
		if part != "" && samePath(strings.Trim(part, `"`), dir) {
			present = true
			if !add {
				continue
			}
		}
		kept = append(kept, part)
	}
	switch {
	case add == present && add, !add && !present:
		return path, nil
	case add && path == "":
		return dir, nil
	case add:
		return strings.TrimRight(path, sep) + sep + dir, nil
	}
	return strings.Join(kept, sep), nil
}
