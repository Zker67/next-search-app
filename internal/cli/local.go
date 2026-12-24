package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/term"

	"github.com/Zker67/next-search-app/skills"
)

// localCommand looks after this computer and never searches.
type localCommand struct {
	name, title, usage string
	run                func(*App, context.Context, []string) (int, error)
}

var localCommands []localCommand

func init() { // the functions refer to the list
	localCommands = []localCommand{
		{"setup", "一次配好：登录、加入 PATH、安装 Skill", "setup [--for claude|codex]", (*App).setup},
		{"login", "登录", "login", (*App).login},
		{"logout", "退出登录", "logout", (*App).logout},
		{"doctor", "检查安装、登录和连接", "doctor", (*App).doctor},
		{"skill", "安装、移除或查看 Skill", "skill install|remove [--for claude|codex]，或 skill show", (*App).skill},
		{"uninstall", "移除 Skill、PATH 和登录", "uninstall", (*App).uninstall},
		{"version", "显示版本", "version", (*App).version},
	}
}

func noArgs(args []string) error {
	if len(args) > 0 {
		return usagef("多余的内容 %s", args[0])
	}
	return nil
}

type account struct {
	Email      string `json:"email"`
	TokenName  string `json:"tokenName"`
	UsedToday  int    `json:"usedToday"`
	DailyLimit int    `json:"dailyLimit"`
}

func (c *client) account(ctx context.Context) (acc account, err error) {
	raw, err := c.get(ctx, "/api/agent/status")
	if err == nil && (json.Unmarshal(raw, &acc) != nil || acc.Email == "") {
		err = errors.New("这个网址不是 next-search")
	}
	return acc, err
}

func (a *App) login(ctx context.Context, args []string) (int, error) {
	if len(args) > 0 {
		// As an argument it would stay in the shell's history.
		return 0, usagef("令牌不要写在命令里，运行 next-search login 后再粘贴")
	}
	base := serverURL()
	if _, err := a.clientWith(base, ""); err != nil {
		return 0, err
	}
	token, err := a.askToken(base + "/settings?tab=agents")
	if err != nil {
		return 0, err
	}
	client, err := a.clientWith(base, token)
	if err != nil {
		return 0, err
	}
	acc, err := client.account(ctx)
	if err != nil {
		return 0, err
	}
	if err := saveToken(base, token); err != nil {
		return 0, fmt.Errorf("令牌有效，但没能保存：%w", err)
	}
	fmt.Fprintf(a.Stdout, "已登录 %s（%s）\n", acc.Email, acc.TokenName)
	return exitOK, nil
}

func (a *App) askToken(page string) (string, error) {
	var token string
	if in, ok := a.Stdin.(*os.File); ok && term.IsTerminal(int(in.Fd())) {
		fmt.Fprintf(a.Stderr, "在打开的网页里新建令牌并复制：\n%s\n\n粘贴令牌后按回车（不会显示）：", page)
		openBrowser(page)
		raw, err := term.ReadPassword(int(in.Fd()))
		fmt.Fprintln(a.Stderr)
		if err != nil {
			return "", err
		}
		token = string(raw)
	} else {
		var err error
		if token, err = readText(a.Stdin); err != nil {
			return "", err
		}
	}
	token = strings.TrimSpace(token)
	if !strings.HasPrefix(token, "nxs_") || strings.ContainsAny(token, " \r\n\t") {
		return "", usagef("这不是 next-search 的令牌，令牌以 nxs_ 开头。在 %s 新建", page)
	}
	return token, nil
}

func openBrowser(page string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", page)
	case "darwin":
		cmd = exec.Command("open", page)
	default:
		cmd = exec.Command("xdg-open", page)
	}
	if cmd.Start() == nil { // the address is shown as well
		_ = cmd.Process.Release()
	}
}

func (a *App) logout(_ context.Context, args []string) (int, error) {
	if err := noArgs(args); err != nil {
		return 0, err
	}
	if err := saveToken(serverURL(), ""); err != nil {
		return 0, err
	}
	fmt.Fprintln(a.Stdout, "已退出。令牌还有效，不再用时到网页的「设置 › AI 接入」撤销")
	return exitOK, nil
}

func (a *App) setup(ctx context.Context, args []string) (int, error) {
	targets, err := targetsOf(args)
	if err != nil {
		return 0, err
	}
	if targets == nil {
		targets = detectTargets()
	}
	client, err := a.client()
	if err == nil {
		_, err = client.account(ctx)
	}
	var failed *apiError
	switch {
	case err == nil:
		fmt.Fprintln(a.Stdout, "已经登录")
	case errors.Is(err, errSignIn), errors.As(err, &failed) && failed.Code == "UNAUTHORIZED":
		if _, err := a.login(ctx, nil); err != nil {
			return 0, err
		}
	default:
		return 0, err
	}

	code := exitOK
	if program, err := programPath(); err != nil {
		code = a.problem(err)
	} else if changed, err := addToPath(filepath.Dir(program)); err != nil {
		code = a.problem(fmt.Errorf("没能加入 PATH：%w", err))
	} else if changed {
		fmt.Fprintln(a.Stdout, "已加入 PATH")
	}
	if len(targets) == 0 {
		fmt.Fprintln(a.Stdout, "没有找到 Claude Code 或 Codex。装好后运行 next-search skill install --for claude 或 codex")
	}
	for _, target := range targets {
		if err := a.installSkill(target); err != nil {
			code = a.problem(err)
		}
	}
	if code == exitOK {
		fmt.Fprintln(a.Stdout, "\n配好了。重新打开终端和 AI 软件后，直接让它搜索就行")
	}
	return code, nil
}

func (a *App) problem(err error) int {
	fmt.Fprintln(a.Stderr, "错误："+err.Error())
	return exitFailed
}

