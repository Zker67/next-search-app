package cli

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
	"unicode"
)

// Signing in happens in the browser, where the user is signed in already: the
// page asks once, then comes back here with a code. Only this run can trade
// the code for a token, since it alone knows the verifier; the token itself
// never passes through the browser.

// approvalLimit is how long the page may wait for the user, who might have to
// sign in to the site first.
const approvalLimit = 3 * time.Minute

// openPage shows the page; tests put a user in its place.
var openPage = openBrowser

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

func randomText() string {
	var b [32]byte
	_, _ = rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

// deviceName is how the settings page lists this computer.
func deviceName() string {
	name, _ := os.Hostname()
	name = strings.TrimSuffix(name, ".local")
	name = strings.Join(strings.FieldsFunc(name, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	if runes := []rune(name); len(runes) > 30 {
		name = strings.TrimSpace(string(runes[:30]))
	}
	if name == "" {
		return "我的电脑"
	}
	return name
}

// approve has the user allow this computer in the browser and returns a new
// token.
func (a *App) approve(ctx context.Context, base string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, approvalLimit)
	defer cancel()
	client, err := a.clientWith(base, "")
	if err != nil {
		return "", err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	host := listener.Addr().String()
	_, port, _ := net.SplitHostPort(host)
	verifier, state := randomText(), randomText()
	challenge := sha256.Sum256([]byte(verifier))

	type outcome struct {
		token string
		err   error
	}
	done := make(chan outcome, 1)
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Any website can send a request here: only the page that got the
		// state may answer.
		if r.Host != host || r.Method != http.MethodGet || r.URL.Path != "/" || r.URL.Query().Get("state") != state {
			http.NotFound(w, r)
			return
		}
		token, err := client.redeem(ctx, r.URL.Query().Get("code"), verifier)
		result := "done"
		if err != nil {
			result = "failed"
		}
		w.Header().Set("Referrer-Policy", "no-referrer")
		http.Redirect(w, r, base+"/connect?result="+result, http.StatusSeeOther)
		select {
		case done <- outcome{token, err}:
		default: // the page was loaded again
		}
	})}
	go func() { _ = server.Serve(listener) }()
	defer func() { // lets the redirect go out first
		stop, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = server.Shutdown(stop)
	}()

	page := base + "/connect?" + url.Values{
		"name": {deviceName()}, "port": {port}, "state": {state},
		"challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])},
	}.Encode()
	fmt.Fprintf(a.Stderr, "请在打开的网页里点「允许」。网页没有打开时，复制这个网址：\n%s\n", page)
	openPage(page)
	select {
	case r := <-done:
		return r.token, r.err
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", errors.New("没有等到「允许」，请重新运行")
		}
		return "", errors.New("已取消")
	}
}

// redeem trades the code from the page for a token.
func (c *client) redeem(ctx context.Context, code, verifier string) (string, error) {
	body, err := json.Marshal(map[string]string{"code": code, "verifier": verifier})
	if err != nil {
		return "", err
	}
	raw, err := c.do(ctx, http.MethodPost, "/api/agent/connect", body)
	if err != nil {
		return "", err
	}
	var reply struct {
		Token string `json:"token"`
	}
	if json.Unmarshal(raw, &reply) != nil || !strings.HasPrefix(reply.Token, tokenPrefix) {
		return "", errors.New("服务器返回了看不懂的内容")
	}
	return reply.Token, nil
}
