package hub

import (
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yozway/rouse/internal/proto"
	"github.com/yozway/rouse/internal/secure"
	"github.com/yozway/rouse/internal/store"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize: 32 << 10, WriteBufferSize: 64 << 10,
	CheckOrigin: func(*http.Request) bool { return true }, // agents and tickets authenticate themselves
}

// agentConn is one connected agent.
type agentConn struct {
	h       *Hub
	id      string
	c       *websocket.Conn
	wmu     sync.Mutex
	pmu     sync.Mutex
	pending map[string]chan proto.Result
	closed  chan struct{}
	fake    *fakeDevice // dev mode
}

func (a *agentConn) send(t, id string, v any) error {
	if a.fake != nil {
		return a.fake.receive(t, id, v)
	}
	b, _ := json.Marshal(v)
	a.wmu.Lock()
	defer a.wmu.Unlock()
	a.c.SetWriteDeadline(time.Now().Add(15 * time.Second))
	return a.c.WriteJSON(proto.Envelope{T: t, ID: id, Data: b})
}

// call sends a command and waits for the result.
func (a *agentConn) call(cmd proto.Command, timeout time.Duration) (proto.Result, error) {
	id := secure.RandomID()
	ch := make(chan proto.Result, 1)
	a.pmu.Lock()
	a.pending[id] = ch
	a.pmu.Unlock()
	defer func() { a.pmu.Lock(); delete(a.pending, id); a.pmu.Unlock() }()
	if err := a.send("cmd", id, cmd); err != nil {
		return proto.Result{}, errOffline
	}
	select {
	case r := <-ch:
		return r, nil
	case <-time.After(timeout):
		return proto.Result{}, errf(504, "timeout", "The device didn't answer in time.", "It may be busy or its connection is slow. Try again.")
	case <-a.closed:
		return proto.Result{}, errOffline
	}
}

func (h *Hub) agent(id string) *agentConn {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.agents[id]
}

// GET /api/agent/ws — agents connect here.
func (h *Hub) handleAgentWS(w http.ResponseWriter, r *http.Request) {
	c, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c.SetReadLimit(4 << 20)
	defer c.Close()
	nonce := secure.RandomToken(24)
	c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	// The hub proves its identity by signing "hub:<deviceId>:<nonce>" (the
	// agent names itself in the URL); the agent then signs the same nonce.
	dev := r.URL.Query().Get("dev")
	sig := h.key.Sign([]byte("hub:" + dev + ":" + nonce))
	if err := c.WriteJSON(map[string]string{"t": "challenge", "nonce": nonce, "hubKey": h.PubKey(), "sig": sig}); err != nil {
		return
	}
	c.SetReadDeadline(time.Now().Add(20 * time.Second))
	var env proto.Envelope
	if err := c.ReadJSON(&env); err != nil || env.T != "hello" {
		return
	}
	var hello proto.Hello
	if json.Unmarshal(env.Data, &hello) != nil || hello.DeviceID != dev {
		return
	}
	h.mu.RLock()
	d := h.devices[hello.DeviceID]
	h.mu.RUnlock()
	if d == nil {
		c.WriteJSON(proto.Envelope{T: "unknown"})
		return
	}
	pub, err := secure.ParsePub(d.PubKey)
	if err != nil || !secure.Verify(pub, []byte("agent:"+hello.DeviceID+":"+nonce), hello.Sig) {
		c.WriteJSON(proto.Envelope{T: "denied"})
		return
	}
	if d.Blocked {
		c.WriteJSON(proto.Envelope{T: "blocked"})
		return
	}
	ac := &agentConn{h: h, id: d.ID, c: c, pending: map[string]chan proto.Result{}, closed: make(chan struct{})}
	h.mu.Lock()
	if old := h.agents[d.ID]; old != nil {
		old.c.Close()
	}
	h.agents[d.ID] = ac
	h.mu.Unlock()
	h.applyHello(d.ID, &hello)
	c.WriteJSON(proto.Envelope{T: "welcome", Data: mustJSON(map[string]any{"policy": h.policyFor(d.ID), "hubUrls": h.HubURLs()})})
	h.setOnline(d.ID, true)
	h.updateWatch(d.ID)

	defer func() {
		close(ac.closed)
		h.mu.Lock()
		if h.agents[d.ID] == ac {
			delete(h.agents, d.ID)
		}
		h.mu.Unlock()
		if h.agent(d.ID) == nil {
			h.setOnline(d.ID, false)
		}
	}()
	go func() { // keepalive
		t := time.NewTicker(20 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ac.closed:
				return
			case <-t.C:
				if ac.send("ping", "", nil) != nil {
					c.Close()
					return
				}
			}
		}
	}()
	for {
		c.SetReadDeadline(time.Now().Add(70 * time.Second))
		var env proto.Envelope
		if err := c.ReadJSON(&env); err != nil {
			return
		}
		h.agentMessage(ac, env)
	}
}

