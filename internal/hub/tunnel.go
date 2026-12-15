package hub

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yozway/rouse/internal/agent"
	"github.com/yozway/rouse/internal/proto"
	"github.com/yozway/rouse/internal/secure"
)

// When the browser can't reach an agent directly, the Hub relays: it asks
// the agent (over its control socket) to dial back, then pipes both sides.

type tunnelEnd struct {
	c *websocket.Conn
}

// openTunnel asks device id to dial back for path; returns the agent socket.
func (h *Hub) openTunnel(id, path, method string) (*websocket.Conn, error) {
	a := h.agent(id)
	if a == nil {
		return nil, errOffline
	}
	tid := secure.RandomToken(16)
	ch := make(chan tunnelEnd, 1)
	h.mu.Lock()
	h.tunnels[tid] = ch
	h.mu.Unlock()
	defer func() { h.mu.Lock(); delete(h.tunnels, tid); h.mu.Unlock() }()
	if err := a.send("tunnel", "", proto.TunnelOpen{TunnelID: tid, Path: path, Method: method}); err != nil {
		return nil, errOffline
	}
	select {
	case te := <-ch:
		return te.c, nil
	case <-time.After(10 * time.Second):
		return nil, errf(504, "tunnel_timeout", "The device didn't answer through the Hub.", "Check that the device is online and try again.")
	}
}

// GET /api/agent/tunnel?id=&dev=&sig= — agent dials back.
func (h *Hub) handleAgentTunnel(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	tid, dev, sig := q.Get("id"), q.Get("dev"), q.Get("sig")
	h.mu.RLock()
	ch := h.tunnels[tid]
	d := h.devices[dev]
	h.mu.RUnlock()
	if ch == nil || d == nil {
		http.Error(w, "unknown tunnel", 404)
		return
	}
	pub, err := secure.ParsePub(d.PubKey)
	if err != nil || !secure.Verify(pub, []byte("tunnel:"+dev+":"+tid), sig) {
		http.Error(w, "bad signature", 403)
		return
	}
	c, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c.SetReadLimit(32 << 20)
	select {
	case ch <- tunnelEnd{c: c}:
	default:
		c.Close()
	}
}

// verifyOwnTicket checks a ticket we issued (before relaying anything).
func (h *Hub) verifyOwnTicket(tok, dev, kind string) bool {
	var t proto.Ticket
	if secure.VerifyJSON(h.key.Pub, tok, &t) != nil {
		return false
	}
	return t.DeviceID == dev && t.Kind == kind && time.Now().UnixMilli() < t.Exp
}

// GET /api/tunnel/{id}/term|desktop?ticket=... — browser WebSocket relay.
func (h *Hub) handleTunnelWS(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		ticket := r.URL.Query().Get("ticket")
		if !h.verifyOwnTicket(ticket, id, map[string]string{"term": "terminal", "desktop": "desktop"}[kind]) {
			http.Error(w, "This link has expired. Go back and try again.", 403)
			return
		}
		path := "/api/agent/" + kind + "?" + r.URL.RawQuery
		bc, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		bc.SetReadLimit(4 << 20)
		// Local agent on the hub itself: serve in-process (no dial-back).
		if self := h.localAgent; self != nil && id == h.selfID {
			conn := agent.WrapWS(bc)
			if kind == "term" {
				self.ServeTerm(conn, ticket, r.URL.Query().Get("shell"))
			} else {
				self.ServeDesktop(conn, ticket)
			}
			return
		}
		if h.fake != nil {
			if fd := h.fake.get(id); fd != nil {
				fd.serve(kind, agent.WrapWS(bc), ticket)
				return
			}
		}
		ac, err := h.openTunnel(id, path, "")
		if err != nil {
			b, _ := json.Marshal(map[string]string{"t": "error", "message": err.Error()})
			bc.WriteMessage(websocket.TextMessage, b)
			bc.Close()
			return
		}
		relay(bc, ac)
	}
}

func relay(a, b *websocket.Conn) {
	done := make(chan struct{}, 2)
	cp := func(dst, src *websocket.Conn) {
		for {
			t, data, err := src.ReadMessage()
			if err != nil {
				break
			}
			dst.SetWriteDeadline(time.Now().Add(20 * time.Second))
			if err := dst.WriteMessage(t, data); err != nil {
				break
			}
		}
		done <- struct{}{}
	}
	go cp(a, b)
	go cp(b, a)
	<-done
	a.Close()
	b.Close()
}

// ANY /api/tunnel/{id}/files/... — HTTP relay for the files API.
func (h *Hub) handleTunnelFiles(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rest := strings.TrimPrefix(r.URL.Path, "/api/tunnel/"+id+"/files")
	q := r.URL.Query()
	q.Del("access_token")
	path := "/api/agent/files" + rest
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	if self := h.localAgent; self != nil && id == h.selfID {
		r2 := r.Clone(r.Context())
		r2.URL, _ = url.Parse(path)
		r2.RequestURI = path
		http.StripPrefix("/api/agent/files", self.FilesHandler()).ServeHTTP(w, r2)
		return
	}
	if h.fake != nil {
		if fd := h.fake.get(id); fd != nil {
			r2 := r.Clone(r.Context())
			r2.URL, _ = url.Parse(path)
			http.StripPrefix("/api/agent/files", fd.files()).ServeHTTP(w, r2)
			return
		}
	}
	ac, err := h.openTunnel(id, path, r.Method)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer ac.Close()
	hdr := relayHeaders(r)
	if err := ac.WriteJSON(map[string]any{"headers": hdr}); err != nil {
		writeErr(w, errOffline)
		return
	}
	go func() {
		buf := make([]byte, 256<<10)
		for {
			n, err := r.Body.Read(buf)
			if n > 0 {
				if ac.WriteMessage(websocket.BinaryMessage, buf[:n]) != nil {
					return
				}
			}
			if err != nil {
				ac.WriteMessage(websocket.TextMessage, []byte(`{"t":"eof"}`))
				return
			}
		}
	}()
	var head struct {
		Status  int               `json:"status"`
		Headers map[string]string `json:"headers"`
	}
	if err := ac.ReadJSON(&head); err != nil {
		writeErr(w, errOffline)
		return
	}
	for k, v := range head.Headers {
		w.Header().Set(k, v)
	}
	w.WriteHeader(head.Status)
	fl, _ := w.(http.Flusher)
	for {
		t, data, err := ac.ReadMessage()
		if err != nil || t == websocket.TextMessage {
			return
		}
		if _, err := w.Write(data); err != nil {
			return
		}
		if fl != nil {
			fl.Flush()
		}
	}
}

// relayHeaders picks the request headers the device needs. Only the agent's
// own files-session token may travel to the device, never the caller's Hub
// sign-in (Bearer) token: a device must not be able to act as the user.
func relayHeaders(r *http.Request) map[string]string {
	hdr := map[string]string{}
	for _, k := range []string{"Authorization", "Content-Type", "Upload-Offset", "Upload-Length", "Range"} {
		if v := r.Header.Get(k); v != "" {
			hdr[k] = v
		}
	}
	if !strings.HasPrefix(hdr["Authorization"], "Session ") {
		delete(hdr, "Authorization")
	}
	return hdr
}

var _ = io.EOF
