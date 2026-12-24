package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// What the settings of the Windows client do with one click. It works on the
// files of the command line that comes with the client, so terminals and
// assistants are signed in as well.

// Assistants is the state of this computer.
type Assistants struct {
	Program    string      `json:"program"` // "" when this client has no command line
	TokenID    string      `json:"tokenId"` // "" when not signed in, or no longer
	Assistants []Assistant `json:"assistants"`
}

type Assistant struct {
	Target  string `json:"target"`
	Name    string `json:"name"`
	State   string `json:"state"` // missing, current, outdated or protected
	Problem string `json:"problem"`
}

var assistantsMu sync.Mutex

// clientProgram is the command line next to the client.
func clientProgram() string {
	self, err := programPath()
	if err != nil {
		return ""
	}
	program := filepath.Join(filepath.Dir(self), "bin", "next-search.exe")
	if info, err := os.Stat(program); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return program
}

// InspectAssistants tells what is installed, and asks server whether the
// command line is still signed in there.
func InspectAssistants(ctx context.Context, server string) (Assistants, error) {
	return inspectAssistants(ctx, server, clientProgram())
}

func inspectAssistants(ctx context.Context, server, program string) (Assistants, error) {
	found := Assistants{Program: program, Assistants: []Assistant{}}
	if program == "" {
		return found, nil
	}
	for _, target := range allTargets {
		path, err := skillPath(target)
		if err != nil {
			return found, err
		}
		status := inspectSkill(path, program)
		found.Assistants = append(found.Assistants, Assistant{target, targetName(target), status.state.String(), status.problem})
	}
	if token, err := loadToken(server); err == nil {
		if client, err := New("client").clientWith(server, token); err == nil {
			if acc, err := client.account(ctx); err == nil {
				found.TokenID = acc.TokenID
			}
		}
	}
	return found, nil
}

// ConnectAssistant signs the command line in with token, unless it is "",
// and installs the Skill for target. Without a target it only signs in.
func ConnectAssistant(server, target, token string) error {
	return connectAssistant(server, target, token, clientProgram())
}

func connectAssistant(server, target, token, program string) error {
	assistantsMu.Lock()
	defer assistantsMu.Unlock()
	if program == "" {
		return errors.New("没有找到随客户端安装的命令行，请重新安装客户端")
	}
	if target != "" && !slices.Contains(allTargets, target) || token != "" && !validToken(token) {
		return errors.New("请求无效")
	}
	if token != "" {
		if err := saveToken(server, token); err != nil {
			return errors.New("没能保存登录：" + err.Error())
		}
	}
	// The Skill has the full path, so assistants work without PATH.
	_, _ = addToPath(filepath.Dir(program))
	if target == "" {
		return nil
	}
	path, err := skillPath(target)
	if err != nil {
		return err
	}
	return changeSkill(path, program, true)
}

// RemoveAssistant takes the Skill of target away.
func RemoveAssistant(target string) error {
	assistantsMu.Lock()
	defer assistantsMu.Unlock()
	if !slices.Contains(allTargets, target) {
		return errors.New("请求无效")
	}
	path, err := skillPath(target)
	if err != nil {
		return err
	}
	return changeSkill(path, "", false)
}

// UpdateAssistants brings the Skills that are installed, and that nobody
// edited, up to this version of the client.
func UpdateAssistants() { updateAssistants(clientProgram()) }

func updateAssistants(program string) {
	assistantsMu.Lock()
	defer assistantsMu.Unlock()
	if program == "" {
		return
	}
	for _, target := range allTargets {
		if path, err := skillPath(target); err == nil && inspectSkill(path, program).state == skillOutdated {
			_ = changeSkill(path, program, true) // the settings show that it is not current
		}
	}
}

func validToken(token string) bool {
	return strings.HasPrefix(token, tokenPrefix) && len(token) <= 200 && !strings.ContainsAny(token, " \r\n\t")
}
