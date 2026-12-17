// Package hub is the always-on part of Rouse: it serves the dashboard and
// REST API, keeps the device registry, talks to every agent over one
// WebSocket each, issues session tickets, wakes machines, evaluates alerts,
// runs schedules and scripts, and records the activity log.
package hub

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/yozway/rouse/internal/agent"
	"github.com/yozway/rouse/internal/proto"
	"github.com/yozway/rouse/internal/secure"
	"github.com/yozway/rouse/internal/store"
	"github.com/yozway/rouse/internal/tailnet"
)

// Options configure a Hub.
type Options struct {
	DataDir   string
	Version   string
	Port      int
	Dev       bool // verbose, CORS for the Vite dev server
	FakeDevs  int  // simulated devices (dev mode)
	WebFS     http.FileSystem
	LocalAuth string // secret that lets the on-device app sign in as owner (Android)

	// PeerMode: no Hub. Every device runs Rouse, people sign in with their
	// Tailscale account, and devices find each other through Tailscale.
	PeerMode bool
	Tailnet  tailnet.Client
}

// Hub is the running hub.
type Hub struct {
	opt Options
	st  *store.Store
	key *secure.KeyPair
	box *secretBox

	mu      sync.RWMutex
	devices map[string]*store.Device // cache with live fields
	agents  map[string]*agentConn
	lives   map[*liveConn]struct{}
	enroll  map[string]*oneTime // hash(code) → code (enrollment)
	setup   *oneTime            // first-run owner setup code
	invites map[string]*oneTime // hash(code) → user invite
	tunnels map[string]chan tunnelEnd
	wakes   map[string]*wakeState

	loginLimit *secure.Limiter
	codeLimit  *secure.Limiter
	alerts     *alertEngine
	fake       *fakeFleet
	srvCtx     context.Context
	cancel     context.CancelFunc
	selfID     string // device id of the hub's own agent
	localAgent *agent.Agent
	tsOwner    string // last known Tailscale login of this device
	peers      map[string]*peerLink
	candidates map[string]time.Time // peer base URLs learned from callers
	ptok       *peerTokens
}

type oneTime struct {
	Code     string
	Expires  time.Time
	Platform string
	GroupID  string
	UserID   string
	By       string
}

// New opens the database and keys.
func New(opt Options) (*Hub, error) {
	if err := os.MkdirAll(opt.DataDir, 0o700); err != nil {
		return nil, err
	}
	st, err := store.Open(opt.DataDir)
	if err != nil {
		return nil, err
	}
	key, err := secure.LoadOrCreateKey(filepath.Join(opt.DataDir, "hub.key"))
	if err != nil {
		return nil, err
	}
	box, err := loadSecretBox(filepath.Join(opt.DataDir, "secrets.key"))
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	h := &Hub{
		opt: opt, st: st, key: key, box: box,
		devices: map[string]*store.Device{}, agents: map[string]*agentConn{}, lives: map[*liveConn]struct{}{},
		enroll: map[string]*oneTime{}, invites: map[string]*oneTime{}, tunnels: map[string]chan tunnelEnd{}, wakes: map[string]*wakeState{},
		peers: map[string]*peerLink{}, candidates: map[string]time.Time{},
		loginLimit: secure.NewLimiter(10, 10*time.Minute), codeLimit: secure.NewLimiter(10, 10*time.Minute),
		srvCtx: ctx, cancel: cancel,
	}
	h.alerts = newAlertEngine(h)
	if err := h.bootstrap(); err != nil {
		return nil, err
	}
	devs, err := st.ListDevices()
	if err != nil {
		return nil, err
	}
	for _, d := range devs {
		d.Status = "offline"
		if d.WakeOnly {
			d.Status = "offline"
		}
		h.devices[d.ID] = d
	}
	if opt.FakeDevs > 0 {
		h.fake = newFakeFleet(h, opt.FakeDevs)
	}
	return h, nil
}

// bootstrap creates the default group, built-in alert rules and the setup code.
func (h *Hub) bootstrap() error {
	if gs, _ := h.st.ListGroups(); len(gs) == 0 {
		if err := h.st.CreateGroup(&store.Group{ID: secure.RandomID(), Name: "My devices", Description: "Everything you add goes here unless you choose another group."}); err != nil {
			return err
		}
	}
	h.ensureBuiltinRules()
	p := filepath.Join(h.opt.DataDir, "setup-code")
	if h.opt.PeerMode {
		_ = os.Remove(p) // the owner is whoever owns this device in Tailscale
	} else if h.st.CountUsers() == 0 {
		code := ""
		if b, err := os.ReadFile(p); err == nil {
			code = strings.TrimSpace(string(b))
		}
		if len(secure.NormalizeCode(code)) != 10 {
			code = secure.NewCode()
			_ = os.WriteFile(p, []byte(code+"\n"), 0o600)
		}
		h.setup = &oneTime{Code: code, Expires: time.Now().Add(100 * 365 * 24 * time.Hour)}
	} else {
		_ = os.Remove(p)
	}
	return nil
}

