package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Zker67/next-search-app/skills"
)

const testToken = "nxs_test-token"

func TestMain(m *testing.M) {
	openPage = func(string) { panic("a test opened the browser") }
	os.Exit(m.Run())
}

type request struct {
	path  string
	input map[string]any
}

// fakeServer answers as next-search does: errors, pending answers and the
// list of tools. reply decides about the tools.
type fakeServer struct {
	*httptest.Server
	mu        sync.Mutex
	requests  []request
	challenge string // of the page that was opened last
	reply     func(n int, r request) (status int, body string)
}

func (f *fakeServer) seen(path string) (found []request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.requests {
		if r.path == path {
			found = append(found, r)
		}
	}
	return found
}

func toolOutput(result, text string) string {
	quoted, _ := json.Marshal(text)
	return fmt.Sprintf(`{"result":%s,"text":%s}`, result, quoted)
}

func newFake(t *testing.T, reply func(n int, r request) (int, string)) *fakeServer {
	t.Helper()
	f := &fakeServer{reply: reply}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/agent/connect" {
			var in map[string]string
			_ = json.NewDecoder(r.Body).Decode(&in)
			f.mu.Lock()
			challenge := f.challenge
			f.mu.Unlock()
			sum := sha256.Sum256([]byte(in["verifier"]))
			if in["code"] != "good" || base64.RawURLEncoding.EncodeToString(sum[:]) != challenge {
				w.WriteHeader(http.StatusUnauthorized)
				fmt.Fprint(w, `{"error":{"code":"UNAUTHORIZED","message":"授权无效或已过期"}}`)
				return
			}
			fmt.Fprintf(w, `{"token":%q}`, testToken)
			return
		}
		if r.URL.Path == "/connect" { // where the browser ends up
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"error":{"code":"UNAUTHORIZED","message":"令牌无效或已撤销"}}`)
			return
		}
		one := request{path: strings.TrimPrefix(r.URL.Path, "/api/agent/")}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &one.input)
		f.mu.Lock()
		f.requests = append(f.requests, one)
		n := len(f.requests)
		f.mu.Unlock()
		switch one.path {
		case "status":
			fmt.Fprint(w, `{"email":"me@example.com","tokenId":"t1","tokenName":"书房","usedToday":3,"dailyLimit":100}`)
		case "tools":
			_, _ = w.Write(builtin)
		default:
			status, body := f.reply(n, one)
			if status == 0 { // break the connection
				conn, _, _ := w.(http.Hijacker).Hijack()
				conn.Close()
				return
			}
			w.WriteHeader(status)
			fmt.Fprint(w, body)
		}
	}))
	t.Cleanup(f.Close)
	retryDelay = time.Millisecond
	t.Setenv(urlEnv, f.URL)
	t.Setenv(tokenEnv, testToken)
	t.Setenv(dirEnv, t.TempDir())
	return f
}

type result struct {
	code        int
	out, errOut string
}

func runCLI(stdin string, args ...string) result {
	var out, errOut bytes.Buffer
	a := &App{Version: "1.2.3", Stdin: strings.NewReader(stdin), Stdout: &out, Stderr: &errOut}
	code := a.Run(context.Background(), args)
	return result{code, out.String(), errOut.String()}
}

func want(t *testing.T, r result, code int, parts ...string) {
	t.Helper()
	if r.code != code {
		t.Fatalf("exit code %d, want %d\n%s%s", r.code, code, r.out, r.errOut)
	}
	for _, part := range parts {
		if !strings.Contains(r.out+r.errOut, part) {
			t.Fatalf("no %q in\n%s%s", part, r.out, r.errOut)
		}
	}
	if strings.Contains(r.out+r.errOut, testToken) {
		t.Fatalf("the token is shown:\n%s%s", r.out, r.errOut)
	}
}

func TestAskWaitsForTheAnswer(t *testing.T) {
	f := newFake(t, func(_ int, r request) (int, string) {
		if r.path == "tools/ask" {
			return 200, toolOutput(`{"id":"c1","status":"pending"}`, "还没写完")
		}
		return 200, toolOutput(`{"id":"c1","status":"done","title":"<b>&"}`, "回答在这里")
	})
	want(t, runCLI("", "ask", "新显示器", "有哪些", "--mode=think"), exitOK, "回答在这里")
	asked := f.seen("tools/ask")
	if len(asked) != 1 || asked[0].input["question"] != "新显示器 有哪些" || asked[0].input["mode"] != "think" || asked[0].input["waitSeconds"] != 45.0 {
		t.Fatalf("asked %+v", asked)
	}
	if shown := f.seen("tools/show"); len(shown) != 1 || shown[0].input["id"] != "c1" {
		t.Fatalf("shown %+v", shown)
	}
	want(t, runCLI("", "ask", "问", "--json"), exitOK, `"title": "<b>&"`)
}

func TestAskGivesUpWaiting(t *testing.T) {
	f := newFake(t, func(int, request) (int, string) {
		return 200, toolOutput(`{"id":"c1","status":"pending"}`, "接着等：next-search show c1")
	})
	want(t, runCLI("", "ask", "问", "--wait", "0"), exitOK, "next-search show c1")
	if len(f.seen("tools/show")) != 0 {
		t.Fatal("waited although told not to")
	}
}

func TestLostConnectionsAskOnce(t *testing.T) {
	f := newFake(t, func(n int, _ request) (int, string) {
		if n < 4 { // the list of tools is the first request
			return []int{0, 502}[n%2], "<html>bad gateway</html>"
		}
		return 200, toolOutput(`{"id":"c1","status":"done"}`, "好了")
	})
	want(t, runCLI("", "ask", "问"), exitOK, "好了")
	asked := f.seen("tools/ask")
	if len(asked) != 3 {
		t.Fatalf("%d attempts", len(asked))
	}
	id, _ := asked[0].input["requestId"].(string)
	if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(id) {
		t.Fatalf("requestId %q", id)
	}
	for _, r := range asked {
		if r.input["requestId"] != id {
			t.Fatal("another requestId: the question would be asked twice")
		}
	}

	f.reply = func(int, request) (int, string) { return 0, "" }
	want(t, runCLI("", "ask", "问"), exitFailed, "不要直接重问")
	before := len(f.seen("tools/sources"))
	want(t, runCLI("", "sources", "a"), exitFailed, "连接断了")
	if n := len(f.seen("tools/sources")) - before; n != 1 {
		t.Fatalf("sources sent %d times: each costs", n)
	}
}

func TestExitCodes(t *testing.T) {
	f := newFake(t, func(_ int, r request) (int, string) {
		switch r.input["question"] {
		case "失败":
			return 200, toolOutput(`{"id":"c1","status":"failed"}`, "没有得到回答")
		case "限额":
			return 429, `{"error":{"code":"DAILY_LIMIT","message":"今天的次数已用完"}}`
		}
		return 400, `{"error":{"code":"INVALID_INPUT","message":"question：太长"}}`
	})
	want(t, runCLI("", "ask", "失败"), exitFailed, "没有得到回答")
	want(t, runCLI("", "ask", "限额"), exitFailed, "今天的次数已用完")
	want(t, runCLI("", "ask", "别的"), exitUsage, "太长")
	sent := len(f.requests)
	for _, args := range [][]string{{"ask"}, {"ask", "问", "--nope"}, {"ask", "问", "--mode", "deep"}, {"ask", "问", "--mode"}, {"ask", "问", "--wait", "x"}, {"history", "--limit", "many"}, {"ask", ""}, {"ask", "问", "--request-id", "x"}} {
		want(t, runCLI("", args...), exitUsage, "next-search "+args[0]+" --help")
	}
	want(t, runCLI("", "delete"), exitUsage, "没有 delete 这个命令")
	for _, r := range f.requests[sent:] {
		if r.path != "tools" {
			t.Fatalf("sent %s although the command is wrong", r.path)
		}
	}
	t.Setenv(tokenEnv, "nxs_revoked")
	want(t, runCLI("", "ask", "问"), exitSignIn, "令牌无效")
	t.Setenv(tokenEnv, "")
	want(t, runCLI("", "ask", "问"), exitSignIn, "next-search login")
}

func TestLongTextFromStdin(t *testing.T) {
	f := newFake(t, func(int, request) (int, string) { return 200, toolOutput(`{"status":"done"}`, "好") })
	text := "第一行 \"引号\" 'single' $HOME\n第二行 --mode"
	want(t, runCLI("\ufeff"+text+"\n", "ask", "-"), exitOK)
	want(t, runCLI("", "ask", "--", "--mode 是什么"), exitOK)
	asked := f.seen("tools/ask")
	if asked[0].input["question"] != text || asked[1].input["question"] != "--mode 是什么" {
		t.Fatalf("%q", asked)
	}
	want(t, runCLI("\xff\xfe", "ask", "-"), exitUsage, "UTF-8")
	want(t, runCLI(strings.Repeat("长", maxStdin), "ask", "-"), exitUsage, "太长")
}

func TestToolsComeFromTheServer(t *testing.T) {
	f := newFake(t, func(int, request) (int, string) { return 200, toolOutput(`{}`, "好") })
	saved := builtin
	defer func() { builtin = saved }()
	want(t, runCLI("", "guide"), exitOK)
	want(t, runCLI("", "guide"), exitOK)
	if n := len(f.seen("tools")); n != 1 {
		t.Fatalf("asked for the list %d times", n)
	}
	// The server learns a parameter while an older list is kept.
	builtin = bytes.Replace(saved, []byte(`"topic": {`), []byte(`"level": {"type":"integer","description":"深度"}, "topic": {`), -1)
	want(t, runCLI("", "guide", "--level", "2"), exitOK)
	if last := f.requests[len(f.requests)-1]; last.input["level"] != 2.0 {
		t.Fatalf("sent %+v", last)
	}
	// Without a server the list kept is still good for help.
	f.Close()
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(catalogFile(), old, old); err != nil {
		t.Fatal(err)
	}
	want(t, runCLI("", "guide", "--help"), exitOK, "--level")
}

func TestLogin(t *testing.T) {
	f := newFake(t, func(int, request) (int, string) { return 200, toolOutput(`{}`, "好") })
	t.Setenv(tokenEnv, "")
	want(t, runCLI("", "login", testToken+"x"), exitUsage, "不要写在命令里")
	want(t, runCLI("sk-other\n", "login", "--paste"), exitUsage, "nxs_")
	want(t, runCLI("nxs_wrong\n", "login", "--paste"), exitSignIn, "令牌无效")
	want(t, runCLI("", "guide"), exitSignIn)
	want(t, runCLI(testToken+"\r\n", "login", "--paste"), exitOK, "me@example.com", "书房")
	want(t, runCLI("", "guide"), exitOK, "好")
	file, _ := tokenFile()
	raw, err := os.ReadFile(file)
	if err != nil || bytes.Contains(raw, []byte(testToken)) {
		t.Fatalf("tokens.json: %s %v", raw, err)
	}
	// Another server does not get this one's token.
	t.Setenv(urlEnv, "http://127.0.0.1:1")
	want(t, runCLI("", "guide"), exitSignIn)
	t.Setenv(urlEnv, "http://search.example.com")
	want(t, runCLI(testToken, "login", "--paste"), exitUsage, "https")
	t.Setenv(urlEnv, f.URL)
	want(t, runCLI("", "logout"), exitOK, "撤销")
	want(t, runCLI("", "guide"), exitSignIn)
}

// home moves the folders of this user to an empty place.
func home(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("USERPROFILE", dir)
	t.Setenv("HOME", dir)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	return dir
}

func TestSkillKeepsWhatTheUserWrote(t *testing.T) {
	dir := home(t)
	want(t, runCLI("", "skill", "install"), exitUsage, "没有找到")
	if err := os.Mkdir(filepath.Join(dir, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, ".claude", "skills", "next-search", "SKILL.md")
	want(t, runCLI("", "skill", "install"), exitOK, path)
	program, err := programPath()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if !bytes.HasPrefix(raw, []byte(skills.For(program))) || !bytes.Contains(raw, []byte(filepath.ToSlash(program))) || inspectSkill(path, program).state != skillCurrent {
		t.Fatalf("installed %s", raw)
	}
	if err := os.WriteFile(path, []byte(managedSkill("old version")), 0o600); err != nil {
		t.Fatal(err)
	}
	if inspectSkill(path, program).state != skillOutdated {
		t.Fatal("an older version is not recognized")
	}
	want(t, runCLI("", "skill", "install", "--for", "claude,codex"), exitOK, "Codex")
	if inspectSkill(path, program).state != skillCurrent {
		t.Fatal("not updated")
	}

	for _, own := range []string{"my own Skill", managedSkill("old version") + "my notes"} {
		if err := os.WriteFile(path, []byte(own), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, action := range []string{"install", "remove"} {
			want(t, runCLI("", "skill", action, "--for", "claude"), exitFailed, "已保留原样")
		}
		if raw, _ := os.ReadFile(path); string(raw) != own {
			t.Fatalf("changed to %s", raw)
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	want(t, runCLI("", "skill", "remove"), exitOK, "Codex")
	if _, err := os.Stat(filepath.Join(dir, ".agents", "skills", "next-search")); !os.IsNotExist(err) {
		t.Fatal("the folder is still there")
	}
	want(t, runCLI("", "skill", "install", "--for", "../x"), exitUsage)
}

func TestDoctor(t *testing.T) {
	newFake(t, nil)
	home(t)
	want(t, runCLI("", "doctor"), exitFailed, "me@example.com", "3/100", "PATH")
	t.Setenv(tokenEnv, "")
	want(t, runCLI("", "doctor"), exitSignIn, "没有登录")
	t.Setenv(tokenEnv, testToken)
	t.Setenv(urlEnv, "http://127.0.0.1:1")
	want(t, runCLI("", "doctor"), exitFailed, "连不上")
}

func TestEditPath(t *testing.T) {
	sep := string(os.PathListSeparator)
	root := t.TempDir()
	dir, other := filepath.Join(root, "next search", "bin"), filepath.Join(root, "other")
	for _, test := range []struct {
		path string
		add  bool
		want string
	}{
		{"", true, dir},
		{other, true, other + sep + dir},
		{other + sep, true, other + sep + dir},
		{other + sep + dir, true, other + sep + dir},
		{dir + sep + other + sep + dir + sep, false, other + sep},
		{other + sep, false, other + sep},
	} {
		if got, err := editPath(test.path, dir, test.add); err != nil || got != test.want {
			t.Errorf("editPath(%q, %v) = %q %v, want %q", test.path, test.add, got, err, test.want)
		}
	}
	for _, bad := range []string{"relative", dir + sep + "x", dir + `"`} {
		if _, err := editPath(other, bad, true); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// TestSkillCommands runs every command that SKILL.md and the examples show
// through the parser, and keeps the Skill short.
func TestSkillCommands(t *testing.T) {
	var list catalog
	if err := json.Unmarshal(builtin, &list); err != nil {
		t.Fatal(err)
	}
	if lines := strings.Count(skills.NextSearch, "\n"); lines > 60 {
		t.Errorf("SKILL.md has %d lines, more than 60", lines)
	}
	var commands []string
	for _, m := range regexp.MustCompile("`next-search ([^`]+)`").FindAllStringSubmatch(skills.NextSearch, -1) {
		commands = append(commands, m[1])
	}
	for _, tool := range list.Tools {
		for _, example := range tool.Examples {
			commands = append(commands, strings.TrimPrefix(example, "next-search "))
		}
	}
	if len(commands) < 15 {
		t.Fatalf("found only %d commands", len(commands))
	}
	for _, command := range commands {
		var args []string
		for _, m := range regexp.MustCompile(`"([^"]*)"|(\S+)`).FindAllStringSubmatch(command, -1) {
			args = append(args, m[1]+m[2])
		}
		if args[0] == "<命令>" || slices.ContainsFunc(localCommands, func(c localCommand) bool { return c.name == args[0] }) {
			continue
		}
		tool, ok := list.find(args[0])
		if !ok {
			t.Errorf("%s: no such command", command)
			continue
		}
		if _, err := parse(tool, args[1:], strings.NewReader("")); err != nil {
			t.Errorf("%s: %v", command, err)
		}
	}
}
