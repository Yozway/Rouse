package hub

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yozway/rouse/internal/secure"
	"github.com/yozway/rouse/internal/store"
	"github.com/yozway/rouse/internal/tailnet"
)

// peerHub starts a no-Hub Rouse with its own device, signed in to the given tailnet.
func peerHub(t *testing.T, name string, tn tailnet.Client) (*Hub, *httptest.Server) {
	t.Helper()
	h, err := New(Options{DataDir: t.TempDir(), Version: "test", Port: 8765, PeerMode: true, Tailnet: tn})
	if err != nil {
		t.Fatal(err)
	}
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	if _, err := h.EnrollSelf(secure.PubString(pub), name, "linux"); err != nil {
		t.Fatal(err)
	}
	h.Start()
	srv := httptest.NewServer(h.Handler(nil))
	t.Cleanup(func() { srv.Close(); h.Close() })
	return h, srv
}

func myTailnet() *tailnet.Fake {
	return &tailnet.Fake{
		St: &tailnet.Status{Self: tailnet.Node{ID: "n1", Name: "pc", UserID: 7, Login: "Me@Example.com", IsSelf: true}},
		Who: map[string]*tailnet.Identity{
			"100.64.0.2": {Login: "me@example.com", UserID: 7, Node: "laptop"},
			"100.64.0.3": {Login: "friend@example.com", UserID: 9, Node: "friend-phone"},
			"100.64.0.4": {Login: "me@example.com", UserID: 7, Node: "server", Tagged: true},
		},
	}
}

// tsLogin calls /api/tailscale-login as if from ip.
func tsLogin(h *Hub, ip string, hdr map[string]string) (int, string) {
	req := httptest.NewRequest("POST", "/api/tailscale-login", strings.NewReader(`{"browserName":"test"}`))
	req.RemoteAddr = ip + ":40000"
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	req = req.WithContext(context.WithValue(req.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("100.64.0.1"), Port: 8765}))
	rec := httptest.NewRecorder()
	h.Handler(nil).ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func TestPeerTailscaleSignIn(t *testing.T) {
	h, srv := peerHub(t, "pc", myTailnet())

	// Same account from another device: signed in as the owner, created on first use.
	if code, body := tsLogin(h, "100.64.0.2", nil); code != 200 || !strings.Contains(body, `"role":"owner"`) {
		t.Fatalf("owner from tailnet: %d %s", code, body)
	}
	// Someone else's account: refused until added in People.
	if code, _ := tsLogin(h, "100.64.0.3", nil); code != 403 {
		t.Fatal("stranger allowed:", code)
	}
	// Tagged devices and anything outside the tailnet are refused.
	if code, _ := tsLogin(h, "100.64.0.4", nil); code != 403 {
		t.Fatal("tagged node allowed:", code)
	}
	if code, _ := tsLogin(h, "192.168.1.50", nil); code != 403 {
		t.Fatal("LAN caller allowed:", code)
	}
	// Funnel exposes a port to the internet: never trusted, even on loopback.
	if code, _ := tsLogin(h, "127.0.0.1", map[string]string{"Tailscale-Funnel-Request": "?1"}); code != 403 {
		t.Fatal("funnel allowed:", code)
	}
	// Passwords, setup codes and invites don't exist without a Hub.
	c := &client{t: t, base: srv.URL}
	if code := c.do("POST", "/api/login", map[string]string{"username": "me@example.com", "password": "tailscale"}, nil); code != 410 {
		t.Fatal("password login:", code)
	}

	// Owner adds the friend by Tailscale login; no invite is made.
	var auth authResp
	if code := c.do("POST", "/api/tailscale-login", map[string]string{"browserName": "here"}, &auth); code != 200 {
		t.Fatal("loopback login:", code)
	}
	c.token = auth.Token
	var made struct {
		User   store.User `json:"user"`
		Invite string     `json:"invite"`
	}
	if code := c.do("POST", "/api/users", map[string]any{"username": "Friend@Example.com", "role": "viewer"}, &made); code != 200 || made.Invite != "" || made.User.Username != "friend@example.com" {
		t.Fatalf("add person: %d %+v", code, made)
	}
	if code, body := tsLogin(h, "100.64.0.3", nil); code != 200 || !strings.Contains(body, `"role":"viewer"`) {
		t.Fatalf("added friend: %d %s", code, body)
	}
}

