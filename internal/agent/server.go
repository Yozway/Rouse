package agent

import (
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yozway/rouse/internal/desktop"
	"github.com/yozway/rouse/internal/files"
	"github.com/yozway/rouse/internal/proto"
	"github.com/yozway/rouse/internal/secure"
	"github.com/yozway/rouse/internal/term"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize: 32 << 10, WriteBufferSize: 256 << 10,
	// Tickets authorise these sockets, not cookies, so any origin is fine.
	CheckOrigin: func(*http.Request) bool { return true },
}

// wsConn adapts a gorilla WebSocket to desktop.Conn.
type wsConn struct {
	c   *websocket.Conn
	wmu sync.Mutex
}

func WrapWS(c *websocket.Conn) desktop.Conn { return &wsConn{c: c} }

func (w *wsConn) ReadMessage() (bool, []byte, error) {
	t, b, err := w.c.ReadMessage()
	return t == websocket.BinaryMessage, b, err
}

func (w *wsConn) WriteMessage(bin bool, b []byte) error {
	w.wmu.Lock()
	defer w.wmu.Unlock()
	t := websocket.TextMessage
	if bin {
		t = websocket.BinaryMessage
	}
	w.c.SetWriteDeadline(time.Now().Add(20 * time.Second))
	return w.c.WriteMessage(t, b)
}

func (w *wsConn) Close() error { return w.c.Close() }

type fileSession struct {
	sid     string
	user    string
	ro      bool
	expires time.Time
	session string
}

func cors(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Upload-Offset, Upload-Length")
	h.Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	h.Set("Access-Control-Expose-Headers", "Content-Disposition, Content-Length")
	h.Set("Access-Control-Max-Age", "600")
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]proto.Error{"error": {Code: "agent", Message: msg}})
}

