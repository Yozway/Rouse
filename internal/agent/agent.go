// Package agent is Rouse on a controlled device: it keeps one outbound
// WebSocket to the Hub, reports metrics, runs commands, and serves direct
// sessions (terminal, files, desktop) authorised by Hub-signed tickets.
package agent

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yozway/rouse/internal/config"
	"github.com/yozway/rouse/internal/metrics"
	"github.com/yozway/rouse/internal/power"
	"github.com/yozway/rouse/internal/proto"
	"github.com/yozway/rouse/internal/secure"
	"github.com/yozway/rouse/internal/term"
	"github.com/yozway/rouse/internal/wol"
)

// Agent is one running agent.
type Agent struct {
	screen  atomic.Pointer[helperUI] // Windows: SYSTEM screen helper, if running
	Cfg     *config.Agent
	Key     *secure.KeyPair
	Version string
	DataDir string
	IsHub   bool

	mu       sync.Mutex
	ui       UI
	hubPub   ed25519.PublicKey
	policy   proto.Policy
	conn     *websocket.Conn
	wmu      sync.Mutex
	interval atomic.Int64
	sessions map[string]*session
	nonces   *secure.NonceCache
	nmu      sync.Mutex
	collect  *metrics.Collector
	state    atomic.Value // "connecting", "online", "offline", "blocked"
	lastErr  atomic.Value
	stop     chan struct{}
	kick     chan struct{}
	fileTok  map[string]*fileSession

	// OnState is called when the hub connection state changes (Android UI, tray).
	OnState func(state, detail string)
	// OnChat delivers a chat message from a dashboard user to the device UI.
	OnChat func(from, text string)
}

type session struct {
	info   SessionInfo
	sid    string // hub login session that owns it
	cancel func()
}

// New creates an agent from its config.
func New(cfg *config.Agent, dataDir, version string) (*Agent, error) {
	key, err := secure.LoadOrCreateKey(dataDir + string(os.PathSeparator) + "agent.key")
	if err != nil {
		return nil, err
	}
	a := &Agent{
		Cfg: cfg, Key: key, Version: version, DataDir: dataDir,
		ui: NoUI{}, sessions: map[string]*session{}, nonces: secure.NewNonceCache(),
		collect: metrics.New(), stop: make(chan struct{}), kick: make(chan struct{}, 1), fileTok: map[string]*fileSession{},
	}
	a.interval.Store(30000)
	a.state.Store("connecting")
	a.lastErr.Store("")
	if cfg.HubPubKey != "" {
		a.hubPub, _ = secure.ParsePub(cfg.HubPubKey)
	}
	a.policy = proto.Policy{AllowControl: true}
	return a, nil
}

// SetUI swaps the session UI (helper connects/disconnects).
func (a *Agent) SetUI(u UI) {
	a.mu.Lock()
	if u == nil {
		u = NoUI{}
	}
	a.ui = u
	a.mu.Unlock()
	a.sendHello() // capabilities changed
}

func (a *Agent) getUI() UI {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ui
}

// State returns the hub link state and last error.
func (a *Agent) State() (string, string) {
	return a.state.Load().(string), a.lastErr.Load().(string)
}

func (a *Agent) setState(s, detail string) {
	a.state.Store(s)
	a.lastErr.Store(detail)
	if a.OnState != nil {
		a.OnState(s, detail)
	}
}

// Privacy returns the effective privacy (device's own settings combined with
// the Hub's policy; the stricter wins).
func (a *Agent) Privacy() proto.Privacy {
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.Cfg.Privacy
	return proto.Privacy{
		AllowControl: p.AllowControl && a.policy.AllowControl,
		AskConsent:   p.AskConsent || a.policy.AskConsent,
		Paused:       p.Paused || a.policy.Paused,
	}
}

// SetLocalPrivacy changes the device's own privacy settings (tray / Android UI).
// Turning control off or pausing drops active sessions immediately.
func (a *Agent) SetLocalPrivacy(p proto.Privacy) error {
	a.mu.Lock()
	a.Cfg.Privacy = p
	a.mu.Unlock()
	if err := a.Cfg.Save(); err != nil {
		return err
	}
	if !p.AllowControl || p.Paused {
		a.dropSessions("")
	}
	a.sendHello()
	return nil
}