func TestPeersFindAndProxy(t *testing.T) {
	tn := myTailnet()
	a, _ := peerHub(t, "pc", tn)
	b, srvB := peerHub(t, "laptop", tn)

	// A learns about B (in real life from the tailnet list or B's hello).
	a.mu.Lock()
	a.candidates[srvB.URL] = time.Now()
	a.mu.Unlock()
	a.discoverPeers()

	b.mu.RLock()
	bID := b.selfID
	b.mu.RUnlock()
	waitFor(t, "B mirrored on A", func() bool {
		a.mu.RLock()
		defer a.mu.RUnlock()
		d := a.devices[bID]
		return d != nil && d.PeerURL == srvB.URL && d.Name != "" && !d.IsHub
	})
	if _, ok := a.isPeer(bID); !ok {
		t.Fatal("B isn't a peer on A")
	}

	// A's own API reaches B's device through the proxy.
	ca := &client{t: t, base: ""}
	srvA := httptest.NewServer(a.Handler(nil))
	defer srvA.Close()
	ca.base = srvA.URL
	var auth authResp
	if code := ca.do("POST", "/api/tailscale-login", map[string]string{"browserName": "here"}, &auth); code != 200 {
		t.Fatal("login on A:", code)
	}
	ca.token = auth.Token
	// Renaming B on A goes to B, and B's update comes back to A.
	if code := ca.do("PATCH", "/api/devices/"+bID, map[string]string{"name": "Work laptop"}, nil); code != 200 {
		t.Fatal("rename via A:", code)
	}
	if d, _ := b.st.DeviceByID(bID); d == nil || d.Name != "Work laptop" {
		t.Fatal("B wasn't renamed")
	}
	waitFor(t, "new name back on A", func() bool {
		a.mu.RLock()
		defer a.mu.RUnlock()
		return a.devices[bID].Name == "Work laptop"
	})
	// B recorded a session for A, named after A.
	ss, _ := b.st.ListSessions("")
	found := false
	for _, s := range ss {
		if strings.HasPrefix(s.Name, "Rouse on ") {
			found = true
		}
	}
	if !found {
		t.Fatal("B has no session for A")
	}

	// A viewer on A can't use B's terminal through A.
	if code := ca.do("POST", "/api/users", map[string]any{"username": "friend@example.com", "role": "viewer"}, nil); code != 200 {
		t.Fatal("add viewer:", code)
	}
	_, body := tsLogin(a, "100.64.0.3", nil)
	tok := between(body, `"token":"`, `"`)
	cv := &client{t: t, base: srvA.URL, token: tok}
	if code := cv.do("POST", "/api/devices/"+bID+"/sessions", map[string]string{"kind": "terminal"}, nil); code != http.StatusForbidden && code != http.StatusNotFound {
		t.Fatal("viewer opened a terminal on a peer:", code)
	}

	// Disconnecting B on A drops the link and keeps it out.
	if code := ca.do("POST", "/api/devices/"+bID+"/block", map[string]bool{"blocked": true}, nil); code != 200 {
		t.Fatal("block:", code)
	}
	waitFor(t, "link dropped", func() bool {
		a.mu.RLock()
		defer a.mu.RUnlock()
		return a.peers[bID] == nil
	})
	a.discoverPeers()
	time.Sleep(300 * time.Millisecond)
	a.mu.RLock()
	relinked := a.peers[bID] != nil
	a.mu.RUnlock()
	if relinked {
		t.Fatal("blocked peer linked again")
	}
}

func between(s, a, b string) string {
	i := strings.Index(s, a)
	if i < 0 {
		return ""
	}
	s = s[i+len(a):]
	if j := strings.Index(s, b); j >= 0 {
		return s[:j]
	}
	return ""
}

// GitHub sign-ins look like name@github; they work like any other account.
func TestPeerGitHubAccount(t *testing.T) {
	h, _ := peerHub(t, "mac", &tailnet.Fake{
		St: &tailnet.Status{Self: tailnet.Node{ID: "n1", Name: "mac", UserID: 7, Login: "Octocat@github", IsSelf: true}},
		Who: map[string]*tailnet.Identity{
			"100.64.0.2": {Login: "Octocat@github", UserID: 7, Node: "iphone"},
		},
	})
	for _, ip := range []string{"100.64.0.2", "127.0.0.1"} {
		if code, body := tsLogin(h, ip, nil); code != 200 || !strings.Contains(body, `"role":"owner"`) {
			t.Fatalf("GitHub account from %s: %d %s", ip, code, body)
		}
	}
}

// noTailscale is a device whose Rouse can't ask Tailscale anything.
type noTailscale struct{ tailnet.Fake }

func (*noTailscale) WhoIs(context.Context, string) (*tailnet.Identity, error) {
	return nil, tailnet.ErrUnavailable
}

// The caller did nothing wrong then, so don't tell them to fix their Tailscale.
func TestPeerTailscaleUnavailable(t *testing.T) {
	h, _ := peerHub(t, "mac", &noTailscale{})
	if code, body := tsLogin(h, "100.64.0.2", nil); code != 503 || !strings.Contains(body, "tailscale_off") {
		t.Fatalf("%d %s", code, body)
	}
}
