package hub

// No-Hub mode, part 2: devices find each other through Tailscale.
//
// Each device runs a full Rouse (dashboard + its own agent). It looks for
// other Rouse devices on the tailnet, signs in to them with Tailscale (they
// see it's your device), and follows their live updates. In the dashboard
// those devices look like any other; requests for them are passed through
// to the device itself. When a device is off, the others remember enough
// (its MAC addresses and network) to wake it.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yozway/rouse/internal/proto"
	"github.com/yozway/rouse/internal/store"
	"github.com/yozway/rouse/internal/wol"
)

// peerLink follows one other Rouse device.
type peerLink struct {
	id     string // its device id
	base   string // http://100.x.y.z:8765
	node   string // Tailscale node id
	cancel context.CancelFunc
}

var peerHTTP = &http.Client{Timeout: 8 * time.Second}

// peerTokens are our sign-ins on other devices, kept so a restart doesn't
// add a new entry to their "Signed-in browsers" list every time.
type peerTokens struct {
	mu   sync.Mutex
	path string
	m    map[string]string // base URL → token
}

func (t *peerTokens) load() {
	t.m = map[string]string{}
	if b, err := os.ReadFile(t.path); err == nil {
		_ = json.Unmarshal(b, &t.m)
	}
}

func (t *peerTokens) get(base string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.m[base]
}

func (t *peerTokens) set(base, tok string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if tok == "" {
		delete(t.m, base)
	} else {
		t.m[base] = tok
	}
	b, _ := json.Marshal(t.m)
	_ = os.WriteFile(t.path, b, 0o600)
}