// Stop ends Run.
func (a *Agent) Stop() {
	select {
	case <-a.stop:
	default:
		close(a.stop)
	}
	a.wmu.Lock()
	if a.conn != nil {
		a.conn.Close()
	}
	a.wmu.Unlock()
}

// Reconnect forces a reconnect now (network changed).
func (a *Agent) Reconnect() {
	a.wmu.Lock()
	if a.conn != nil {
		a.conn.Close()
	}
	a.wmu.Unlock()
	select {
	case a.kick <- struct{}{}:
	default:
	}
}

func (a *Agent) hubURLs() []string {
	urls := []string{a.Cfg.HubURL}
	for _, u := range a.Cfg.HubURLs {
		if u != a.Cfg.HubURL {
			urls = append(urls, u)
		}
	}
	return urls
}

// Run keeps the hub connection alive until Stop.
func (a *Agent) Run() {
	go a.metricsLoop()
	go a.autoUpdateLoop()
	backoff := time.Second
	idx := 0
	for {
		select {
		case <-a.stop:
			return
		default:
		}
		urls := a.hubURLs()
		u := urls[idx%len(urls)]
		start := time.Now()
		err := a.connect(u)
		if err == errBlocked {
			a.setState("blocked", "This device was disconnected from the Hub. Remove Rouse or add it again.")
			select {
			case <-a.stop:
				return
			case <-time.After(10 * time.Minute):
			case <-a.kick:
			}
			continue
		}
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		a.setState("offline", msg)
		if time.Since(start) > time.Minute {
			backoff = time.Second
		}
		idx++
		j := time.Duration(rand.Int63n(int64(backoff / 2)))
		select {
		case <-a.stop:
			return
		case <-a.kick:
			backoff = time.Second
		case <-time.After(backoff + j):
		}
		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
}

var errBlocked = errors.New("blocked")

func wsURL(hub, path string) string {
	u := strings.TrimRight(hub, "/")
	u = strings.Replace(u, "https://", "wss://", 1)
	u = strings.Replace(u, "http://", "ws://", 1)
	return u + path
}

var dialer = &websocket.Dialer{HandshakeTimeout: 10 * time.Second, Proxy: http.ProxyFromEnvironment}

func (a *Agent) connect(hub string) error {
	c, resp, err := dialer.Dial(wsURL(hub, "/api/agent/ws?dev="+url.QueryEscape(a.Cfg.DeviceID)), nil)
	if err != nil {
		if resp != nil && resp.StatusCode == 403 {
			return errBlocked
		}
		return fmt.Errorf("can't reach the Hub at %s", hub)
	}
	defer c.Close()
	c.SetReadLimit(16 << 20)
	// Challenge.
	c.SetReadDeadline(time.Now().Add(15 * time.Second))
	var ch struct {
		T     string `json:"t"`
		Nonce string `json:"nonce"`
		Hub   string `json:"hubKey"`
		Sig   string `json:"sig"`
	}
	if err := c.ReadJSON(&ch); err != nil || ch.T != "challenge" {
		return errors.New("the Hub didn't answer correctly")
	}
	// The Hub proves itself too: it signs our device id + its nonce.
	if a.hubPub != nil && !secure.Verify(a.hubPub, []byte("hub:"+a.Cfg.DeviceID+":"+ch.Nonce), ch.Sig) {
		return errors.New("the Hub's identity doesn't match. Rouse refused to connect")
	}
	a.wmu.Lock()
	a.conn = c
	a.wmu.Unlock()
	defer func() {
		a.wmu.Lock()
		a.conn = nil
		a.wmu.Unlock()
	}()
	a.sendHelloSig(ch.Nonce)
	c.SetReadDeadline(time.Now().Add(15 * time.Second))
	var ok proto.Envelope
	if err := c.ReadJSON(&ok); err != nil {
		return errors.New("the Hub closed the connection")
	}
	if ok.T == "blocked" || ok.T == "unknown" {
		return errBlocked
	}
	if ok.T != "welcome" {
		return errors.New("the Hub refused this device")
	}
	var w struct {
		Policy  proto.Policy `json:"policy"`
		HubURLs []string     `json:"hubUrls"`
	}
	_ = json.Unmarshal(ok.Data, &w)
	a.applyPolicy(w.Policy)
	if len(w.HubURLs) > 0 {
		a.Cfg.HubURLs = w.HubURLs
		_ = a.Cfg.Save()
	}
	a.setState("online", "")
	if d := metrics.CollectDetails(); d != nil {
		a.send("details", "", d)
	}
	a.send("metrics", "", a.collect.Sample())
	for {
		c.SetReadDeadline(time.Now().Add(60 * time.Second))
		var env proto.Envelope
		if err := c.ReadJSON(&env); err != nil {
			return errors.New("lost the connection to the Hub")
		}
		a.handle(env)
	}
}

func (a *Agent) send(t, id string, v any) {
	b, _ := json.Marshal(v)
	a.wmu.Lock()
	defer a.wmu.Unlock()
	if a.conn == nil {
		return
	}
	a.conn.SetWriteDeadline(time.Now().Add(15 * time.Second))
	_ = a.conn.WriteJSON(proto.Envelope{T: t, ID: id, Data: b})
}

func (a *Agent) hello() proto.Hello {
	addr, macs := Addresses()
	hn, _ := os.Hostname()
	ui := a.desktopUI()
	dOK, dNote := ui.DesktopAvailable()
	caps := proto.Capabilities{
		Desktop: dOK, DesktopNote: dNote, Codecs: []string{"jpeg"},
		Terminal: true, Files: true, Power: power.Supported(), Wake: true, Message: true,
		Shells:     term.Shells(),
		AutoUpdate: a.autoUpdateCap(),
	}
	if runtime.GOOS == "android" {
		caps.Codecs = []string{"h264"}
	} else if dOK && desktopH264() {
		caps.Codecs = append(caps.Codecs, "h264")
	}
	m := a.collect.Sample()
	caps.GPU = m.GPU != nil
	caps.Battery = m.Battery != nil
	plat := runtime.GOOS
	return proto.Hello{
		DeviceID: a.Cfg.DeviceID, Version: a.Version, Protocol: proto.ProtocolVersion,
		Platform: plat, OS: osName(), Arch: runtime.GOARCH, Hostname: hn,
		Capabilities: caps, Addresses: addr, MACs: macs, Port: a.Cfg.Port, Privacy: a.Cfg.Privacy, IsHub: a.IsHub,
	}
}

func (a *Agent) sendHelloSig(nonce string) {
	h := a.hello()
	h.Sig = a.Key.Sign([]byte("agent:" + a.Cfg.DeviceID + ":" + nonce))
	a.send("hello", "", h)
}

// sendHello re-sends capabilities after a change (no signature needed: the
// connection is already authenticated).
func (a *Agent) sendHello() {
	go a.send("update", "", a.hello())
}

func (a *Agent) applyPolicy(p proto.Policy) {
	a.mu.Lock()
	a.policy = p
	if len(p.FileRoots) > 0 {
		a.Cfg.FileRoots = p.FileRoots
	}
	if p.Name != "" {
		a.Cfg.Name = p.Name
	}
	a.mu.Unlock()
	eff := a.Privacy()
	if !eff.AllowControl || eff.Paused {
		a.dropSessions("")
	}
}

func (a *Agent) metricsLoop() {
	for {
		iv := time.Duration(a.interval.Load()) * time.Millisecond
		select {
		case <-a.stop:
			return
		case <-time.After(iv):
		}
		if s, _ := a.State(); s == "online" {
			a.send("metrics", "", a.collect.Sample())
		}
	}
}

func (a *Agent) handle(env proto.Envelope) {
	switch env.T {
	case "ping":
		a.send("pong", env.ID, nil)
	case "watch":
		var w proto.Watch
		if json.Unmarshal(env.Data, &w) == nil && w.IntervalMS >= 1000 {
			old := a.interval.Swap(int64(w.IntervalMS))
			if old > int64(w.IntervalMS) {
				go a.send("metrics", "", a.collect.Sample())
			}
		}
	case "policy":
		var p proto.Policy
		if json.Unmarshal(env.Data, &p) == nil {
			a.applyPolicy(p)
		}
	case "revoke":
		var r proto.Revoke
		if json.Unmarshal(env.Data, &r) == nil {
			if r.All {
				a.dropSessions("")
			} else {
				a.dropSessions(r.SessionID)
			}
		}
	case "cmd":
		var c proto.Command
		if json.Unmarshal(env.Data, &c) == nil {
			go func() {
				res := a.command(c)
				a.send("result", env.ID, res)
			}()
		}
	case "tunnel":
		var t proto.TunnelOpen
		if json.Unmarshal(env.Data, &t) == nil {
			go a.serveTunnel(t)
		}
	case "chat":
		var m struct {
			From string `json:"from"`
			Text string `json:"text"`
		}
		if json.Unmarshal(env.Data, &m) == nil {
			if a.OnChat != nil {
				a.OnChat(m.From, m.Text)
			} else {
				a.getUI().Message(m.From, m.Text)
			}
		}
	case "removed":
		// The owner removed this device: forget the Hub (keys stay).
		a.dropSessions("")
		a.Cfg.DeviceID, a.Cfg.HubPubKey, a.Cfg.HubURL = "", "", ""
		_ = a.Cfg.Save()
		a.setState("blocked", "This device was removed from the Hub.")
		go a.Stop()
	}
}

// SendChat sends a reply from the person at the device.
func (a *Agent) SendChat(text string) {
	a.send("chat", "", map[string]string{"text": text})
}

// commandKinds are the actions that change the device; they honour
// "Remote control" and "Ask first" like sessions do.
var commandKinds = map[string]string{"power": "power", "exec": "script", "update": "update", "uninstall": "uninstall"}

func (a *Agent) command(c proto.Command) proto.Result {
	eff := a.Privacy()
	if kind, ok := commandKinds[c.Action]; ok {
		if c.Action == "power" && c.Op != "lock" {
			kind = "power-" + c.Op
		}
		if eff.Paused {
			return proto.Result{Error: "Rouse is paused on this device."}
		}
		// Locking the screen only protects the device; allow it even when control is off.
		if !eff.AllowControl && !(c.Action == "power" && c.Op == "lock") {
			return proto.Result{Error: "Remote control is turned off on this device."}
		}
		if c.Action != "power" || c.Op != "lock" {
			user := c.User
			if user == "" {
				user = "Someone on the Hub"
			}
			if err := a.consent(&proto.Ticket{UserName: user}, kind); err != nil {
				return proto.Result{Error: err.Error()}
			}
		}
	}
	switch c.Action {
	case "power":
		if c.Op == "lock" {
			if err := a.getUI().Lock(); err == nil {
				return proto.Result{OK: true}
			}
		}
		// Reply first: shutdown may kill us before the answer leaves.
		go func() {
			time.Sleep(700 * time.Millisecond)
			if err := power.Do(c.Op); err != nil {
				log.Printf("power %s: %v", c.Op, err)
				a.send("event", "", proto.Event{Kind: "error", Detail: c.Op + ": " + err.Error()})
			}
		}()
		return proto.Result{OK: true}
	case "wake":
		if err := wol.Send(c.MAC, c.Broadcast); err != nil {
			return proto.Result{Error: err.Error()}
		}
		return proto.Result{OK: true}
	case "probe":
		return proto.Result{OK: wol.Probe(context.Background(), c.Host, c.Ports)}
	case "message":
		a.getUI().Message(c.Title, c.Text)
		return proto.Result{OK: true}
	case "exec":
		out, code, err := term.Exec(context.Background(), c.Shell, c.Script, time.Duration(c.Timeout)*time.Second)
		r := proto.Result{OK: err == nil, Output: out, Code: code}
		if err != nil {
			r.Error = err.Error()
		}
		return r
	case "uninstall":
		go uninstallSelf()
		return proto.Result{OK: true}
	case "autoupdate":
		if c.On == nil || runtime.GOOS == "android" {
			return proto.Result{Error: "This device can't update itself."}
		}
		a.mu.Lock()
		a.Cfg.AutoUpdate = *c.On
		a.mu.Unlock()
		if err := a.Cfg.Save(); err != nil {
			return proto.Result{Error: err.Error()}
		}
		a.sendHello()
		return proto.Result{OK: true}
	case "update":
		go func() {
			if err := SelfUpdate(a.Version); err != nil {
				a.send("event", "", proto.Event{Kind: "error", Detail: "update: " + err.Error()})
			}
		}()
		return proto.Result{OK: true}
	}
	return proto.Result{Error: "unknown action"}
}

// ---- sessions ----

func (a *Agent) addSession(kind, user, sid string, cancel func()) string {
	id := secure.RandomID()
	a.mu.Lock()
	a.sessions[id] = &session{info: SessionInfo{ID: id, Kind: kind, User: user, Since: time.Now().UnixMilli()}, sid: sid, cancel: cancel}
	list := a.sessionListLocked()
	a.mu.Unlock()
	a.getUI().Indicator(list)
	a.send("event", "", proto.Event{Kind: "session_started", Session: id, SessKind: kind, User: user})
	return id
}

func (a *Agent) endSession(id string) {
	a.mu.Lock()
	s, ok := a.sessions[id]
	delete(a.sessions, id)
	list := a.sessionListLocked()
	a.mu.Unlock()
	if ok {
		a.getUI().Indicator(list)
		a.send("event", "", proto.Event{Kind: "session_ended", Session: id, SessKind: s.info.Kind, User: s.info.User})
	}
}

func (a *Agent) sessionListLocked() []SessionInfo {
	out := make([]SessionInfo, 0, len(a.sessions))
	for _, s := range a.sessions {
		out = append(out, s.info)
	}
	return out
}

// Sessions lists active remote sessions.
func (a *Agent) Sessions() []SessionInfo {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.sessionListLocked()
}

// dropSessions ends sessions for a hub login session ("" = all).
func (a *Agent) dropSessions(sid string) {
	a.mu.Lock()
	var cancels []func()
	for _, s := range a.sessions {
		if sid == "" || s.sid == sid {
			cancels = append(cancels, s.cancel)
		}
	}
	for k, f := range a.fileTok {
		if sid == "" || f.sid == sid {
			delete(a.fileTok, k)
		}
	}
	a.mu.Unlock()
	for _, c := range cancels {
		c()
	}
}

// EndSession is the "End" button on the device.
func (a *Agent) EndSession(id string) {
	a.mu.Lock()
	s := a.sessions[id]
	a.mu.Unlock()
	if s != nil {
		s.cancel()
	}
}

// EndAll ends every session (tray "End all").
func (a *Agent) EndAll() { a.dropSessions("") }

// ---- tickets ----

func (a *Agent) verifyTicket(tok, kind string) (*proto.Ticket, error) {
	if a.hubPub == nil {
		return nil, errors.New("This device hasn't joined a Hub.")
	}
	var t proto.Ticket
	if err := secure.VerifyJSON(a.hubPub, tok, &t); err != nil {
		return nil, errors.New("This link has expired. Go back and try again.")
	}
	if t.DeviceID != a.Cfg.DeviceID || t.Kind != kind {
		return nil, errors.New("This link is for a different device.")
	}
	exp := time.UnixMilli(t.Exp)
	if time.Now().After(exp) {
		return nil, errors.New("This link has expired. Go back and try again.")
	}
	a.nmu.Lock()
	fresh := a.nonces.Use(t.Nonce, exp)
	a.nmu.Unlock()
	if !fresh {
		return nil, errors.New("This link was already used. Go back and try again.")
	}
	eff := a.Privacy()
	if eff.Paused {
		return nil, errors.New("Rouse is paused on this device. Someone at the device can resume it.")
	}
	if !eff.AllowControl {
		return nil, errors.New("Remote control is turned off on this device. Someone at the device can turn it back on.")
	}
	return &t, nil
}

// consent asks the person at the device when required.
func (a *Agent) consent(t *proto.Ticket, kind string) error {
	if !a.Privacy().AskConsent {
		return nil
	}
	if !a.getUI().Consent(t.UserName, kind) {
		a.send("event", "", proto.Event{Kind: "consent_denied", SessKind: kind, User: t.UserName})
		return errors.New("The person at the device didn't allow it (or didn't answer in 30 seconds).")
	}
	return nil
}

var (
	osOnce sync.Once
	osStr  string
)

func osName() string {
	osOnce.Do(func() {
		osStr = runtime.GOOS
		if d := metrics.CollectDetails(); d != nil && d.OS != "" {
			osStr = d.OS
		}
	})
	return osStr
}

// HubHost returns the hostname part of the hub URL (for display).
func (a *Agent) HubHost() string {
	u, err := url.Parse(a.Cfg.HubURL)
	if err != nil {
		return a.Cfg.HubURL
	}
	return u.Host
}
