package hub

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/skip2/go-qrcode"
	"github.com/yozway/rouse/internal/agent"
	"github.com/yozway/rouse/internal/proto"
	"github.com/yozway/rouse/internal/secure"
	"github.com/yozway/rouse/internal/store"
)

const releaseBase = "https://github.com/Yozway/Rouse/releases/latest/download"

// POST /api/enroll/new {platform, groupId} → code + commands
func (h *Hub) apiEnrollNew(w http.ResponseWriter, r *http.Request) {
	c := ctxOf(r)
	var in struct {
		Platform string `json:"platform"`
		GroupID  string `json:"groupId"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if in.GroupID == "" {
		for g, rights := range c.Rights {
			if rights&store.RManage != 0 {
				in.GroupID = g
				break
			}
		}
	}
	if c.Rights[in.GroupID]&store.RManage == 0 {
		writeErr(w, errForbidden)
		return
	}
	code := secure.NewCode()
	exp := time.Now().Add(15 * time.Minute)
	h.mu.Lock()
	active := 0
	for k, e := range h.enroll {
		if time.Now().Before(e.Expires) {
			active++
		} else {
			delete(h.enroll, k) // forget expired codes
		}
	}
	if active >= 5 {
		h.mu.Unlock()
		writeErr(w, errf(429, "too_many_codes", "There are already 5 open codes.", "Use one of them, or wait 15 minutes for them to expire."))
		return
	}
	h.enroll[secure.HashToken(secure.NormalizeCode(code))] = &oneTime{Code: code, Expires: exp, Platform: in.Platform, GroupID: in.GroupID, By: c.User.Username}
	h.mu.Unlock()
	hub := h.DashboardURL()
	if us := h.HubURLs(); len(us) > 0 {
		hub = us[0]
	}
	deep := "rouse://enroll?hub=" + url.QueryEscape(hub) + "&code=" + url.QueryEscape(code)
	cmds := map[string]string{
		"linux":   fmt.Sprintf("curl -fsSL %s/install.sh | sudo sh -s -- --hub %s --code %s", releaseBase, hub, code),
		"darwin":  fmt.Sprintf("curl -fsSL %s/install.sh | sudo sh -s -- --hub %s --code %s", releaseBase, hub, code),
		"windows": fmt.Sprintf("& ([scriptblock]::Create((irm %s/install.ps1))) -Hub %s -Code %s", releaseBase, hub, code),
		"android": deep,
		"manual":  fmt.Sprintf("rouse enroll %s %s", hub, code),
	}
	h.audit(r, "", "enroll.code", "Add-device code for "+in.Platform)
	writeJSON(w, 200, map[string]any{"code": code, "expiresAt": exp.UnixMilli(), "hub": hub, "hubUrls": h.HubURLs(), "commands": cmds, "deepLink": deep})
}

// GET /api/qr?data=... → PNG (only for signed-in users; data is not stored)
func (h *Hub) apiQR(w http.ResponseWriter, r *http.Request) {
	data := r.URL.Query().Get("data")
	if data == "" || len(data) > 1024 {
		writeErr(w, errf(400, "bad_request", "Nothing to encode.", ""))
		return
	}
	png, err := qrcode.Encode(data, qrcode.Medium, 512)
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(png)
}

// POST /api/enroll 🔓 — an agent redeems a code.
func (h *Hub) apiEnroll(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if !h.codeLimit.Allow(ip) {
		writeErr(w, errTooMany)
		return
	}
	var in agent.EnrollRequest
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	key := secure.HashToken(secure.NormalizeCode(in.Code))
	h.mu.Lock()
	oc := h.enroll[key]
	if oc != nil {
		delete(h.enroll, key) // single use, even if the rest fails
	}
	h.mu.Unlock()
	if oc == nil || time.Now().After(oc.Expires) {
		writeErr(w, errf(403, "bad_code", "That code is wrong or has expired.", "Codes work once and only for 15 minutes. Make a new one in the dashboard: Add device."))
		return
	}
	if _, err := secure.ParsePub(in.PubKey); err != nil {
		writeErr(w, errf(400, "bad_key", "This device sent an invalid key.", "Reinstall Rouse on it and try again."))
		return
	}
	name := niceName(in.Hostname, in.Platform)
	// Avoid duplicate names.
	h.mu.RLock()
	for _, d := range h.devices {
		if strings.EqualFold(d.Name, name) {
			name = name + " (" + strings.ToUpper(secure.RandomID()[:3]) + ")"
			break
		}
	}
	h.mu.RUnlock()
	ask := in.Platform == "android" || in.Platform == "darwin"
	d := &store.Device{ID: secure.RandomID(), GroupID: oc.GroupID, Name: name, Hostname: in.Hostname, Platform: in.Platform, Version: in.Version,
		PubKey: in.PubKey, Port: proto.DefaultPort, AllowControl: true, AskConsent: false, Addresses: in.Hello.Addresses, MACs: in.Hello.MACs, Arch: in.Hello.Arch}
	_ = ask // the device's own default (ask on Android/macOS) applies via its local privacy
	if err := h.st.CreateDevice(d); err != nil {
		writeErr(w, err)
		return
	}
	d.Status = "offline"
	h.mu.Lock()
	h.devices[d.ID] = d
	h.mu.Unlock()
	h.st.AddActivity(&store.Activity{UserName: oc.By, DeviceID: d.ID, DeviceName: d.Name, IP: ip, Action: "device.add", Detail: in.Platform})
	h.broadcastDevice(d.ID)
	h.broadcastAll("enroll_completed", map[string]string{"id": d.ID, "name": d.Name, "code": oc.Code})
	writeJSON(w, 200, agent.EnrollResponse{DeviceID: d.ID, HubPubKey: h.PubKey(), Name: d.Name, HubURLs: h.HubURLs()})
}
