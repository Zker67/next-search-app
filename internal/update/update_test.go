package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestScheduleValid(t *testing.T) {
	for in, want := range map[Schedule]Schedule{Off: Off, Launch: Launch, Hourly: Hourly, "": Daily, "5m": Daily} {
		if got := in.Valid(); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestWatch(t *testing.T) {
	for _, c := range []struct {
		s    Schedule
		want int64 // checks in 25 hours
	}{{Off, 0}, {Launch, 1}, {Hourly, 25}, {SixHours, 5}, {Daily, 2}} {
		synctest.Test(t, func(t *testing.T) {
			var n atomic.Int64
			u := New(func(context.Context) (*Release, error) { n.Add(1); return nil, nil }, nil, func(State) {})
			u.SetSchedule(c.s)
			ctx, cancel := context.WithCancel(t.Context())
			go u.Watch(ctx)
			time.Sleep(time.Second)
			if n.Load() != 0 {
				t.Errorf("%s: checked before the app was up", c.s)
			}
			time.Sleep(25 * time.Hour)
			if n.Load() != c.want {
				t.Errorf("%s: %d checks, want %d", c.s, n.Load(), c.want)
			}
			cancel()
			synctest.Wait()
		})
	}
}

func TestScheduleChangesAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var n atomic.Int64
		u := New(func(context.Context) (*Release, error) { n.Add(1); return nil, errors.New("offline") }, nil, func(State) {})
		u.SetSchedule(Off)
		ctx, cancel := context.WithCancel(t.Context())
		go u.Watch(ctx)
		time.Sleep(time.Hour)
		u.SetSchedule(Hourly)
		synctest.Wait()
		if n.Load() != 1 {
			t.Errorf("%d checks after turning them on", n.Load())
		}
		u.SetSchedule(Off)
		time.Sleep(5 * time.Hour)
		if n.Load() != 1 {
			t.Errorf("%d checks after turning them off", n.Load())
		}
		cancel()
		synctest.Wait()
	})
}

func TestInstall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fail, restarts := true, 0
		r := &Release{Version: "2.0.0", Install: func(_ context.Context, p func(int64, int64)) error {
			p(5, 10)
			if fail {
				return errors.New("GET https://x/y: 503 Busy")
			}
			p(10, 10)
			return nil
		}}
		var seen []State
		u := New(func(context.Context) (*Release, error) { return r, nil }, func() { restarts++ }, func(s State) { seen = append(seen, s) })
		u.Install(t.Context()) // nothing found yet
		if len(seen) != 0 {
			t.Fatalf("installed nothing: %+v", seen)
		}
		if err := u.Check(t.Context()); err != nil {
			t.Fatal(err)
		}
		if s := u.State(); s != (State{Phase: Available, Version: "2.0.0"}) {
			t.Fatalf("found %+v", s)
		}
		u.Install(t.Context())
		if s := u.State(); s.Phase != Failed || !strings.Contains(s.Problem, "503") || restarts != 0 {
			t.Fatalf("failed as %+v, %d restarts", s, restarts)
		}
		fail = false
		u.Install(t.Context())
		if s := u.State(); s.Phase != Restarting || s.Problem != "" || restarts != 1 {
			t.Fatalf("installed as %+v, %d restarts", s, restarts)
		}
		if u.Check(t.Context()); u.State().Phase != Restarting {
			t.Fatal("a check undid the installation")
		}
	})
}

// A check that fails keeps the version found before.
func TestCheckFails(t *testing.T) {
	var err error
	u := New(func(context.Context) (*Release, error) {
		if err != nil {
			return nil, err
		}
		return &Release{Version: "2.0.0"}, nil
	}, nil, func(State) {})
	u.Check(t.Context())
	err = errors.New("offline")
	if got := u.Check(t.Context()); got != err {
		t.Fatalf("said %v", got)
	}
	if s := u.State(); s != (State{Phase: Available, Version: "2.0.0"}) {
		t.Fatalf("left %+v", s)
	}
}

