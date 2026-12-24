package cli

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	defaultURL  = "https://search.zker67.com"
	urlEnv      = "NEXT_SEARCH_URL"
	tokenEnv    = "NEXT_SEARCH_TOKEN"
	tokenPrefix = "nxs_"
	dirEnv      = "NEXT_SEARCH_CLI_DIR" // for tests: keeps everything in one folder
)

var (
	errSignIn = errors.New("还没有登录。运行 next-search login，在打开的网页里点「允许」")
	// errUnsure means the request may have reached the server.
	errUnsure = errors.New("和服务器的连接断了")
)

// apiError is what the server says went wrong.
type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *apiError) Error() string { return e.Message }

// output is the answer of a tool: Result for programs, Text to read.
type output struct {
	Result json.RawMessage `json:"result"`
	Text   string          `json:"text"`
}

type answerState struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func (o output) state() (s answerState) {
	_ = json.Unmarshal(o.Result, &s)
	return s
}

func serverURL() string {
	if u := strings.TrimRight(os.Getenv(urlEnv), "/"); u != "" {
		return u
	}
	return defaultURL
}

type client struct {
	base, token, agent string
	protocol           string // of MCP, once agreed on
	http               *http.Client
}

func (a *App) client() (*client, error) {
	base := serverURL()
	token := strings.TrimSpace(os.Getenv(tokenEnv))
	if token == "" {
		var err error
		if token, err = loadToken(base); err != nil {
			return nil, err
		}
	}
	return a.clientWith(base, token)
}

func (a *App) clientWith(base, token string) (*client, error) {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.Scheme != "https" && !(u.Scheme == "http" && isLoopback(u.Hostname())) {
		return nil, usagef("%s 要写完整的 https 网址", urlEnv)
	}
	return &client{base: base, token: token, agent: "next-search-cli/" + a.Version, http: &http.Client{
		// The interface never redirects; following one could take the
		// question somewhere else.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func isLoopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

func (c *client) get(ctx context.Context, path string) (json.RawMessage, error) {
	return c.do(ctx, http.MethodGet, path, nil)
}

const attempts = 3

var retryDelay = time.Second // shorter in tests

// use runs a tool. Requests that are safe to repeat are, when the network or
// a proxy on the way fails.
func (c *client) use(ctx context.Context, tool string, input map[string]any, repeatable bool) (output, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return output{}, err
	}
	for attempt := 1; ; attempt++ {
		raw, err := c.do(ctx, http.MethodPost, "/api/agent/tools/"+url.PathEscape(tool), body)
		if err == nil {
			var out output
			if err := json.Unmarshal(raw, &out); err != nil {
				return output{}, errors.New("服务器返回了看不懂的内容")
			}
			return out, nil
		}
		if !repeatable || !errors.Is(err, errUnsure) || attempt == attempts || ctx.Err() != nil {
			return output{}, err
		}
		select {
		case <-ctx.Done():
			return output{}, ctx.Err()
		case <-time.After(retryDelay * time.Duration(attempt)):
		}
	}
}

func (c *client) do(ctx context.Context, method, path string, body []byte) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, maxRequestWait+30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.agent)
	req.Header.Set("Accept", "application/json, text/event-stream") // MCP wants both
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if c.protocol != "" {
		req.Header.Set("MCP-Protocol-Version", c.protocol)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil, errors.New("已取消")
		}
		var wrapped *url.Error
		if errors.As(err, &wrapped) {
			err = wrapped.Err // without the address, which is always the same
		}
		return nil, fmt.Errorf("%w（%v）", errUnsure, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("%w（%v）", errUnsure, err)
	}
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusAccepted {
		return raw, nil
	}
	var failed struct {
		Error *apiError `json:"error"`
	}
	if json.Unmarshal(raw, &failed) == nil && failed.Error != nil && failed.Error.Message != "" {
		return nil, failed.Error
	}
	// Not the server itself but a proxy before it, or another website.
	switch resp.StatusCode {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout, 520, 521, 522, 523, 524:
		return nil, fmt.Errorf("%w（HTTP %d，可能正在更新）", errUnsure, resp.StatusCode)
	}
	return nil, fmt.Errorf("服务器返回了 HTTP %d", resp.StatusCode)
}

// newRequestID is a random UUID (version 4).
func newRequestID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
