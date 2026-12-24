package cli

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zker67/next-search-app/skills"
)

// browser opens the page as a user would and answers it.
func browser(t *testing.T, f *fakeServer, answer func(page url.Values, callback string)) {
	t.Helper()
	before := openPage
	t.Cleanup(func() { openPage = before })
	openPage = func(page string) {
		u, err := url.Parse(page)
		if err != nil || !strings.HasPrefix(page, f.URL+"/connect?") {
			t.Errorf("opened %s", page)
			return
		}
		q := u.Query()
		f.mu.Lock()
		f.challenge = q.Get("challenge")
		f.mu.Unlock()
		go answer(q, "http://127.0.0.1:"+q.Get("port")+"/?")
	}
}

func get(t *testing.T, address string) *http.Response {
	t.Helper()
	resp, err := http.Get(address)
	if err != nil {
		t.Error(err)
		return &http.Response{Request: &http.Request{URL: &url.URL{}}}
	}
	resp.Body.Close()
	return resp
}

func TestSignInWithTheBrowser(t *testing.T) {
	f := newFake(t, func(int, request) (int, string) { return 200, toolOutput(`{}`, "好") })
	t.Setenv(tokenEnv, "")
	browser(t, f, func(page url.Values, callback string) {
		if page.Get("name") == "" || page.Get("verifier") != "" {
			t.Errorf("page %v", page)
		}
		// Another website that guesses the port gets nowhere.
		if resp := get(t, callback+"code=good&state=guess"); resp.StatusCode != http.StatusNotFound {
			t.Errorf("a wrong state got %d", resp.StatusCode)
		}
		resp := get(t, callback+url.Values{"code": {"good"}, "state": {page.Get("state")}}.Encode())
		if end := resp.Request.URL; end.Path != "/connect" || end.Query().Get("result") != "done" {
			t.Errorf("the browser ends at %s", end)
		}
	})
	want(t, runCLI("", "login"), exitOK, "me@example.com")
	want(t, runCLI("", "guide"), exitOK, "好")

	want(t, runCLI("", "logout"), exitOK)
	browser(t, f, func(page url.Values, callback string) {
		resp := get(t, callback+url.Values{"code": {"forged"}, "state": {page.Get("state")}}.Encode())
		if got := resp.Request.URL.Query().Get("result"); got != "failed" {
			t.Errorf("result %q", got)
		}
	})
	want(t, runCLI("", "login"), exitSignIn, "授权无效")
	want(t, runCLI("", "guide"), exitSignIn)
}

// TestMCP checks the relay: answers keep their IDs, notifications get none,
// and a missing sign-in is an answer instead of the end.
func TestMCP(t *testing.T) {
	f := newFake(t, func(_ int, r request) (int, string) {
		if r.path != "/api/mcp" {
			t.Errorf("asked %s", r.path)
		}
		if r.input["id"] == nil {
			return http.StatusAccepted, ""
		}
		id, _ := json.Marshal(r.input["id"])
		return 200, `{"jsonrpc":"2.0","id":` + string(id) + `,"result":{"protocolVersion":"2025-06-18"}}`
	})
	in := `{"jsonrpc":"2.0","id":0,"method":"initialize","params":{}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":"a","method":"tools/list"}
nonsense
`
	r := runCLI(in, "mcp")
	want(t, r, exitOK, `"id":0`, `"id":"a"`, "-32700")
	lines := strings.Split(strings.TrimSpace(r.out), "\n")
	if len(lines) != 3 {
		t.Fatalf("%d answers:\n%s", len(lines), r.out)
	}
	for _, line := range lines {
		if !json.Valid([]byte(line)) {
			t.Fatalf("not JSON: %s", line)
		}
	}
	t.Setenv(tokenEnv, "")
	want(t, runCLI(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`, "mcp"), exitOK, `"id":1`, "next-search login")
	_ = f
}

// TestAssistantsInTheClient does what the buttons of the settings do. It
// stays away from PATH: the program is at a place that PATH cannot hold.
func TestAssistantsInTheClient(t *testing.T) {
	f := newFake(t, nil)
	dir := home(t)
	program := "relative/bin/next-search.exe"
	states := func() string {
		t.Helper()
		found, err := inspectAssistants(t.Context(), f.URL, program)
		if err != nil {
			t.Fatal(err)
		}
		out := found.TokenID
		for _, a := range found.Assistants {
			out += " " + a.Target + "=" + a.State
		}
		return out
	}
	expect := func(want string) {
		t.Helper()
		if got := states(); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	connect := func(target, token string) error { return connectAssistant(f.URL, target, token, program) }

	expect(" claude=missing codex=missing")
	if err := connect("claude", testToken); err != nil {
		t.Fatal(err)
	}
	expect("t1 claude=current codex=missing")
	if err := connect("codex", ""); err != nil { // keeps the sign-in
		t.Fatal(err)
	}
	expect("t1 claude=current codex=current")
	raw, _ := os.ReadFile(filepath.Join(dir, ".claude", "skills", "next-search", "SKILL.md"))
	if !strings.Contains(string(raw), "`"+program+"`") {
		t.Fatal("the Skill does not say where the program is")
	}

	for _, bad := range [][2]string{{"../x", ""}, {"claude", "sk-other"}, {"claude", "nxs_a b"}} {
		if connect(bad[0], bad[1]) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if connectAssistant(f.URL, "claude", testToken, "") == nil {
		t.Error("connected without a program")
	}

	// A new version of the client brings a new Skill, but leaves edits alone.
	claude, codex := filepath.Join(dir, ".claude", "skills", "next-search", "SKILL.md"), filepath.Join(dir, ".agents", "skills", "next-search", "SKILL.md")
	_ = os.WriteFile(claude, []byte(managedSkill("old version")), 0o600)
	_ = os.WriteFile(codex, []byte("my own"), 0o600)
	expect("t1 claude=outdated codex=protected")
	updateAssistants(program)
	expect("t1 claude=current codex=protected")

	if err := RemoveAssistant("claude"); err != nil {
		t.Fatal(err)
	}
	if err := saveToken(f.URL, "nxs_revoked"); err != nil {
		t.Fatal(err)
	}
	expect(" claude=missing codex=protected")
}

func TestSkillHasThePlaceOfTheProgram(t *testing.T) {
	if skills.For("") != skills.NextSearch {
		t.Error("changed without a program")
	}
	text := skills.For("C:/Users/some one/bin/next-search.exe")
	if !strings.Contains(text, "`\"C:/Users/some one/bin/next-search.exe\"`") {
		t.Error("a path with spaces needs quotes")
	}
}
