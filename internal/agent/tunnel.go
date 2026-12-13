package agent

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"

	"github.com/gorilla/websocket"
	"github.com/yozway/rouse/internal/proto"
)

// serveTunnel dials back to the Hub and serves one session through it. This
// is the fallback when the browser can't reach the agent directly.
func (a *Agent) serveTunnel(t proto.TunnelOpen) {
	sig := a.Key.Sign([]byte("tunnel:" + a.Cfg.DeviceID + ":" + t.TunnelID))
	u := wsURL(a.Cfg.HubURL, "/api/agent/tunnel?id="+url.QueryEscape(t.TunnelID)+"&dev="+url.QueryEscape(a.Cfg.DeviceID)+"&sig="+url.QueryEscape(sig))
	c, _, err := dialer.Dial(u, nil)
	if err != nil {
		return
	}
	c.SetReadLimit(32 << 20)
	conn := WrapWS(c)
	pu, err := url.Parse(t.Path)
	if err != nil {
		c.Close()
		return
	}
	q := pu.Query()
	switch {
	case pu.Path == "/api/agent/term":
		a.ServeTerm(conn, q.Get("ticket"), q.Get("shell"))
	case pu.Path == "/api/agent/desktop":
		a.ServeDesktop(conn, q.Get("ticket"))
	case strings.HasPrefix(pu.Path, "/api/agent/files/"):
		a.tunnelHTTP(c, t, pu)
	default:
		c.Close()
	}
}

// tunnelHTTP replays one HTTP request that arrived over the tunnel:
// hub sends {headers} text, body as binary chunks, then {"t":"eof"}.
// We answer {status, headers} then binary body chunks, then close.
func (a *Agent) tunnelHTTP(c *websocket.Conn, t proto.TunnelOpen, pu *url.URL) {
	defer c.Close()
	var hdr struct {
		Headers map[string]string `json:"headers"`
	}
	if err := c.ReadJSON(&hdr); err != nil {
		return
	}
	pr, pw := io.Pipe()
	go func() {
		for {
			typ, data, err := c.ReadMessage()
			if err != nil {
				pw.CloseWithError(err)
				return
			}
			if typ == websocket.TextMessage {
				pw.Close()
				return
			}
			if _, err := pw.Write(data); err != nil {
				return
			}
		}
	}()
	method := t.Method
	if method == "" {
		method = "GET"
	}
	req := httptest.NewRequest(method, pu.String(), pr)
	for k, v := range hdr.Headers {
		req.Header.Set(k, v)
	}
	w := &tunnelWriter{c: c, h: http.Header{}}
	h := http.StripPrefix("/api/agent/files", a.FilesHandler())
	h.ServeHTTP(w, req)
	w.flushHeader()
	if w.buf.Len() > 0 {
		c.WriteMessage(websocket.BinaryMessage, w.buf.Bytes())
	}
	c.WriteMessage(websocket.TextMessage, []byte(`{"t":"eof"}`))
}

type tunnelWriter struct {
	c      *websocket.Conn
	h      http.Header
	status int
	sent   bool
	buf    bytes.Buffer
}

func (w *tunnelWriter) Header() http.Header { return w.h }
func (w *tunnelWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
}
func (w *tunnelWriter) flushHeader() {
	if w.sent {
		return
	}
	w.sent = true
	if w.status == 0 {
		w.status = 200
	}
	h := map[string]string{}
	for k, v := range w.h {
		h[k] = strings.Join(v, ", ")
	}
	b, _ := json.Marshal(map[string]any{"status": w.status, "headers": h})
	w.c.WriteMessage(websocket.TextMessage, b)
}
func (w *tunnelWriter) Write(p []byte) (int, error) {
	w.flushHeader()
	w.buf.Write(p)
	if w.buf.Len() >= 256<<10 {
		if err := w.c.WriteMessage(websocket.BinaryMessage, w.buf.Bytes()); err != nil {
			return 0, err
		}
		w.buf.Reset()
	}
	return len(p), nil
}
