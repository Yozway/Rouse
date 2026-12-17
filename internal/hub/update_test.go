package hub

import (
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yozway/rouse/internal/agent"
)

func TestUpdateCheckRetriesFailuresSoon(t *testing.T) {
	calls := 0
	var next func() (*agent.Release, error)
	oldFn := latestRelease
	latestRelease = func() (*agent.Release, error) { calls++; return next() }
	defer func() { latestRelease = oldFn }()
	reset := func() {
		latestCache.Lock()
		latestCache.at, latestCache.tag, latestCache.err = time.Time{}, "", ""
		latestCache.Unlock()
	}
	ago := func(d time.Duration) { latestCache.Lock(); latestCache.at = time.Now().Add(-d); latestCache.Unlock() }
	reset()
	defer reset()

	dir := t.TempDir()
	h, err := New(Options{DataDir: dir, Version: "v0.10.1", Port: 8765})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	h.Start()
	srv := httptest.NewServer(h.Handler(nil))
	defer srv.Close()
	c := &client{t: t, base: srv.URL}
	setup, _ := os.ReadFile(filepath.Join(dir, "setup-code"))
	var auth authResp
	if code := c.do("POST", "/api/setup", map[string]string{"code": strings.TrimSpace(string(setup)), "username": "owner", "password": "correct horse"}, &auth); code != 200 {
		t.Fatal("setup failed:", code)
	}
	c.token = auth.Token

	type info struct {
		Latest, Current, Error string
		Enabled                bool
	}
	get := func(path string) info {
		var u info
		if code := c.do("GET", path, nil, &u); code != 200 {
			t.Fatal(path, code)
		}
		return u
	}

	// A failed check is reported, not hidden as "up to date".
	next = func() (*agent.Release, error) {
		return nil, errors.New("GitHub is limiting update checks from this network; try again later")
	}
	if u := get("/api/update"); u.Latest != "" || u.Error == "" || !u.Enabled || u.Current != "0.10.1" || calls != 1 {
		t.Fatalf("first failed check: %+v calls=%d", u, calls)
	}
	// It is not retried straight away…
	get("/api/update")
	if calls != 1 {
		t.Fatal("retried immediately")
	}
	// …but after 5 minutes, not 6 hours.
	ago(6 * time.Minute)
	next = func() (*agent.Release, error) { return &agent.Release{Tag: "v0.10.4"}, nil }
	if u := get("/api/update"); u.Latest != "0.10.4" || u.Error != "" || calls != 2 {
		t.Fatalf("retry: %+v calls=%d", u, calls)
	}
	// A good answer is kept for hours.
	ago(time.Hour)
	get("/api/update")
	if calls != 2 {
		t.Fatal("good answer not cached")
	}
	// "Check now" forces a check, but not more than every 30 s.
	ago(10 * time.Second)
	get("/api/update?refresh=1")
	if calls != 2 {
		t.Fatal("refresh not throttled")
	}
	ago(time.Minute)
	next = func() (*agent.Release, error) { return nil, errors.New("offline") }
	if u := get("/api/update?refresh=1"); calls != 3 || u.Latest != "0.10.4" || u.Error != "offline" {
		t.Fatalf("refresh: %+v calls=%d (a failed check must keep the last good version)", u, calls)
	}
}