func TestRepoIsMygoJSONs(t *testing.T) {
	b, err := os.ReadFile("../../mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Updates struct{ GitHub, PublicKey string }
	}
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	if c.Updates.GitHub != Repo || c.Updates.PublicKey == "" {
		t.Fatalf("mygo.json has %+v", c.Updates)
	}
}

func TestGithubFeed(t *testing.T) {
	saved := retryWaits
	retryWaits = []time.Duration{time.Millisecond, time.Millisecond}
	t.Cleanup(func() { retryWaits = saved })

	var siteDown atomic.Bool
	var outages, asked atomic.Int64
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		p := r.URL.Path
		switch {
		case outages.Load() > 0:
			outages.Add(-1)
			w.WriteHeader(http.StatusGatewayTimeout)
		case strings.HasPrefix(p, "/site/") && siteDown.Load():
			w.WriteHeader(http.StatusGatewayTimeout)
		case p == "/site/releases/latest/download/"+manifestName() && r.URL.Query().Get("t") != "":
			io.WriteString(w, "manifest")
		case p == "/site/releases/download/v2/a.tar.gz":
			io.WriteString(w, "archive")
		case p == "/api/releases/latest" || p == "/api/releases/tags/v2":
			fmt.Fprintf(w, `{"assets":[{"name":%q,"url":%q},{"name":"a.tar.gz","url":%q}]}`, manifestName(), srv.URL+"/api/1", srv.URL+"/api/2")
		case p == "/api/1":
			io.WriteString(w, "manifest")
		case p == "/api/2":
			io.WriteString(w, "archive")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	feed := githubFeed{site: srv.URL + "/site", api: srv.URL + "/api", transport: func() http.RoundTripper { return srv.Client().Transport }}
	read := func(what string, rc io.ReadCloser, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		if b, _ := io.ReadAll(rc); string(b) != what {
			t.Fatalf("read %q, want %q", b, what)
		}
	}
	for _, down := range []bool{false, true} { // then through the API
		siteDown.Store(down)
		rc, err := feed.Manifest(t.Context(), false)
		read("manifest", rc, err)
		rc, err = feed.Open(t.Context(), srv.URL+"/site/releases/download/v2/a.tar.gz")
		read("archive", rc, err)
	}
	siteDown.Store(false)
	outages.Store(3) // both, then the site once more
	rc, err := feed.Manifest(t.Context(), false)
	read("manifest", rc, err)

	asked.Store(0)
	if _, err := feed.Open(t.Context(), srv.URL+"/site/releases/download/v3/a.tar.gz"); err == nil || statusOf(err) != 404 || asked.Load() != 2 {
		t.Fatalf("a missing file: %v after %d requests", err, asked.Load())
	}
	if _, err := feed.Open(t.Context(), "http://example.com/a"); err == nil {
		t.Fatal("went without HTTPS")
	}
}

func TestDirSource(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(dirEnv, dir)
	if err := os.WriteFile(filepath.Join(dir, "a.tar.gz"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	rc, err := Source().Open(t.Context(), Releases+"/download/v2/a.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	rc.Close()
}

func TestProblem(t *testing.T) {
	for want, err := range map[string]error{
		"没有通过校验":  errors.New("mygo: installing the update: the update is not signed with the app's key as the archive"),
		"不能写入":    fmt.Errorf("mygo: %w", &os.PathError{Op: "open", Path: "x", Err: os.ErrPermission}),
		"找不到更新文件": errors.New("GET https://x/y: 404 Not Found"),
		"访问频率":    errors.New("GET https://x/y: 403 Forbidden"),
		"连不上":     fmt.Errorf("x: %w", context.DeadlineExceeded),
		"原来的版本":   errors.New("disk full"),
	} {
		if got := Problem(err); !strings.Contains(got, want) {
			t.Errorf("%v: %s, want %s", err, got, want)
		}
	}
}