func (a *App) installSkill(target string) error {
	path, err := skillPath(target)
	if err == nil {
		err = changeSkill(path, true)
	}
	if err != nil {
		return fmt.Errorf("%s 的 Skill 没装上：%w", targetName(target), err)
	}
	fmt.Fprintf(a.Stdout, "已为 %s 安装 Skill：%s\n", targetName(target), path)
	return nil
}

func (a *App) skill(_ context.Context, args []string) (int, error) {
	if len(args) == 0 {
		return 0, usagef("要写 install、remove 或 show")
	}
	action, rest := args[0], args[1:]
	switch action {
	case "show":
		if err := noArgs(rest); err != nil {
			return 0, err
		}
		fmt.Fprint(a.Stdout, skills.NextSearch)
		return exitOK, nil
	case "install", "remove":
	default:
		return 0, usagef("没有 skill %s。可以写 install、remove 或 show", action)
	}
	targets, err := targetsOf(rest)
	if err != nil {
		return 0, err
	}
	if targets == nil {
		if targets = detectTargets(); action == "remove" {
			targets = allTargets
		}
	}
	if len(targets) == 0 {
		return 0, usagef("没有找到 Claude Code 或 Codex，用 --for claude 或 --for codex 指定")
	}
	code := exitOK
	for _, target := range targets {
		if action == "install" {
			if err := a.installSkill(target); err != nil {
				code = a.problem(err)
			}
			continue
		}
		if err := a.removeSkill(target); err != nil {
			code = a.problem(err)
		}
	}
	return code, nil
}

func (a *App) removeSkill(target string) error {
	path, err := skillPath(target)
	if err != nil {
		return err
	}
	if inspectSkill(path).state == skillMissing {
		return nil
	}
	if err := changeSkill(path, false); err != nil {
		return fmt.Errorf("%s 的 Skill 没移除：%w", targetName(target), err)
	}
	fmt.Fprintf(a.Stdout, "已移除 %s 的 Skill\n", targetName(target))
	return nil
}

func (a *App) uninstall(_ context.Context, args []string) (int, error) {
	if err := noArgs(args); err != nil {
		return 0, err
	}
	code := exitOK
	for _, target := range allTargets {
		if err := a.removeSkill(target); err != nil {
			code = a.problem(err)
		}
	}
	if program, err := programPath(); err != nil {
		code = a.problem(err)
	} else if changed, err := removeFromPath(filepath.Dir(program)); err != nil {
		code = a.problem(fmt.Errorf("没能从 PATH 移除：%w", err))
	} else if changed {
		fmt.Fprintln(a.Stdout, "已从 PATH 移除")
	}
	if err := saveToken(serverURL(), ""); err != nil {
		code = a.problem(err)
	}
	fmt.Fprintln(a.Stdout, "已退出登录。令牌要到网页的「设置 › AI 接入」撤销")
	return code, nil
}

func (a *App) doctor(ctx context.Context, args []string) (int, error) {
	if err := noArgs(args); err != nil {
		return 0, err
	}
	code := exitOK
	report := func(ok bool, what, fix string) {
		mark := "✓"
		if !ok {
			mark, code = "✗", max(code, exitFailed)
		}
		fmt.Fprintln(a.Stdout, mark+" "+what)
		if !ok && fix != "" {
			fmt.Fprintln(a.Stdout, "  "+fix)
		}
	}

	program, err := programPath()
	report(err == nil, fmt.Sprintf("命令：%s（%s）", program, a.Version), "")
	if err == nil {
		switch found, _ := lookPath(); {
		case found == "":
			report(false, "PATH 里找不到 next-search", "运行 "+quoted(program)+" setup；刚配过的话，重新打开终端")
		case !samePath(found, program):
			report(false, "直接输入 next-search 运行的是另一个："+found, "调整 PATH 的顺序，或删掉不用的那个")
		default:
			report(true, "可以直接输入 next-search 运行", "")
		}
	}

	client, err := a.client()
	var acc account
	if err == nil {
		acc, err = client.account(ctx)
	}
	var failed *apiError
	switch {
	case err == nil:
		report(true, fmt.Sprintf("已登录 %s（%s），%s", acc.Email, acc.TokenName, serverURL()), "")
		report(acc.UsedToday < acc.DailyLimit, fmt.Sprintf("今天搜索 %d/%d 次", acc.UsedToday, acc.DailyLimit), "北京时间零点后恢复，历史仍可查看")
	case errors.Is(err, errSignIn), errors.As(err, &failed) && failed.Code == "UNAUTHORIZED":
		report(false, "没有登录，或令牌已撤销", "请用户在自己的终端里运行 next-search login")
		code = exitSignIn
	default:
		report(false, "连不上 "+serverURL()+"："+err.Error(), "检查网络；需要代理时设置环境变量 HTTPS_PROXY")
	}

	installed := false
	for _, target := range allTargets {
		path, err := skillPath(target)
		if err != nil {
			report(false, err.Error(), "")
			continue
		}
		name := targetName(target)
		switch state := inspectSkill(path); state.state {
		case skillCurrent:
			installed = true
			report(true, name+" 的 Skill 已安装", "")
		case skillOutdated:
			installed = true
			report(false, name+" 的 Skill 是旧版", "运行 next-search skill install --for "+target)
		case skillProtected:
			installed = true
			fmt.Fprintf(a.Stdout, "· %s 的 Skill：%s（%s）\n", name, state.problem, path)
		}
	}
	if !installed {
		fmt.Fprintln(a.Stdout, "· 没有安装 Skill，运行 next-search skill install")
	}
	return code, nil
}

func quoted(program string) string {
	if !strings.Contains(program, " ") {
		return program
	}
	return `"` + program + `"`
}
