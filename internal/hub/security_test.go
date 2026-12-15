package hub

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRelayHeadersDropHubToken(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/tunnel/x/files/list", nil)
	r.Header.Set("Authorization", "Bearer hub-login-token")
	r.Header.Set("Range", "bytes=0-1")
	h := relayHeaders(r)
	if _, ok := h["Authorization"]; ok {
		t.Fatal("hub bearer token was forwarded to the device")
	}
	if h["Range"] != "bytes=0-1" {
		t.Fatal("other headers should pass")
	}
	r.Header.Set("Authorization", "Session files-token")
	if relayHeaders(r)["Authorization"] != "Session files-token" {
		t.Fatal("files session token should pass")
	}
}

func TestQueryTokenAllowed(t *testing.T) {
	cases := []struct {
		method, path string
		want         bool
	}{
		{"GET", "/api/qr", true},
		{"POST", "/api/qr", false},
		{"GET", "/api/tunnel/abc/files/download", true},
		{"POST", "/api/tunnel/abc/files/upload", true},
		{"GET", "/api/devices", false},
		{"DELETE", "/api/users/1", false},
	}
	for _, c := range cases {
		r := httptest.NewRequest(c.method, c.path, nil)
		if got := queryTokenAllowed(r); got != c.want {
			t.Errorf("%s %s: got %v want %v", c.method, c.path, got, c.want)
		}
	}
}

func setupOwner(t *testing.T) (*Hub, *client, func()) {
	dir := t.TempDir()
	h, err := New(Options{DataDir: dir, Version: "test", Port: 8765})
	if err != nil {
		t.Fatal(err)
	}
	h.Start()
	srv := httptest.NewServer(h.Handler(nil))
	c := &client{t: t, base: srv.URL}
	setup, _ := os.ReadFile(filepath.Join(dir, "setup-code"))
	var auth authResp
	if code := c.do("POST", "/api/setup", map[string]string{"code": strings.TrimSpace(string(setup)), "username": "owner", "password": "correct horse"}, &auth); code != 200 {
		t.Fatal("setup failed:", code)
	}
	c.token = auth.Token
	return h, c, func() { srv.Close(); h.Close() }
}

func TestTokenInQueryOnlyWhereNeeded(t *testing.T) {
	_, c, done := setupOwner(t)
	defer done()
	tok := c.token
	anon := &client{t: t, base: c.base}
	if code := anon.do("GET", "/api/devices?access_token="+tok, nil, nil); code != 401 {
		t.Fatal("access_token in query accepted on a normal API:", code)
	}
	resp, err := http.Get(c.base + "/api/qr?data=hi&access_token=" + tok)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatal("QR image with access_token should work:", resp.StatusCode)
	}
}

func TestSessionHardCap(t *testing.T) {
	h, c, done := setupOwner(t)
	defer done()
	if code := c.do("GET", "/api/devices", nil, nil); code != 200 {
		t.Fatal("fresh session:", code)
	}
	old := time.Now().Add(-400 * 24 * time.Hour).UnixMilli()
	if _, err := h.st.DB.Exec(`UPDATE sessions SET created_at=?`, old); err != nil {
		t.Fatal(err)
	}
	if code := c.do("GET", "/api/devices", nil, nil); code != 401 {
		t.Fatal("session older than the cap still works:", code)
	}
}

func TestInviteAcceptSignsOutOldSessions(t *testing.T) {
	_, c, done := setupOwner(t)
	defer done()
	var gs []map[string]any
	c.do("GET", "/api/groups", nil, &gs)
	var nu struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
		Invite string `json:"invite"`
	}
	c.do("POST", "/api/users", map[string]any{"username": "bob", "role": "viewer", "groups": map[string]int{gs[0]["id"].(string): 1}}, &nu)
	bob := &client{t: t, base: c.base}
	var a authResp
	if code := bob.do("POST", "/api/invite/accept", map[string]string{"code": nu.Invite, "password": "bob password 1"}, &a); code != 200 {
		t.Fatal("accept:", code)
	}
	bob.token = a.Token
	// Password reset via a new invite.
	var re struct {
		Invite string `json:"invite"`
	}
	c.do("POST", "/api/users/"+nu.User.ID+"/invite", nil, &re)
	bob2 := &client{t: t, base: c.base}
	if code := bob2.do("POST", "/api/invite/accept", map[string]string{"code": re.Invite, "password": "bob password 2"}, &a); code != 200 {
		t.Fatal("re-accept:", code)
	}
	if code := bob.do("GET", "/api/devices", nil, nil); code != 401 {
		t.Fatal("old sign-in survived a password reset:", code)
	}
}