// LocalOnly rejects requests that arrived on a public interface or came from
// a public address (e.g. a router port-forward). It fails closed.
func LocalOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !requestIsLocal(r) {
			http.Error(w, "Rouse only answers on private networks and Tailscale.", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func requestIsLocal(r *http.Request) bool {
	la, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if !ok {
		return false
	}
	ta, ok := la.(*net.TCPAddr)
	if !ok || !IsAllowedLocal(ta.IP) {
		return false
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && IsAllowedLocal(ip)
}

// Register mounts the agent endpoints under /api/agent/ on mux.
func (a *Agent) Register(mux *http.ServeMux) {
	mux.HandleFunc("/api/agent/hello", func(w http.ResponseWriter, r *http.Request) {
		cors(w)
		writeJSON(w, 200, map[string]any{"deviceId": a.Cfg.DeviceID, "version": a.Version})
	})
	mux.HandleFunc("/api/agent/term", func(w http.ResponseWriter, r *http.Request) {
		c, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		a.ServeTerm(WrapWS(c), r.URL.Query().Get("ticket"), r.URL.Query().Get("shell"))
	})
	mux.HandleFunc("/api/agent/desktop", func(w http.ResponseWriter, r *http.Request) {
		c, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		a.ServeDesktop(WrapWS(c), r.URL.Query().Get("ticket"))
	})
	mux.Handle("/api/agent/files/", http.StripPrefix("/api/agent/files", a.FilesHandler()))
}

func sendErr(c desktop.Conn, msg string) {
	b, _ := json.Marshal(map[string]string{"t": "error", "message": msg})
	c.WriteMessage(false, b)
	time.Sleep(100 * time.Millisecond)
	c.Close()
}

// ServeTerm runs a terminal over c (direct WS or tunnel).
func (a *Agent) ServeTerm(c desktop.Conn, ticket, shell string) {
	t, err := a.verifyTicket(ticket, "terminal")
	if err != nil {
		sendErr(c, err.Error())
		return
	}
	if err := a.consent(t, "terminal"); err != nil {
		sendErr(c, err.Error())
		return
	}
	// First control message carries the size.
	cols, rows := 80, 24
	if _, data, err := c.ReadMessage(); err == nil {
		var m struct {
			T    string `json:"t"`
			Cols int    `json:"cols"`
			Rows int    `json:"rows"`
		}
		if json.Unmarshal(data, &m) == nil && m.T == "resize" {
			cols, rows = m.Cols, m.Rows
		}
	}
	sess, err := term.Start(shell, cols, rows, a.Cfg.TermUser)
	if err != nil {
		sendErr(c, "Couldn't start a terminal: "+err.Error())
		return
	}
	var once sync.Once
	stop := func() { once.Do(func() { sess.Close(); c.Close() }) }
	id := a.addSession("terminal", t.UserName, t.SessionID, stop)
	defer a.endSession(id)
	go func() {
		buf := make([]byte, 32<<10)
		for {
			n, err := sess.Read(buf)
			if n > 0 {
				out := make([]byte, n)
				copy(out, buf[:n])
				if c.WriteMessage(true, out) != nil {
					break
				}
			}
			if err != nil {
				break
			}
		}
		code := sess.Wait()
		b, _ := json.Marshal(map[string]any{"t": "exit", "code": code})
		c.WriteMessage(false, b)
		stop()
	}()
	for {
		bin, data, err := c.ReadMessage()
		if err != nil {
			break
		}
		if bin {
			if _, err := sess.Write(data); err != nil {
				break
			}
			continue
		}
		var m struct {
			T    string `json:"t"`
			Cols int    `json:"cols"`
			Rows int    `json:"rows"`
			D    string `json:"d"`
		}
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		switch m.T {
		case "resize":
			if m.Cols > 0 && m.Rows > 0 && m.Cols < 1000 && m.Rows < 1000 {
				sess.Resize(m.Cols, m.Rows)
			}
		case "input":
			sess.Write([]byte(m.D))
		}
	}
	stop()
}

// ServeDesktop runs remote desktop over c.
func (a *Agent) ServeDesktop(c desktop.Conn, ticket string) {
	t, err := a.verifyTicket(ticket, "desktop")
	if err != nil {
		sendErr(c, err.Error())
		return
	}
	kind := "desktop"
	if t.ReadOnly {
		kind = "desktop-view"
	}
	if ok, note := a.desktopUI().DesktopAvailable(); !ok {
		sendErr(c, note)
		return
	}
	if err := a.consent(t, kind); err != nil {
		sendErr(c, err.Error())
		return
	}
	var once sync.Once
	stop := func() { once.Do(func() { c.Close() }) }
	id := a.addSession("desktop", t.UserName, t.SessionID, stop)
	defer a.endSession(id)
	_ = a.desktopUI().Desktop(c, desktop.Options{ReadOnly: t.ReadOnly})
	stop()
}

// FilesHandler serves file operations. A ticket is exchanged once for a
// session token (files make many requests); revocation clears the token.
func (a *Agent) FilesHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cors(w)
		if r.Method == http.MethodOptions {
			w.WriteHeader(204)
			return
		}
		if r.URL.Path == "/session" && r.Method == http.MethodPost {
			var body struct {
				Ticket string `json:"ticket"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			t, err := a.verifyTicket(body.Ticket, "files")
			if err != nil {
				writeErr(w, 403, err.Error())
				return
			}
			if err := a.consent(t, "files"); err != nil {
				writeErr(w, 403, err.Error())
				return
			}
			tok := secure.RandomToken(24)
			fs := &fileSession{sid: t.SessionID, user: t.UserName, ro: t.ReadOnly, expires: time.Now().Add(30 * time.Minute)}
			fs.session = a.addSession("files", t.UserName, t.SessionID, func() {
				a.mu.Lock()
				delete(a.fileTok, tok)
				a.mu.Unlock()
			})
			a.mu.Lock()
			a.fileTok[tok] = fs
			a.mu.Unlock()
			writeJSON(w, 200, map[string]any{"token": tok, "readOnly": t.ReadOnly})
			return
		}
		auth := r.Header.Get("Authorization")
		tok := strings.TrimPrefix(auth, "Session ")
		if tok == "" || tok == auth {
			tok = r.URL.Query().Get("session") // downloads via <a href>
		}
		a.mu.Lock()
		fs := a.fileTok[tok]
		if fs != nil && time.Now().After(fs.expires) {
			delete(a.fileTok, tok)
			fs = nil
		}
		if fs != nil {
			fs.expires = time.Now().Add(30 * time.Minute)
		}
		a.mu.Unlock()
		if fs == nil {
			writeErr(w, 401, "This files session ended. Open Files again.")
			return
		}
		eff := a.Privacy()
		if eff.Paused || !eff.AllowControl {
			writeErr(w, 403, "Remote access is turned off on this device.")
			return
		}
		if r.URL.Path == "/end" {
			a.mu.Lock()
			delete(a.fileTok, tok)
			a.mu.Unlock()
			a.endSession(fs.session)
			writeJSON(w, 200, map[string]bool{"ok": true})
			return
		}
		sb := &files.Sandbox{Roots: a.fileRoots(), Home: a.pasteHome}
		sb.Handler(fs.ro).ServeHTTP(w, r)
	})
}

func (a *Agent) fileRoots() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.Cfg.FileRoots) > 0 {
		return a.Cfg.FileRoots
	}
	return defaultFileRoots(a.Cfg.TermUser)
}