func (h *Hub) agentMessage(ac *agentConn, env proto.Envelope) {
	switch env.T {
	case "metrics":
		var m proto.Metrics
		if json.Unmarshal(env.Data, &m) == nil {
			h.ingestMetrics(ac.id, &m)
		}
	case "details":
		var d proto.Details
		if json.Unmarshal(env.Data, &d) == nil {
			h.mu.Lock()
			if dev := h.devices[ac.id]; dev != nil {
				dev.Details = d
				_ = h.st.SaveDevice(dev)
			}
			h.mu.Unlock()
			h.broadcastDevice(ac.id)
		}
	case "update":
		var hello proto.Hello
		if json.Unmarshal(env.Data, &hello) == nil {
			hello.DeviceID = ac.id
			h.applyHello(ac.id, &hello)
		}
	case "result":
		var r proto.Result
		if json.Unmarshal(env.Data, &r) == nil {
			ac.pmu.Lock()
			ch := ac.pending[env.ID]
			ac.pmu.Unlock()
			if ch != nil {
				ch <- r
			}
		}
	case "event":
		var e proto.Event
		if json.Unmarshal(env.Data, &e) == nil {
			h.agentEvent(ac.id, &e)
		}
	case "chat":
		var m struct{ Text string }
		if json.Unmarshal(env.Data, &m) == nil && m.Text != "" {
			msg := &store.Message{DeviceID: ac.id, FromDevice: true, Text: trunc(m.Text, 4000)}
			h.st.AddMessage(msg)
			h.broadcastDeviceEvent(ac.id, "message", msg)
		}
	}
}

func (h *Hub) applyHello(id string, hello *proto.Hello) {
	h.mu.Lock()
	d := h.devices[id]
	if d == nil {
		h.mu.Unlock()
		return
	}
	d.Hostname, d.Platform, d.OS, d.Arch, d.Version = hello.Hostname, hello.Platform, hello.OS, hello.Arch, hello.Version
	d.Capabilities = hello.Capabilities
	d.Addresses = hello.Addresses
	if len(hello.MACs) > 0 {
		d.MACs = mergeMACs(d.MACs, hello.MACs)
	}
	if hello.Port > 0 {
		d.Port = hello.Port
	}
	d.DevPrivacy = hello.Privacy
	if hello.IsHub {
		d.IsHub = true
	}
	d.LastSeen = time.Now().UnixMilli()
	_ = h.st.SaveDevice(d)
	h.mu.Unlock()
	h.broadcastDevice(id)
}

func mergeMACs(old, add []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range append(add, old...) {
		if !seen[m] && m != "" {
			seen[m] = true
			out = append(out, m)
		}
		if len(out) >= 4 {
			break
		}
	}
	return out
}

func (h *Hub) ingestMetrics(id string, m *proto.Metrics) {
	if m.TS == 0 || m.TS > time.Now().Add(time.Minute).UnixMilli() {
		m.TS = time.Now().UnixMilli()
	}
	h.mu.Lock()
	d := h.devices[id]
	if d != nil {
		d.LastMetrics = m
		d.LastSeen = time.Now().UnixMilli()
	}
	h.mu.Unlock()
	if d == nil {
		return
	}
	h.st.SaveLastMetrics(id, m)
	h.st.AddRawMetrics(id, m)
	h.broadcastMetrics(id, m)
	h.alerts.onMetrics(id, m)
}

