package update

// The updates come from the releases of Repo, read as MyGo reads them, made
// to hold up on the way there: a proxy that times out on github.com's
// downloads (504), caches that keep the redirect of the latest release, and
// the network now and then. Taken from AppShelf (Zker67/appshelf
// selfupdate.go).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"
)

const (
	// Repo is the repository whose releases hold the updates, which
	// updates.github in mygo.json names too.
	Repo = "Zker67/next-search-app"
	// Releases is its page, to download the installer by hand.
	Releases = "https://github.com/" + Repo + "/releases"
	// dirEnv names a folder to read the updates from instead, for testing
	// builds: what `mygo build` wrote, signed as any other.
	dirEnv = "NEXT_SEARCH_UPDATE_DIR"

	// siteWait is how long github.com may take to start answering before
	// the API is asked instead.
	siteWait = 6 * time.Second
)

// retryWaits are the waits between the times a file is asked for.
var retryWaits = []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second}

// Source is where the updater reads the updates.
func Source() mygo.UpdateSource {
	if dir := os.Getenv(dirEnv); dir != "" {
		return dirSource(dir)
	}
	return githubFeed{
		site:      "https://github.com/" + Repo,
		api:       "https://api.github.com/repos/" + Repo,
		transport: func() http.RoundTripper { return netproxy.Transport() },
	}
}

func manifestName() string { return "update-" + runtime.GOOS + "-" + runtime.GOARCH + ".json" }

// dirSource serves the files of a folder by the last part of their URL.
type dirSource string

func (d dirSource) Manifest(context.Context, bool) (io.ReadCloser, error) {
	return os.Open(filepath.Join(string(d), manifestName()))
}

func (d dirSource) Open(_ context.Context, url string) (io.ReadCloser, error) {
	return os.Open(filepath.Join(string(d), filepath.Base(path.Base(url))))
}

// githubFeed asks for the latest manifest with a query no cache has seen,
// for a file that github.com does not give through GitHub's API, and again a
// few times when neither gives it for a reason that may pass.
type githubFeed struct {
	site, api string
	transport func() http.RoundTripper
}

func (f githubFeed) Manifest(ctx context.Context, _ bool) (io.ReadCloser, error) {
	return retry(ctx, func() (io.ReadCloser, error) {
		name := manifestName()
		return f.either(ctx, f.site+"/releases/latest/download/"+name+"?t="+fresh(), "latest", name)
	})
}

func (f githubFeed) Open(ctx context.Context, url string) (io.ReadCloser, error) {
	return retry(ctx, func() (io.ReadCloser, error) {
		// https://github.com/<repo>/releases/download/<tag>/<name>
		rest, ours := strings.CutPrefix(url, f.site+"/releases/download/")
		tag, name, ok := strings.Cut(rest, "/")
		if !ours || !ok || strings.Contains(name, "/") {
			return get(ctx, f.connections(siteWait), url, "")
		}
		return f.either(ctx, url, "tags/"+tag, name)
	})
}

// either downloads url, or the file name of the release through the API.
func (f githubFeed) either(ctx context.Context, url, release, name string) (io.ReadCloser, error) {
	rc, err := get(ctx, f.connections(siteWait), url, "")
	if err == nil {
		return rc, nil
	}
	rc, apiErr := f.fromAPI(ctx, release, name)
	if apiErr != nil {
		return nil, errors.Join(err, apiErr)
	}
	log.Println("update: came through GitHub's API:", err)
	return rc, nil
}

func (f githubFeed) fromAPI(ctx context.Context, release, name string) (io.ReadCloser, error) {
	rt := f.connections(0)
	rc, err := get(ctx, rt, f.api+"/releases/"+release+"?t="+fresh(), "application/vnd.github+json")
	if err != nil {
		return nil, err
	}
	var r struct {
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"url"`
		} `json:"assets"`
	}
	err = json.NewDecoder(io.LimitReader(rc, 4<<20)).Decode(&r)
	rc.Close()
	if err != nil {
		return nil, fmt.Errorf("the release %s: %w", release, err)
	}
	for _, a := range r.Assets {
		if a.Name == name {
			return get(ctx, rt, a.URL, "application/octet-stream")
		}
	}
	return nil, fmt.Errorf("the release %s has no %s", release, name)
}

// connections returns a transport with connections of its own, as a proxy may
// send each out through another address, which gives up when an answer does
// not start within wait, if not 0.
func (f githubFeed) connections(wait time.Duration) http.RoundTripper {
	rt := f.transport()
	if t, ok := rt.(*http.Transport); ok {
		t = t.Clone()
		t.ResponseHeaderTimeout = wait
		return t
	}
	return rt
}

func retry(ctx context.Context, try func() (io.ReadCloser, error)) (io.ReadCloser, error) {
	rc, err := try()
	for _, wait := range retryWaits {
		if err == nil || !transient(err) || ctx.Err() != nil {
			break
		}
		log.Println("update: trying again:", err)
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(wait):
		}
		rc, err = try()
	}
	return rc, err
}

// fresh returns a query value no cache has seen.
func fresh() string { return strconv.FormatInt(time.Now().UnixNano(), 36) }

// get fetches a file. Its errors read as MyGo's, which statusOf reads.
func get(ctx context.Context, rt http.RoundTripper, url, accept string) (io.ReadCloser, error) {
	if !strings.HasPrefix(url, "https://") {
		return nil, fmt.Errorf("refusing to download %s: updates need HTTPS", url)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	// GitHub's store of release files refuses other user agents.
	req.Header.Set("User-Agent", "mygo-updater")
	req.Header.Set("Cache-Control", "no-cache")
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := (&http.Client{Transport: rt}).Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return resp.Body, nil
}

// httpStatus finds the status of a failed request, "GET <url>: 504 Gateway
// Time-out".
var httpStatus = regexp.MustCompile(`GET \S+: (\d{3}) `)

func statusOf(err error) int {
	if m := httpStatus.FindStringSubmatch(err.Error()); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 0
}

// transient reports whether err may go away when tried again.
func transient(err error) bool {
	var ne net.Error
	if errors.As(err, &ne) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	n := statusOf(err)
	return n == 429 || n >= 500
}

// Problem says in words why an update could not be had.
func Problem(err error) string {
	n := statusOf(err)
	var ne net.Error
	switch {
	case errors.Is(err, mygo.ErrUpdatesDisabled):
		return "这个版本不能自动更新"
	case n == 404:
		return "GitHub 上找不到更新文件"
	case n == 403 || n == 429:
		return "GitHub 限制了访问频率，过一会儿再试"
	case n != 0:
		return fmt.Sprintf("GitHub 没有响应（%d）", n)
	case errors.As(err, &ne) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, context.DeadlineExceeded):
		return "连不上 GitHub，检查网络或代理"
	case errors.Is(err, fs.ErrPermission):
		return "程序所在的文件夹不能写入"
	case strings.Contains(err.Error(), "not signed"):
		return "更新文件没有通过校验"
	}
	return "安装时出错，仍在使用原来的版本"
}
