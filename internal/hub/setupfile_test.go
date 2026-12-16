package hub

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/yozway/rouse/internal/agent"
	"github.com/yozway/rouse/internal/setupfile"
)

// A setup file downloaded from the dashboard carries a working one-time code,
// and only signed-in managers can get one.
func TestSetupFile(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("setup files are made by Windows x64 Hubs only")
	}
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

	if code := c.do("POST", "/api/enroll/setup-file", nil, nil); code != 401 {
		t.Fatal("setup file without sign-in:", code)
	}
	setup, _ := os.ReadFile(filepath.Join(dir, "setup-code"))
	var auth authResp
	c.do("POST", "/api/setup", map[string]string{"code": strings.TrimSpace(string(setup)), "username": "owner", "password": "correct horse"}, &auth)
	c.token = auth.Token

	req, _ := http.NewRequest("POST", srv.URL+"/api/enroll/setup-file", nil)
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatal("setup file:", resp.StatusCode)
	}
	if !strings.Contains(resp.Header.Get("Content-Disposition"), "Rouse-Setup.exe") {
		t.Fatal("no file name:", resp.Header.Get("Content-Disposition"))
	}
	p := filepath.Join(t.TempDir(), "Rouse-Setup.exe")
	f, _ := os.Create(p)
	_, _ = io.Copy(f, resp.Body)
	f.Close()

	d, prog, err := setupfile.Read(p)
	if err != nil {
		t.Fatal("read details:", err)
	}
	self, _ := os.Executable()
	st, _ := os.Stat(self)
	if prog != st.Size() {
		t.Fatalf("program part %d bytes, want this program's %d", prog, st.Size())
	}
	// The built-in code joins the Hub, once.
	if _, err := agent.Enroll(t.TempDir(), srv.URL, d.Code, "test"); err != nil {
		t.Fatal("enroll with setup-file code:", err)
	}
	if _, err := agent.Enroll(t.TempDir(), srv.URL, d.Code, "test"); err == nil {
		t.Fatal("setup-file code reused")
	}
}