func (h *Hub) agentEvent(id string, e *proto.Event) {
	switch e.Kind {
	case "session_started", "session_ended":
		h.mu.Lock()
		if d := h.devices[id]; d != nil {
			if e.Kind == "session_started" {
				d.Sessions++
			} else if d.Sessions > 0 {
				d.Sessions--
			}
		}
		h.mu.Unlock()
		h.broadcastDevice(id)
		if e.Kind == "session_started" {
			h.alerts.onEvent(id, "session", e.User+" started "+sessLabel(e.SessKind))
		}
	case "consent_denied":
		h.systemAudit(id, "session.denied", e.User+" was denied "+sessLabel(e.SessKind)+" by the person at the device")
	case "error":
		h.systemAudit(id, "device.error", e.Detail)
	case "auto_update":
		h.systemAudit(id, "device.update", "Updating itself to "+e.Detail+" (automatic update)")
	}
	h.broadcastDeviceEvent(id, "agent_event", e)
}

func sessLabel(k string) string {
	switch k {
	case "desktop":
		return "remote control"
	case "terminal":
		return "a terminal"
	case "files":
		return "file access"
	}
	return k
}

// systemAudit logs an action not caused by an HTTP request.
func (h *Hub) systemAudit(deviceID, action, detail string) {
	a := &store.Activity{DeviceID: deviceID, Action: action, Detail: detail, UserName: "Rouse"}
	h.mu.RLock()
	if d := h.devices[deviceID]; d != nil {
		a.DeviceName = d.Name
	}
	h.mu.RUnlock()
	h.st.AddActivity(a)
	h.broadcastActivity(a)
}

// setOnline updates status, power timeline and alerts.
func (h *Hub) setOnline(id string, online bool) {
	h.mu.Lock()
	d := h.devices[id]
	if d == nil {
		h.mu.Unlock()
		return
	}
	prev := d.Status
	if online {
		d.Status = "online"
		d.LastSeen = time.Now().UnixMilli()
	} else {
		d.Sessions = 0
		if ws := h.wakes[id]; ws != nil && time.Since(ws.started) < wakeTimeout {
			d.Status = "waking"
		} else if d.Status == "asleep-pending" || d.Status == "asleep" {
			d.Status = "asleep"
		} else {
			d.Status = "offline"
		}
	}
	status := d.Status
	h.mu.Unlock()
	if online {
		h.finishWake(id, true)
	}
	if prev != status {
		st := status
		if st == "waking" {
			st = "offline"
		}
		h.st.AddPowerEvent(id, st)
		h.broadcastDevice(id)
		if h.alertsAbout(id) {
			h.alerts.onStatus(id, status)
		}
	}
}

// policyFor is pushed to an agent.
func (h *Hub) policyFor(id string) proto.Policy {
	h.mu.RLock()
	defer h.mu.RUnlock()
	d := h.devices[id]
	if d == nil {
		return proto.Policy{}
	}
	return proto.Policy{AllowControl: d.AllowControl, AskConsent: d.AskConsent, Paused: d.Paused, Name: d.Name}
}

func (h *Hub) pushPolicy(id string) {
	if a := h.agent(id); a != nil {
		a.send("policy", "", h.policyFor(id))
	}
}

// updateWatch tells an agent how often to send metrics (2 s when someone is looking).
func (h *Hub) updateWatch(id string) {
	a := h.agent(id)
	if a == nil {
		return
	}
	iv := 30000
	h.mu.RLock()
	for l := range h.lives {
		if l.watching(id) {
			iv = 2000
			break
		}
	}
	h.mu.RUnlock()
	a.send("watch", "", proto.Watch{IntervalMS: iv})
}

var errNoAgent = errors.New("offline")
