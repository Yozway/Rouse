package hub

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yozway/rouse/internal/proto"
	"github.com/yozway/rouse/internal/store"
)

// liveConn is one dashboard tab's live-update socket.
type liveConn struct {
	h         *Hub
	c         *websocket.Conn
	out       chan []byte
	mu        sync.Mutex
	ctx       *reqCtx
	sessionID string
	userID    string
	watch     map[string]bool
	done      chan struct{}
	once      sync.Once
}

func (l *liveConn) watching(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.watch[id]
}

func (l *liveConn) rights(groupID string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.ctx.Rights[groupID]
}

func (l *liveConn) push(t string, v any) {
	b, _ := json.Marshal(map[string]any{"t": t, "d": v})
	select {
	case l.out <- b:
	default: // slow client: drop; it resyncs on reconnect
	}
}

func (l *liveConn) close() {
	l.once.Do(func() {
		close(l.done)
		l.c.Close()
	})
}

// GET /api/live — first message must be {"t":"auth","token":"..."}.
func (h *Hub) handleLive(w http.ResponseWriter, r *http.Request) {
	c, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c.SetReadLimit(64 << 10)
	c.SetReadDeadline(time.Now().Add(10 * time.Second))
	var auth struct {
		T     string `json:"t"`
		Token string `json:"token"`
	}
	if err := c.ReadJSON(&auth); err != nil || auth.T != "auth" {
		c.Close()
		return
	}
	ctx, err := h.authenticate(auth.Token, clientIP(r))
	if err != nil {
		c.WriteJSON(map[string]any{"t": "signed_out"})
		c.Close()
		return
	}
	l := &liveConn{h: h, c: c, out: make(chan []byte, 256), ctx: ctx, sessionID: ctx.Session.ID, userID: ctx.User.ID, watch: map[string]bool{}, done: make(chan struct{})}
	h.mu.Lock()
	h.lives[l] = struct{}{}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.lives, l)
		watched := make([]string, 0)
		l.mu.Lock()
		for id := range l.watch {
			watched = append(watched, id)
		}
		l.mu.Unlock()
		h.mu.Unlock()
		for _, id := range watched {
			h.updateWatch(id)
		}
		l.close()
	}()
	// writer
	go func() {
		ping := time.NewTicker(25 * time.Second)
		defer ping.Stop()
		for {
			select {
			case <-l.done:
				return
			case b := <-l.out:
				c.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if c.WriteMessage(websocket.TextMessage, b) != nil {
					l.close()
					return
				}
			case <-ping.C:
				c.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if c.WriteMessage(websocket.PingMessage, nil) != nil {
					l.close()
					return
				}
			}
		}
	}()
	l.push("hello", map[string]any{"devices": h.visibleDevices(ctx), "user": ctx.User})
	for {
		c.SetReadDeadline(time.Now().Add(90 * time.Second))
		c.SetPongHandler(func(string) error { c.SetReadDeadline(time.Now().Add(90 * time.Second)); return nil })
		var m struct {
			T   string   `json:"t"`
			IDs []string `json:"ids"`
		}
		if err := c.ReadJSON(&m); err != nil {
			return
		}
		switch m.T {
		case "watch":
			l.mu.Lock()
			old := l.watch
			l.watch = map[string]bool{}
			for _, id := range m.IDs {
				l.watch[id] = true
			}
			l.mu.Unlock()
			changed := map[string]bool{}
			for id := range old {
				changed[id] = true
			}
			for _, id := range m.IDs {
				changed[id] = true
			}
			for id := range changed {
				h.updateWatch(id)
			}
		case "ping":
			l.push("pong", nil)
		}
	}
}

// deviceView is a device as one user sees it.
func deviceView(d *store.Device, rights int) *store.Device {
	cp := *d
	cp.Rights = rights
	if rights&store.RManage == 0 {
		cp.Notes = ""
		if rights&store.RView == 0 {
			return nil
		}
	}
	return &cp
}

func (h *Hub) visibleDevices(c *reqCtx) []*store.Device {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := []*store.Device{}
	for _, d := range h.devices {
		if r := c.Rights[d.GroupID]; r&store.RView != 0 {
			out = append(out, deviceView(d, r))
		}
	}
	sortDevices(out)
	return out
}

func (h *Hub) liveList() []*liveConn {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]*liveConn, 0, len(h.lives))
	for l := range h.lives {
		out = append(out, l)
	}
	return out
}

func (h *Hub) broadcastDevice(id string) {
	h.mu.RLock()
	d := h.devices[id]
	var cp store.Device
	if d != nil {
		cp = *d
	}
	h.mu.RUnlock()
	for _, l := range h.liveList() {
		if d == nil {
			l.push("device_removed", map[string]string{"id": id})
			continue
		}
		if r := l.rights(cp.GroupID); r&store.RView != 0 {
			l.push("device", deviceView(&cp, r))
		} else {
			l.push("device_removed", map[string]string{"id": id})
		}
	}
}

func (h *Hub) broadcastMetrics(id string, m *proto.Metrics) {
	h.mu.RLock()
	d := h.devices[id]
	g := ""
	if d != nil {
		g = d.GroupID
	}
	h.mu.RUnlock()
	for _, l := range h.liveList() {
		if l.rights(g)&store.RView != 0 {
			l.push("metrics", map[string]any{"id": id, "m": m})
		}
	}
}

// broadcastDeviceEvent sends an event to everyone who can see the device.
func (h *Hub) broadcastDeviceEvent(id, t string, v any) {
	h.mu.RLock()
	d := h.devices[id]
	g := ""
	if d != nil {
		g = d.GroupID
	}
	h.mu.RUnlock()
	for _, l := range h.liveList() {
		if l.rights(g)&store.RView != 0 {
			l.push(t, map[string]any{"id": id, "d": v})
		}
	}
}

func (h *Hub) broadcastActivity(a *store.Activity) {
	for _, l := range h.liveList() {
		if a.DeviceID != "" {
			h.mu.RLock()
			d := h.devices[a.DeviceID]
			h.mu.RUnlock()
			if d != nil && l.rights(d.GroupID)&store.RView == 0 {
				continue
			}
		}
		l.push("activity", a)
	}
}

func (h *Hub) broadcastAll(t string, v any) {
	for _, l := range h.liveList() {
		l.push(t, v)
	}
}

func (h *Hub) broadcastTo(match func(*liveConn) bool, t string, v any) {
	for _, l := range h.liveList() {
		if match(l) {
			l.push(t, v)
		}
	}
}

func (h *Hub) closeLives(match func(*liveConn) bool) {
	for _, l := range h.liveList() {
		if match(l) {
			go func(l *liveConn) {
				time.Sleep(300 * time.Millisecond) // let signed_out go out
				l.close()
			}(l)
		}
	}
}

// refreshUserLives reloads rights for a user's open dashboards.
func (h *Hub) refreshUserLives(uid string) {
	u, err := h.st.UserByID(uid)
	if err != nil {
		return
	}
	rights := h.st.RightsFor(u)
	for _, l := range h.liveList() {
		if l.userID == uid {
			l.mu.Lock()
			l.ctx = &reqCtx{User: u, Session: l.ctx.Session, Rights: rights, IP: l.ctx.IP}
			l.mu.Unlock()
			l.push("hello", map[string]any{"devices": h.visibleDevices(l.ctx), "user": u})
		}
	}
}
