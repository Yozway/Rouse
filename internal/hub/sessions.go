package hub

import (
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/yozway/rouse/internal/proto"
	"github.com/yozway/rouse/internal/secure"
	"github.com/yozway/rouse/internal/store"
)

// POST /api/devices/{id}/sessions {kind, readOnly, pin} → ticket + routes
func (h *Hub) apiSession(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind     string `json:"kind"`
		ReadOnly bool   `json:"readOnly"`
		PIN      string `json:"pin"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	right := map[string]int{"desktop": store.RControl, "terminal": store.RTerminal, "files": store.RFiles}[in.Kind]
	if right == 0 {
		writeErr(w, errf(400, "bad_kind", "Unknown session type.", ""))
		return
	}
	d, err := h.device(r, right)
	if err != nil {
		writeErr(w, err)
		return
	}
	if err := h.checkPIN(r, in.Kind, in.PIN); err != nil {
		writeErr(w, err)
		return
	}
	if d.Blocked {
		writeErr(w, errf(403, "blocked", "This device is disconnected.", "Reconnect it in the device's Settings first."))
		return
	}
	if !d.AllowControl || d.Paused {
		writeErr(w, errf(403, "control_off", "Remote control is turned off for this device.", "Turn it on in the device's Settings."))
		return
	}
	if !d.DevPrivacy.AllowControl || d.DevPrivacy.Paused {
		writeErr(w, errf(403, "control_off_device", "Remote control is turned off on the device itself.", "Someone at the device can turn it back on from the Rouse icon."))
		return
	}
	if h.agent(d.ID) == nil {
		writeErr(w, errOffline)
		return
	}
	c := ctxOf(r)
	t := proto.Ticket{DeviceID: d.ID, Kind: in.Kind, SessionID: c.Session.ID, UserName: displayName(c.User),
		Exp: time.Now().Add(60 * time.Second).UnixMilli(), Nonce: secure.RandomToken(12), ReadOnly: in.ReadOnly}
	tok, err := h.key.SignJSON(t)
	if err != nil {
		writeErr(w, err)
		return
	}
	detail := ""
	if in.ReadOnly {
		detail = "view only"
	}
	h.audit(r, d.ID, "session."+in.Kind, detail)
	direct := []string{}
	if d.ID != h.selfID && !h.isHTTPS(r) && h.fake == nil {
		direct = directURLs(d)
	}
	writeJSON(w, 200, map[string]any{"ticket": tok, "direct": direct, "tunnel": "/api/tunnel/" + d.ID, "self": d.ID == h.selfID})
}

func displayName(u *store.User) string {
	if u.Display != "" {
		return u.Display
	}
	return u.Username
}

func (h *Hub) isHTTPS(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

// directURLs: MagicDNS name, Tailscale IPv4, then LAN IPs.
func directURLs(d *store.Device) []string {
	port := d.Port
	if port == 0 {
		port = proto.DefaultPort
	}
	var out []string
	add := func(host string) {
		if host == "" {
			return
		}
		if strings.Contains(host, ":") {
			host = "[" + host + "]"
		}
		out = append(out, fmt.Sprintf("http://%s:%d", host, port))
	}
	if d.Addresses.MagicDNS != "" {
		add(d.Addresses.MagicDNS)
	}
	for _, ip := range d.Addresses.Tailscale {
		if net.ParseIP(ip).To4() != nil {
			add(ip)
		}
	}
	for _, ip := range d.Addresses.LAN {
		add(ip)
	}
	if len(out) > 5 {
		out = out[:5]
	}
	return out
}