// startPeers begins looking for other devices (no-Hub mode only).
func (h *Hub) startPeers() {
	h.ptok = &peerTokens{path: filepath.Join(h.opt.DataDir, "peer-tokens.json")}
	h.ptok.load()
	go func() {
		select {
		case <-h.srvCtx.Done():
			return
		case <-time.After(2 * time.Second):
		}
		t := time.NewTicker(20 * time.Second)
		defer t.Stop()
		for {
			h.discoverPeers()
			select {
			case <-h.srvCtx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

type peerTarget struct{ base, node string }

// discoverPeers lists candidate devices and links any new Rouse found.
func (h *Hub) discoverPeers() {
	var targets []peerTarget
	seen := map[string]bool{}
	add := func(base, node string) {
		if base != "" && !seen[base] {
			seen[base] = true
			targets = append(targets, peerTarget{base, node})
		}
	}
	if h.opt.Tailnet != nil {
		ctx, cancel := context.WithTimeout(h.srvCtx, 5*time.Second)
		st, err := h.opt.Tailnet.Status(ctx)
		cancel()
		if err == nil {
			for _, p := range st.Peers {
				if !p.Online || p.IsTagged || p.UserID != st.Self.UserID {
					continue // only your own devices
				}
				for _, ip := range p.IPs {
					if net.ParseIP(ip).To4() != nil {
						add(baseURL(ip, proto.DefaultPort), p.ID)
						break
					}
				}
			}
		}
	}
	h.mu.Lock()
	for b, at := range h.candidates {
		if time.Since(at) > 10*time.Minute {
			delete(h.candidates, b)
		}
	}
	var cands []string
	for b := range h.candidates {
		cands = append(cands, b)
	}
	var remembered []peerTarget
	for _, d := range h.devices {
		if d.PeerURL != "" && !d.Blocked {
			remembered = append(remembered, peerTarget{d.PeerURL, d.PeerNode})
		}
	}
	h.mu.Unlock()
	for _, b := range cands {
		add(b, "")
	}
	for _, t := range remembered {
		add(t.base, t.node)
	}
	for _, t := range targets {
		if h.linkedBase(t.base) {
			continue
		}
		go h.probePeer(t.base, t.node)
	}
}

func baseURL(ip string, port int) string {
	return "http://" + net.JoinHostPort(ip, fmt.Sprint(port))
}

func (h *Hub) linkedBase(base string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, l := range h.peers {
		if l.base == base {
			return true
		}
	}
	return false
}

// peerLogin signs in to another device with Tailscale.
func (h *Hub) peerLogin(base string) (string, error) {
	if tok := h.ptok.get(base); tok != "" {
		return tok, nil
	}
	name := "Rouse on " + h.selfName()
	body, _ := json.Marshal(map[string]string{"browserName": name})
	req, _ := http.NewRequestWithContext(h.srvCtx, "POST", base+"/api/tailscale-login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res, err := peerHTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var out authResp
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&out) != nil || out.Token == "" {
		return "", fmt.Errorf("sign-in refused (%d)", res.StatusCode)
	}
	h.ptok.set(base, out.Token)
	return out.Token, nil
}

func (h *Hub) selfName() string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if d := h.devices[h.selfID]; d != nil {
		return d.Name
	}
	hn, _ := os.Hostname()
	return hn
}

// peerDo calls another device's API, signing in again once if needed.
func (h *Hub) peerDo(base, method, path string, in, out any) error {
	return h.peerDoWith(peerHTTP, base, method, path, in, out)
}

func (h *Hub) peerDoWith(cl *http.Client, base, method, path string, in, out any) error {
	for attempt := 0; attempt < 2; attempt++ {
		tok, err := h.peerLogin(base)
		if err != nil {
			return err
		}
		var rd io.Reader
		if in != nil {
			b, _ := json.Marshal(in)
			rd = bytes.NewReader(b)
		}
		req, _ := http.NewRequestWithContext(h.srvCtx, method, base+path, rd)
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		res, err := cl.Do(req)
		if err != nil {
			return err
		}
		b, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
		res.Body.Close()
		if res.StatusCode == 401 {
			h.ptok.set(base, "")
			continue
		}
		if res.StatusCode != 200 {
			var e struct {
				Error proto.Error `json:"error"`
			}
			if json.Unmarshal(b, &e) == nil && e.Error.Message != "" {
				return &apiErr{Status: res.StatusCode, E: e.Error}
			}
			return fmt.Errorf("%s answered %d", base, res.StatusCode)
		}
		if out != nil {
			return json.Unmarshal(b, out)
		}
		return nil
	}
	return errors.New("sign-in refused")
}

type peerHello struct {
	DeviceID string `json:"deviceId"`
	Name     string `json:"name"`
	Version  string `json:"version"`
	Peer     bool   `json:"peer"`
}

// probePeer checks whether base runs Rouse and, if so, follows it.
func (h *Hub) probePeer(base, node string) {
	var hi peerHello
	if err := h.peerDo(base, "GET", fmt.Sprintf("/api/peer/hello?port=%d", h.opt.Port), nil, &hi); err != nil || hi.DeviceID == "" {
		return
	}
	h.mu.Lock()
	if hi.DeviceID == h.selfID || h.peers[hi.DeviceID] != nil {
		h.mu.Unlock()
		return
	}
	if d := h.devices[hi.DeviceID]; d != nil && d.Blocked {
		h.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(h.srvCtx)
	l := &peerLink{id: hi.DeviceID, base: base, node: node, cancel: cancel}
	h.peers[hi.DeviceID] = l
	h.mu.Unlock()
	go h.runPeer(ctx, l)
}

// runPeer follows a device's live updates until it goes away.
func (h *Hub) runPeer(ctx context.Context, l *peerLink) {
	defer func() {
		h.mu.Lock()
		if h.peers[l.id] == l {
			delete(h.peers, l.id)
		}
		h.mu.Unlock()
		h.setOnline(l.id, false)
	}()
	for fails := 0; fails < 3; {
		err := h.followPeer(ctx, l)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			fails++
		} else {
			fails = 0
		}
		h.setOnline(l.id, false)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Duration(2+3*fails) * time.Second):
		}
	}
}

func (h *Hub) followPeer(ctx context.Context, l *peerLink) error {
	tok, err := h.peerLogin(l.base)
	if err != nil {
		return err
	}
	d := websocket.Dialer{HandshakeTimeout: 8 * time.Second}
	c, _, err := d.DialContext(ctx, "ws"+strings.TrimPrefix(l.base, "http")+"/api/live", nil)
	if err != nil {
		return err
	}
	defer c.Close()
	go func() { <-ctx.Done(); c.Close() }()
	if err := c.WriteJSON(map[string]string{"t": "auth", "token": tok}); err != nil {
		return err
	}
	_ = c.WriteJSON(map[string]any{"t": "watch", "ids": []string{l.id}})
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	go func() {
		for range ping.C {
			if c.WriteJSON(map[string]string{"t": "ping"}) != nil {
				return
			}
		}
	}()
	for {
		c.SetReadDeadline(time.Now().Add(70 * time.Second))
		var m struct {
			T string          `json:"t"`
			D json.RawMessage `json:"d"`
		}
		if err := c.ReadJSON(&m); err != nil {
			return err
		}
		switch m.T {
		case "signed_out":
			h.ptok.set(l.base, "")
			return errors.New("signed out")
		case "hello":
			var hi struct {
				Devices []*store.Device `json:"devices"`
			}
			if json.Unmarshal(m.D, &hi) == nil {
				for _, rd := range hi.Devices {
					if rd.ID == l.id {
						h.mirrorPeer(l, rd)
					}
				}
			}
		case "device":
			var rd store.Device
			if json.Unmarshal(m.D, &rd) == nil && rd.ID == l.id {
				h.mirrorPeer(l, &rd)
			}
		case "metrics":
			var mm struct {
				ID string         `json:"id"`
				M  *proto.Metrics `json:"m"`
			}
			if json.Unmarshal(m.D, &mm) == nil && mm.ID == l.id && mm.M != nil {
				h.mu.Lock()
				if d := h.devices[l.id]; d != nil {
					d.LastMetrics = mm.M
					d.LastSeen = time.Now().UnixMilli()
				}
				h.mu.Unlock()
				h.broadcastMetrics(l.id, mm.M)
			}
		case "message", "agent_event", "script_run":
			var ev struct {
				ID string          `json:"id"`
				D  json.RawMessage `json:"d"`
			}
			if json.Unmarshal(m.D, &ev) == nil && ev.ID == l.id {
				h.broadcastDeviceEvent(l.id, m.T, ev.D)
			}
		}
	}
}

// mirrorPeer copies what a device says about itself into our list.
func (h *Hub) mirrorPeer(l *peerLink, rd *store.Device) {
	h.mu.Lock()
	d := h.devices[rd.ID]
	isNew := d == nil
	if isNew {
		g, _ := h.st.ListGroups()
		gid := ""
		if len(g) > 0 {
			gid = g[0].ID
		}
		d = &store.Device{ID: rd.ID, GroupID: gid, CreatedAt: time.Now().UnixMilli()}
		h.devices[rd.ID] = d
	}
	d.Name, d.Icon, d.Hostname, d.Platform, d.OS, d.Arch, d.Version = rd.Name, rd.Icon, rd.Hostname, rd.Platform, rd.OS, rd.Arch, rd.Version
	d.MACs, d.Addresses, d.Capabilities, d.Details, d.DevPrivacy = rd.MACs, rd.Addresses, rd.Capabilities, rd.Details, rd.DevPrivacy
	d.Port, d.WakeIP, d.WakePorts, d.Tags, d.Notes = rd.Port, rd.WakeIP, rd.WakePorts, rd.Tags, rd.Notes
	d.AllowControl, d.AskConsent, d.Paused, d.Sessions = rd.AllowControl, rd.AskConsent, rd.Paused, rd.Sessions
	if rd.LastMetrics != nil {
		d.LastMetrics = rd.LastMetrics
	}
	d.IsHub, d.PeerURL = false, l.base
	if l.node != "" {
		d.PeerNode = l.node
	}
	cp := *d
	h.mu.Unlock()
	if isNew {
		_ = h.st.CreateDevice(&cp)
	} else {
		_ = h.st.SaveDevice(&cp)
	}
	if rd.Status == "online" || rd.Status == "" {
		h.setOnline(rd.ID, true) // broadcasts when it changes
	}
	h.broadcastDevice(rd.ID)
}

// isPeer reports whether id is another Rouse device (no-Hub mode).
func (h *Hub) isPeer(id string) (*store.Device, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	d := h.devices[id]
	if d == nil || d.PeerURL == "" || id == h.selfID {
		return nil, false
	}
	cp := *d
	return &cp, true
}

// online: connected as an agent, or a linked peer that says it's up.
func (h *Hub) online(id string) bool {
	if h.agent(id) != nil {
		return true
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	_, linked := h.peers[id]
	d := h.devices[id]
	return linked && d != nil && d.Status == "online"
}

// GET /api/peer/hello?port=N — who are you? Also remembers the caller, so
// devices that can't list the tailnet (the Android app) still find others.
func (h *Hub) apiPeerHello(w http.ResponseWriter, r *http.Request) {
	if !h.opt.PeerMode {
		writeErr(w, errNotFound)
		return
	}
	if p := r.URL.Query().Get("port"); p != "" {
		var port int
		if _, err := fmt.Sscan(p, &port); err == nil && port > 0 && port < 65536 {
			ip := net.ParseIP(clientIP(r))
			if ip != nil && !ip.IsLoopback() {
				h.mu.Lock()
				if len(h.candidates) < 100 {
					h.candidates[baseURL(ip.String(), port)] = time.Now()
				}
				h.mu.Unlock()
			}
		}
	}
	writeJSON(w, 200, peerHello{DeviceID: h.selfID, Name: h.selfName(), Version: h.opt.Version, Peer: true})
}

// POST /api/peer/wol {macs, broadcast} — send a wake signal from this device.
func (h *Hub) apiPeerWake(w http.ResponseWriter, r *http.Request) {
	c := ctxOf(r)
	if !h.opt.PeerMode || !c.isAdmin() {
		writeErr(w, errForbidden)
		return
	}
	var in struct {
		MACs      []string `json:"macs"`
		Broadcast string   `json:"broadcast"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if len(in.MACs) == 0 || len(in.MACs) > 8 {
		writeErr(w, errf(400, "no_mac", "No network address to wake.", ""))
		return
	}
	var lastErr error
	for _, mac := range in.MACs {
		if err := wol.Send(mac, in.Broadcast); err != nil {
			lastErr = err
		}
	}
	if lastErr != nil {
		writeErr(w, errf(409, "wake_failed", lastErr.Error(), ""))
		return
	}
	h.audit(r, "", "power.wake_relay", strings.Join(in.MACs, ", "))
	writeJSON(w, 200, map[string]any{"ok": true, "by": h.selfName()})
}

// wakeViaPeers asks devices that are on to wake d, closest network first.
func (h *Hub) wakeViaPeers(d *store.Device) (string, error) {
	type cand struct {
		base, name string
		score      int
	}
	var cs []cand
	h.mu.RLock()
	self := h.devices[h.selfID]
	if self != nil && (wol.SubnetsOverlap(self.Addresses.Subnets, d.Addresses.Subnets) || len(d.Addresses.Subnets) == 0) {
		cs = append(cs, cand{"", self.Name, 20})
	}
	for id, l := range h.peers {
		p := h.devices[id]
		if id == d.ID || p == nil || p.Status != "online" || !p.Capabilities.Wake {
			continue
		}
		score := 0
		if wol.SubnetsOverlap(p.Addresses.Subnets, d.Addresses.Subnets) || (d.WakeIP != "" && wol.SameSubnet(p.Addresses.Subnets, d.WakeIP)) {
			score = 10
			if p.Addresses.Wired {
				score += 5
			}
		}
		cs = append(cs, cand{l.base, p.Name, score})
	}
	h.mu.RUnlock()
	sort.SliceStable(cs, func(i, j int) bool { return cs[i].score > cs[j].score })
	if len(cs) == 0 {
		return "", errf(409, "no_waker", "No device at home is on to send the wake signal.",
			"Waking needs one Rouse device on your home network to be on (or a router that can wake devices).")
	}
	var lastErr error
	for _, c := range cs {
		var err error
		if c.base == "" {
			for _, mac := range d.MACs {
				if e := wol.Send(mac, d.WakeIP); e != nil {
					err = e
				}
			}
		} else {
			err = h.peerDo(c.base, "POST", "/api/peer/wol", map[string]any{"macs": d.MACs, "broadcast": d.WakeIP}, nil)
		}
		if err == nil {
			return c.name, nil
		}
		lastErr = err
	}
	return "", errf(409, "wake_failed", "Couldn't send the wake signal.", fmt.Sprint(lastErr))
}

// ---- passing requests through to the device ----

// peerProxy serves /api/devices/{id}/… and /api/tunnel/{id}/… for other
// devices by passing them on. It returns false for anything it doesn't own.
func (h *Hub) peerProxy(w http.ResponseWriter, r *http.Request) bool {
	if !h.opt.PeerMode {
		return false
	}
	p := r.URL.Path
	var id, rest string
	tunnel := false
	switch {
	case strings.HasPrefix(p, "/api/devices/"):
		parts := strings.SplitN(strings.TrimPrefix(p, "/api/devices/"), "/", 2)
		id = parts[0]
		if len(parts) == 2 {
			rest = parts[1]
		}
	case strings.HasPrefix(p, "/api/tunnel/"):
		parts := strings.SplitN(strings.TrimPrefix(p, "/api/tunnel/"), "/", 2)
		id, tunnel = parts[0], true
		if len(parts) == 2 {
			rest = parts[1]
		}
	default:
		return false
	}
	d, ok := h.isPeer(id)
	if !ok {
		return false
	}
	// Handled here: reading the list entry, waking, forgetting, disconnecting.
	if !tunnel && (rest == "" && (r.Method == http.MethodGet || r.Method == http.MethodDelete) || rest == "wake" || rest == "block") {
		return false
	}
	if tunnel && (rest == "term" || rest == "desktop") {
		h.forward(w, r, d, false) // the ticket from the device authorises it
		return true
	}
	if r.Method == http.MethodOptions {
		w.WriteHeader(204)
		return true
	}
	h.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		right, err := proxyRight(r, tunnel, rest)
		if err != nil {
			writeErr(w, err)
			return
		}
		if !ctxOf(r).can(d, right) {
			writeErr(w, errForbidden)
			return
		}
		if rest == "sessions" && !h.online(d.ID) {
			writeErr(w, errOffline)
			return
		}
		h.forward(w, r, d, true)
	})(w, r)
	return true
}

func proxyRight(r *http.Request, tunnel bool, rest string) (int, error) {
	if tunnel {
		return store.RFiles, nil // only files reach here
	}
	switch {
	case r.Method == http.MethodGet:
		return store.RView, nil
	case rest == "power":
		return store.RPower, nil
	case rest == "messages":
		return store.RMessage, nil
	case rest == "sessions":
		b, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
		if err != nil {
			return 0, err
		}
		r.Body = io.NopCloser(bytes.NewReader(b))
		var in struct {
			Kind string `json:"kind"`
		}
		_ = json.Unmarshal(b, &in)
		if rt := map[string]int{"desktop": store.RControl, "terminal": store.RTerminal, "files": store.RFiles}[in.Kind]; rt != 0 {
			return rt, nil
		}
		return 0, errf(400, "bad_kind", "Unknown session type.", "")
	}
	return store.RManage, nil
}

// forward passes r to the device, signed in as this device.
func (h *Hub) forward(w http.ResponseWriter, r *http.Request, d *store.Device, auth bool) {
	target, err := url.Parse(d.PeerURL)
	if err != nil {
		writeErr(w, errOffline)
		return
	}
	tok := ""
	if auth {
		if tok, err = h.peerLogin(d.PeerURL); err != nil {
			writeErr(w, errf(502, "peer_unreachable", d.Name+" isn't answering.", "Check that it's on and connected to Tailscale."))
			return
		}
	}
	rp := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.Host = target.Host
			q := pr.Out.URL.Query()
			if q.Has("access_token") {
				q.Set("access_token", tok)
				pr.Out.URL.RawQuery = q.Encode()
			}
			if strings.HasPrefix(pr.Out.Header.Get("Authorization"), "Bearer ") || (auth && pr.Out.Header.Get("Authorization") == "") {
				pr.Out.Header.Set("Authorization", "Bearer "+tok)
			}
			pr.Out.Header.Del("Cookie")
		},
		ModifyResponse: func(res *http.Response) error {
			if res.StatusCode == 401 {
				h.ptok.set(d.PeerURL, "") // sign in again next time
				res.StatusCode = 502
			}
			if res.StatusCode == 200 && strings.HasSuffix(res.Request.URL.Path, "/sessions") && res.Request.Method == http.MethodPost {
				return rewriteTicket(res, d)
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			writeErr(w, errf(502, "peer_unreachable", d.Name+" isn't answering.", "Check that it's on and connected to Tailscale."))
		},
	}
	rp.ServeHTTP(w, r)
}

// rewriteTicket: the device says "self" (its own dashboard); from here the
// browser should go straight to the device, or through us.
func rewriteTicket(res *http.Response, d *store.Device) error {
	b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	res.Body.Close()
	if err != nil {
		return err
	}
	var m map[string]any
	if json.Unmarshal(b, &m) == nil {
		m["self"] = false
		m["direct"] = directURLs(d)
		m["tunnel"] = "/api/tunnel/" + d.ID
		b, _ = json.Marshal(m)
	}
	res.Body = io.NopCloser(bytes.NewReader(b))
	res.ContentLength = int64(len(b))
	res.Header.Set("Content-Length", fmt.Sprint(len(b)))
	return nil
}

// forgetPeer removes a device from this list only (it comes back if found).
func (h *Hub) forgetPeer(id string) {
	h.mu.Lock()
	l := h.peers[id]
	delete(h.peers, id)
	h.mu.Unlock()
	if l != nil {
		l.cancel()
	}
}

// blockPeerEverywhere tells the other devices to refuse a disconnected one.
func (h *Hub) blockPeerEverywhere(id string, blocked bool) {
	h.mu.RLock()
	var bases []string
	for pid, l := range h.peers {
		if pid != id {
			bases = append(bases, l.base)
		}
	}
	h.mu.RUnlock()
	for _, b := range bases {
		go func(b string) {
			_ = h.peerDo(b, "POST", "/api/devices/"+id+"/block", map[string]bool{"blocked": blocked}, nil)
		}(b)
	}
}

// calledByPeer: the request came from another device's Rouse, not a person
// (so we don't pass a block on again and loop).
func (h *Hub) calledByPeer(r *http.Request) bool {
	c := ctxOf(r)
	return c != nil && c.Session != nil && strings.HasPrefix(c.Session.Name, "Rouse on ")
}

// signOutFrom ends every sign-in that came from a disconnected device.
func (h *Hub) signOutFrom(d *store.Device) {
	ips := map[string]bool{}
	for _, ip := range d.Addresses.Tailscale {
		ips[ip] = true
	}
	if u, err := url.Parse(d.PeerURL); err == nil {
		ips[u.Hostname()] = true
	}
	us, _ := h.st.ListUsers()
	for _, u := range us {
		ss, _ := h.st.ListSessions(u.ID)
		for _, se := range ss {
			if ips[se.IP] {
				_ = h.st.DeleteSession(se.ID)
				sid := se.ID
				h.broadcastTo(func(l *liveConn) bool { return l.sessionID == sid }, "signed_out", nil)
				h.closeLives(func(l *liveConn) bool { return l.sessionID == sid })
			}
		}
	}
}

// POST /api/peer/exec {shell, body, timeout, user} — run a script on this
// device for another device's "Run on many devices".
func (h *Hub) apiPeerExec(w http.ResponseWriter, r *http.Request) {
	c := ctxOf(r)
	h.mu.RLock()
	self := h.devices[h.selfID]
	var cp store.Device
	if self != nil {
		cp = *self
	}
	h.mu.RUnlock()
	if !h.opt.PeerMode || self == nil || !c.can(&cp, store.RScripts) {
		writeErr(w, errForbidden)
		return
	}
	var in struct {
		Shell   string `json:"shell"`
		Body    string `json:"body"`
		Timeout int    `json:"timeout"`
		User    string `json:"user"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if in.Timeout <= 0 || in.Timeout > 1800 {
		in.Timeout = 300
	}
	a := h.agent(h.selfID)
	if a == nil {
		writeErr(w, errOffline)
		return
	}
	h.audit(r, h.selfID, "script.run", trunc(strings.SplitN(strings.TrimSpace(in.Body), "\n", 2)[0], 60))
	res, err := a.call(proto.Command{Action: "exec", Shell: in.Shell, Script: in.Body, Timeout: in.Timeout, User: in.User}, time.Duration(in.Timeout+45)*time.Second)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"output": res.Output, "code": res.Code, "error": res.Error})
}

// peerExec runs a script on another device and waits for it.
func (h *Hub) peerExec(d *store.Device, shell, body string, timeout int, user string) (string, int, string, error) {
	var out struct {
		Output string `json:"output"`
		Code   int    `json:"code"`
		Error  string `json:"error"`
	}
	cl := &http.Client{Timeout: time.Duration(timeout+60) * time.Second}
	err := h.peerDoWith(cl, d.PeerURL, "POST", "/api/peer/exec", map[string]any{"shell": shell, "body": body, "timeout": timeout, "user": user}, &out)
	return out.Output, out.Code, out.Error, err
}

// alertsAbout: with no Hub every device sees every other one, so only one
// of them (the online device with the smallest id) alerts about others.
// Each device always alerts about itself.
func (h *Hub) alertsAbout(id string) bool {
	if !h.opt.PeerMode || id == h.selfID {
		return true
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	if d := h.devices[id]; d == nil || d.PeerURL == "" {
		return true
	}
	for pid := range h.peers {
		if p := h.devices[pid]; p != nil && p.Status == "online" && pid < h.selfID {
			return false
		}
	}
	return true
}
