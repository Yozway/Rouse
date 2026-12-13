package hub

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yozway/rouse/internal/agent"
)

type client struct {
	t     *testing.T
	base  string
	token string
}

func (c *client) do(method, path string, body any, out any) int {
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, c.base+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode
}

func waitFor(t *testing.T, what string, f func() bool) {
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if f() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("timed out waiting for " + what)
}

func TestEndToEnd(t *testing.T) {
	dir := t.TempDir()
	h, err := New(Options{DataDir: dir, Version: "test", Port: 8765})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	h.Start()
	srv := httptest.NewServer(h.Handler(nil))
	defer srv.Close()
	c := &client{t: t, base: srv.URL}

	// Setup requires the code.
	var info map[string]any
	c.do("GET", "/api/info", nil, &info)
	if info["needsSetup"] != true {
		t.Fatal("expected needsSetup")
	}
	if code := c.do("POST", "/api/setup", map[string]string{"code": "WRONG-CODE-00", "username": "owner", "password": "correct horse"}, nil); code != 403 {
		t.Fatal("setup with wrong code:", code)
	}
	setup, _ := os.ReadFile(filepath.Join(dir, "setup-code"))
	var auth authResp
	if code := c.do("POST", "/api/setup", map[string]string{"code": strings.TrimSpace(string(setup)), "username": "owner", "password": "correct horse"}, &auth); code != 200 {
		t.Fatal("setup failed:", code)
	}
	c.token = auth.Token
	if code := c.do("GET", "/api/devices", nil, nil); code != 200 {
		t.Fatal("devices:", code)
	}

	// Enroll a real agent.
	var en struct {
		Code string `json:"code"`
	}
	c.do("POST", "/api/enroll/new", map[string]string{"platform": "linux"}, &en)
	adir := t.TempDir()
	cfg, err := agent.Enroll(adir, srv.URL, en.Code, "test")
	if err != nil {
		t.Fatal("enroll:", err)
	}
	// macOS and Android default to "ask before remote control"; nobody is at
	// this test device to click Allow, so turn it off explicitly.
	cfg.Privacy.AskConsent = false
	if _, err := agent.Enroll(t.TempDir(), srv.URL, en.Code, "test"); err == nil {
		t.Fatal("code reused")
	}
	a, err := agent.New(cfg, adir, "test")
	if err != nil {
		t.Fatal(err)
	}
	go a.Run()
	defer a.Stop()
	waitFor(t, "agent online", func() bool {
		h.mu.RLock()
		defer h.mu.RUnlock()
		d := h.devices[cfg.DeviceID]
		return d != nil && d.Status == "online" && d.LastMetrics != nil
	})

	// Terminal over the relay.
	var sess struct {
		Ticket string `json:"ticket"`
	}
	if code := c.do("POST", "/api/devices/"+cfg.DeviceID+"/sessions", map[string]string{"kind": "terminal"}, &sess); code != 200 {
		t.Fatal("session:", code)
	}
	// Serve agent endpoints for the dial-back: the agent dials the hub's
	// /api/agent/tunnel, which is on the same server.
	ws := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/tunnel/" + cfg.DeviceID + "/term?ticket=" + sess.Ticket + "&shell=sh"
	conn, _, err := websocket.DefaultDialer.Dial(ws, nil)
	if err != nil {
		t.Fatal(err)
	}
	conn.WriteJSON(map[string]any{"t": "resize", "cols": 80, "rows": 24})
	// The typed line must not itself contain "rouse-42", so the shell has to
	// compute it. Windows ignores shell=sh and opens PowerShell.
	cmd := "echo rouse-$((6*7))\n"
	if runtime.GOOS == "windows" {
		cmd = "Write-Output (\"rouse-\" + 6*7)\r"
	}
	conn.WriteMessage(websocket.BinaryMessage, []byte(cmd))
	var got strings.Builder
	conn.SetReadDeadline(time.Now().Add(30 * time.Second)) // PowerShell can take a while to start on CI
	for !strings.Contains(got.String(), "rouse-42") {
		typ, data, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("terminal read: %v (got %q)", err, got.String())
		}
		if typ == websocket.TextMessage && strings.Contains(string(data), "error") {
			t.Fatal(string(data))
		}
		got.Write(data)
	}
	waitFor(t, "session indicator", func() bool { return len(a.Sessions()) == 1 })

	// Revoking the browser drops the terminal.
	c.do("POST", "/api/logout", nil, nil)
	waitFor(t, "session dropped", func() bool { return len(a.Sessions()) == 0 })
	if code := c.do("GET", "/api/devices", nil, nil); code != 401 {
		t.Fatal("token still valid after logout:", code)
	}
	conn.Close()

	// Viewer can't open a terminal.
	c.do("POST", "/api/login", map[string]string{"username": "owner", "password": "correct horse"}, &auth)
	c.token = auth.Token
	var nu struct {
		Invite string `json:"invite"`
	}
	gs := []map[string]any{}
	c.do("GET", "/api/groups", nil, &gs)
	c.do("POST", "/api/users", map[string]any{"username": "viewer", "role": "viewer", "groups": map[string]int{gs[0]["id"].(string): 511}}, &nu)
	v := &client{t: t, base: srv.URL}
	var vauth authResp
	if code := v.do("POST", "/api/invite/accept", map[string]string{"code": nu.Invite, "password": "viewer password"}, &vauth); code != 200 {
		t.Fatal("invite accept:", code)
	}
	v.token = vauth.Token
	if code := v.do("POST", "/api/devices/"+cfg.DeviceID+"/sessions", map[string]string{"kind": "terminal"}, nil); code != 403 {
		t.Fatal("viewer got a terminal:", code)
	}
	var devs []map[string]any
	v.do("GET", "/api/devices", nil, &devs)
	if len(devs) != 1 {
		t.Fatal("viewer should see the device")
	}

	// Disconnect (block) kicks the agent.
	c.do("POST", "/api/devices/"+cfg.DeviceID+"/block", map[string]bool{"blocked": true}, nil)
	waitFor(t, "agent kicked", func() bool { return h.agent(cfg.DeviceID) == nil })
	if st, _ := a.State(); st == "online" {
		time.Sleep(500 * time.Millisecond)
	}

	// Activity was recorded.
	var acts []map[string]any
	c.do("GET", "/api/activity", nil, &acts)
	found := false
	for _, x := range acts {
		if x["action"] == "session.terminal" {
			found = true
		}
	}
	if !found {
		t.Fatal("terminal session not in activity log")
	}
}