// SetupCode returns the first-run code (empty once an owner exists).
func (h *Hub) SetupCode() string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.setup == nil {
		return ""
	}
	return h.setup.Code
}

// PubKey returns the hub public key (base64url).
func (h *Hub) PubKey() string { return secure.PubString(h.key.Pub) }

// Store exposes the database (CLI tools).
func (h *Hub) Store() *store.Store { return h.st }

// Start launches background work.
func (h *Hub) Start() {
	go h.housekeeping()
	go h.scheduler()
	go h.wakeOnlyProber()
	go h.alerts.loop()
	if h.opt.PeerMode {
		h.startPeers()
	}
	if h.fake != nil {
		go h.fake.run()
	}
}

// Close stops the hub.
func (h *Hub) Close() {
	h.cancel()
	h.st.Close()
}

func (h *Hub) housekeeping() {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-h.srvCtx.Done():
			return
		case <-t.C:
		}
		days := h.settings().RetentionDays
		if days <= 0 {
			days = 7
		}
		h.st.Rollup(24*time.Hour, time.Duration(days)*24*time.Hour)
		h.st.PruneSessions()
		now := time.Now()
		h.mu.Lock()
		for k, c := range h.enroll {
			if now.After(c.Expires) {
				delete(h.enroll, k)
			}
		}
		for k, c := range h.invites {
			if now.After(c.Expires) {
				delete(h.invites, k)
			}
		}
		h.mu.Unlock()
	}
}

// HubURLs returns the addresses agents and browsers can use, best first.
func (h *Hub) HubURLs() []string {
	h.mu.RLock()
	self := h.devices[h.selfID]
	h.mu.RUnlock()
	port := h.opt.Port
	var out []string
	add := func(host string) {
		if host == "" {
			return
		}
		u := fmt.Sprintf("http://%s:%d", host, port)
		if strings.Contains(host, ":") {
			u = fmt.Sprintf("http://[%s]:%d", host, port)
		}
		for _, x := range out {
			if x == u {
				return
			}
		}
		out = append(out, u)
	}
	if self != nil {
		if self.Addresses.MagicDNS != "" {
			add(strings.SplitN(self.Addresses.MagicDNS, ".", 2)[0])
			add(self.Addresses.MagicDNS)
		}
		for _, ip := range self.Addresses.Tailscale {
			if net.ParseIP(ip).To4() != nil {
				add(ip)
			}
		}
		for _, ip := range self.Addresses.LAN {
			add(ip)
		}
	}
	if len(out) == 0 {
		if hn, err := os.Hostname(); err == nil {
			add(hn)
		}
	}
	return out
}

// DashboardURL is used in alert links.
func (h *Hub) DashboardURL() string {
	if u := h.settings().PublicURL; u != "" {
		return strings.TrimRight(u, "/")
	}
	if us := h.HubURLs(); len(us) > 0 {
		return us[0]
	}
	return fmt.Sprintf("http://localhost:%d", h.opt.Port)
}

// SetSelf records which device is the hub's own agent.
func (h *Hub) SetSelf(id string) {
	h.mu.Lock()
	h.selfID = id
	h.mu.Unlock()
}

// EnrollSelf registers the hub's own agent without a code.
func (h *Hub) EnrollSelf(pub, hostname, platform string) (string, error) {
	g, _ := h.st.ListGroups()
	d := &store.Device{ID: secure.RandomID(), GroupID: g[0].ID, Name: niceName(hostname, platform) + hubSuffix(h.opt.PeerMode), Hostname: hostname, Platform: platform,
		PubKey: pub, IsHub: true, Port: h.opt.Port, AllowControl: true}
	if err := h.st.CreateDevice(d); err != nil {
		return "", err
	}
	d.Status = "offline"
	h.mu.Lock()
	h.devices[d.ID] = d
	h.selfID = d.ID
	h.mu.Unlock()
	return d.ID, nil
}

func logf(f string, a ...any) { log.Printf("hub: "+f, a...) }

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func niceName(host, platform string) string {
	if host == "" || host == "localhost" {
		switch platform {
		case "android":
			return "Android phone"
		case "windows":
			return "Windows PC"
		case "darwin":
			return "Mac"
		}
		return "Computer"
	}
	host = strings.SplitN(host, ".", 2)[0]
	return host
}

var _ = proto.DefaultPort

// DeviceCount is the number of devices known to the Hub (for the app's status card).
func (h *Hub) DeviceCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.devices)
}

func hubSuffix(peer bool) string {
	if peer {
		return ""
	}
	return " (Hub)"
}

// HasDevice reports whether id is in this Rouse's device list.
func (h *Hub) HasDevice(id string) bool {
	if id == "" {
		return false
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.devices[id] != nil
}
