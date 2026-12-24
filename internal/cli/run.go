// Package cli is the command line of next-search. The commands that search
// come from the server's list of tools (catalog.go), so new parameters work
// without a new version; the others look after this computer: signing in, the
// Skill and PATH.
package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"
)

// Exit codes, part of what scripts and docs/cli.md rely on.
const (
	exitOK = iota
	exitFailed
	exitUsage
	exitSignIn
)

// App is one run of the program.
type App struct {
	Version string
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
}

func New(version string) *App {
	return &App{Version: version, Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
}

// usageError is a mistake in how the command was written.
type usageError struct{ message string }

func (e usageError) Error() string { return e.message }

func usagef(format string, args ...any) error { return usageError{fmt.Sprintf(format, args...)} }

// Run does what args say and returns the exit code.
func (a *App) Run(ctx context.Context, args []string) int {
	code, err := a.run(ctx, args)
	if err == nil {
		return code
	}
	fmt.Fprintln(a.Stderr, "错误："+err.Error())
	var usage usageError
	var failed *apiError
	switch {
	case errors.As(err, &usage):
		return exitUsage
	case errors.Is(err, errSignIn), errors.As(err, &failed) && failed.Code == "UNAUTHORIZED":
		return exitSignIn
	case errors.As(err, &failed) && failed.Code == "INVALID_INPUT":
		return exitUsage
	}
	return exitFailed
}

func (a *App) run(ctx context.Context, args []string) (int, error) {
	if len(args) == 0 || slices.Contains([]string{"help", "--help", "-h"}, args[0]) {
		if len(args) > 1 {
			return a.run(ctx, []string{args[1], "--help"})
		}
		a.help(a.catalog(ctx, false))
		return exitOK, nil
	}
	name, rest := args[0], args[1:]
	for _, c := range localCommands {
		if c.name != name {
			continue
		}
		if wantsHelp(rest) {
			fmt.Fprintf(a.Stdout, "%s\n\n用法：next-search %s\n", c.title, c.usage)
			return exitOK, nil
		}
		return c.run(a, ctx, rest)
	}
	if name == "--version" {
		return a.version(ctx, rest)
	}

	list := a.catalog(ctx, false)
	tool, ok := list.find(name)
	if !ok && !list.fresh {
		list = a.catalog(ctx, true)
		tool, ok = list.find(name)
	}
	if !ok {
		return 0, usagef("没有 %s 这个命令。全部命令见 next-search help", name)
	}
	if wantsHelp(rest) {
		a.describe(tool)
		return exitOK, nil
	}
	call, err := parse(tool, rest, a.Stdin)
	if err != nil && !list.fresh {
		// The server may have learned a parameter since the list was kept.
		if newer, ok := a.catalog(ctx, true).find(name); ok && !call.readStdin {
			tool = newer
			call, err = parse(tool, rest, a.Stdin)
		}
	}
	if err != nil {
		return 0, usagef("%s。用法见 next-search %s --help", err, name)
	}
	return a.use(ctx, tool, call)
}

func wantsHelp(args []string) bool {
	for _, arg := range args {
		switch arg {
		case "--":
			return false
		case "--help", "-h":
			return true
		}
	}
	return false
}

// use runs a tool, and for an answer that is still being written keeps
// waiting for it with show.
func (a *App) use(ctx context.Context, tool Tool, call call) (int, error) {
	client, err := a.client()
	if err != nil {
		return 0, err
	}
	deadline := time.Now().Add(call.wait)
	waits := tool.has("waitSeconds")
	if waits {
		call.input["waitSeconds"] = waitFor(call.wait)
	}
	if tool.has("requestId") && call.input["requestId"] == nil {
		// Sent again as it is when the connection breaks: the question is
		// asked, and paid for, once.
		call.input["requestId"] = newRequestID()
	}
	out, err := client.use(ctx, tool.Name, call.input, !tool.Counted || tool.has("requestId"))
	if err != nil {
		if tool.has("requestId") && errors.Is(err, errUnsure) {
			return 0, fmt.Errorf("%w。提问可能已经提交，先运行 next-search history 看看，不要直接重问", err)
		}
		return 0, err
	}

	state := out.state()
	for waits && state.Status == "pending" && time.Until(deadline) >= time.Second {
		input := map[string]any{"id": state.ID, "waitSeconds": waitFor(time.Until(deadline))}
		for _, name := range []string{"all", "sources"} {
			if v, ok := call.input[name]; ok && tool.Name == "show" {
				input[name] = v
			}
		}
		next, err := client.use(ctx, "show", input, true)
		if err != nil {
			// The question stands: say how to get the answer later.
			fmt.Fprintf(a.Stderr, "等待回答时出错：%s\n", err)
			break
		}
		out, state = next, next.state()
	}

	if err := a.print(out, call.json); err != nil {
		return 0, err
	}
	if state.Status == "failed" || state.Status == "lost" {
		return exitFailed, nil
	}
	return exitOK, nil
}

// maxRequestWait is how long the server holds one request.
const maxRequestWait = 45 * time.Second

func waitFor(d time.Duration) int {
	return max(0, int(min(d, maxRequestWait).Seconds()))
}

func (a *App) print(out output, asJSON bool) error {
	if !asJSON {
		_, err := fmt.Fprintln(a.Stdout, strings.TrimRight(out.Text, "\n"))
		return err
	}
	return a.printJSON(out.Result)
}

func (a *App) printJSON(v any) error {
	e := json.NewEncoder(a.Stdout)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	return e.Encode(v)
}

func (a *App) help(list catalog) {
	fmt.Fprint(a.Stdout, "用 next-search 联网搜索，查看搜索历史。\n\n用法：next-search <命令> [参数]\n\n")
	for _, t := range list.Tools {
		fmt.Fprintf(a.Stdout, "  %-10s %s\n", t.Name, t.Title)
	}
	fmt.Fprintln(a.Stdout)
	for _, c := range localCommands {
		fmt.Fprintf(a.Stdout, "  %-10s %s\n", c.name, c.title)
	}
	fmt.Fprint(a.Stdout, "\n每个命令的参数见 next-search <命令> --help。\n")
}

func (a *App) describe(t Tool) {
	w := a.Stdout
	fmt.Fprintf(w, "%s\n%s\n\n用法：next-search %s", t.Title, t.Description, t.Name)
	if p, ok := t.Input.get(t.Positional); ok {
		word := "<" + kebab(p.Name) + ">"
		if p.Type == "array" {
			word += " ..."
		}
		if !slices.Contains(t.Input.Required, p.Name) {
			word = "[" + word + "]"
		}
		fmt.Fprintf(w, " %s", word)
	}
	fmt.Fprint(w, " [参数]\n\n")
	for _, p := range t.Input.Properties {
		if managed(p.Name) {
			continue
		}
		flag := "--" + kebab(p.Name)
		if p.Name == t.Positional {
			flag = "<" + kebab(p.Name) + ">"
		} else if p.Type != "boolean" {
			flag += " <值>"
		}
		fmt.Fprintf(w, "  %s\n      %s%s\n", flag, p.Description, p.notes())
	}
	if t.has("waitSeconds") {
		fmt.Fprintf(w, "  --wait <秒>\n      最多等多久，默认 %d；到时间还没写完就给出编号，之后用 show 接着等\n", int(defaultWait.Seconds()))
	}
	fmt.Fprint(w, "  --json\n      输出完整的 JSON，给程序用\n")
	if p, ok := t.Input.get(t.Positional); ok && p.Type == "string" {
		fmt.Fprintf(w, "\n<%s> 写 - 时从标准输入读，适合很长或带引号的内容。\n", kebab(p.Name))
	}
	if len(t.Examples) > 0 {
		fmt.Fprintf(w, "\n示例：\n  %s\n", strings.Join(t.Examples, "\n  "))
	}
}

func (a *App) version(context.Context, []string) (int, error) {
	fmt.Fprintln(a.Stdout, "next-search "+cmp.Or(a.Version, "dev"))
	return exitOK, nil
}
