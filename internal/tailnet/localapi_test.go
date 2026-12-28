//go:build !windows

package tailnet

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalAPI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pw, _ := r.BasicAuth(); pw != "secret" {
			http.Error(w, "bad password", 403)
			return
		}
		switch {
		case r.URL.Path == "/localapi/v0/status":
			io.WriteString(w, statusJSON)
		case r.URL.Path == "/localapi/v0/whois" && r.FormValue("addr") == "100.1.1.2":
			io.WriteString(w, `{"Node":{"StableID":"n2","Name":"iphone.tail1.ts.net."},"UserProfile":{"ID":7,"LoginName":"octocat@github"}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	dir := t.TempDir()
	proof := filepath.Join(dir, "sameuserproof-"+port)
	if err := os.Symlink(port, filepath.Join(dir, "ipnport")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(proof, []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := client(command{api: dir})
	if id, err := c.WhoIs(context.Background(), "100.1.1.2"); err != nil || id.Login != "octocat@github" {
		t.Fatal(id, err)
	}
	if _, err := c.WhoIs(context.Background(), "100.1.1.9"); err == nil || err == ErrUnavailable {
		t.Fatal("unknown address:", err)
	}
	// A password we don't have means "can't ask", so the next way is tried.
	os.WriteFile(proof, []byte("old\n"), 0o600)
	if _, err := client(command{api: dir}).Status(context.Background()); err != ErrUnavailable {
		t.Fatal(err)
	}
}
