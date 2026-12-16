package hub

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/skip2/go-qrcode"
	"github.com/yozway/rouse/internal/agent"
	"github.com/yozway/rouse/internal/proto"
	"github.com/yozway/rouse/internal/secure"
	"github.com/yozway/rouse/internal/setupfile"
	"github.com/yozway/rouse/internal/store"
)

const releaseBase = "https://github.com/Yozway/Rouse/releases/latest/download"

// newEnrollCode makes a one-time add-device code for a group the caller manages
// (their first such group when groupID is empty), valid for ttl.
func (h *Hub) newEnrollCode(c *reqCtx, platform, groupID string, ttl time.Duration) (string, time.Time, error) {
	if groupID == "" {
		for g, rights := range c.Rights {
			if rights&store.RManage != 0 {
				groupID = g
				break
			}
		}
	}
	if c.Rights[groupID]&store.RManage == 0 {
		return "", time.Time{}, errForbidden
	}
	code := secure.NewCode()
	exp := time.Now().Add(ttl)
	h.mu.Lock()
	defer h.mu.Unlock()
	active := 0
	for k, e := range h.enroll {
		if time.Now().Before(e.Expires) {
			active++
		} else {
			delete(h.enroll, k) // forget expired codes
		}
	}
	if active >= 5 {
		return "", time.Time{}, errf(429, "too_many_codes", "There are already 5 open codes.", "Use one of them, or wait for them to expire.")
	}
	h.enroll[secure.HashToken(secure.NormalizeCode(code))] = &oneTime{Code: code, Expires: exp, Platform: platform, GroupID: groupID, By: c.User.Username}
	return code, exp, nil
}

// joinURL is the Hub address devices should join (its Tailscale name when known).
func (h *Hub) joinURL() string {
	if us := h.HubURLs(); len(us) > 0 {
		return us[0]
	}
	return h.DashboardURL()
}

// setupFileTTL is how long a downloaded setup file works. Long enough to send it
// to someone and for them to get round to it; still single-use.
const setupFileTTL = 24 * time.Hour

// POST /api/enroll/setup-file → Rouse-Setup.exe: this Hub's own Windows program
// with the Hub address and a 24-hour one-time code appended, so the person at the
// other PC only double-clicks it. Only offered when the Hub itself runs on
// Windows x64 (other Hubs show the PowerShell command instead).
func (h *Hub) apiSetupFile(w http.ResponseWriter, r *http.Request) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		writeErr(w, errf(404, "no_setup_file", "Setup files can only be made by a Windows Hub.", "Use the PowerShell command instead."))
		return
	}
	exe, err := os.Executable()
	if err != nil {
		writeErr(w, err)
		return
	}
	// Our own program part only, in case this Hub was itself installed from a setup file.
	_, progSize, err := setupfile.Read(exe)
	if err != nil && !errors.Is(err, setupfile.ErrNone) {
		writeErr(w, err)
		return
	}
	f, err := os.Open(exe)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer f.Close()
	c := ctxOf(r)
	code, _, err := h.newEnrollCode(c, "windows", r.URL.Query().Get("groupId"), setupFileTTL)
	if err != nil {
		writeErr(w, err)
		return
	}
	hn, _ := os.Hostname()
	var buf bytes.Buffer
	if err := setupfile.Write(&buf, io.LimitReader(f, progSize), setupfile.Details{Hub: h.joinURL(), Code: code, HubName: hn}); err != nil {
		writeErr(w, err)
		return
	}
	h.audit(r, "", "enroll.code", "Windows setup file (24 h)")
	w.Header().Set("Content-Type", "application/vnd.microsoft.portable-executable")
	w.Header().Set("Content-Disposition", `attachment; filename="Rouse-Setup.exe"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(buf.Bytes())
}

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
	code, exp, err := h.newEnrollCode(c, in.Platform, in.GroupID, 15*time.Minute)
	if err != nil {
		writeErr(w, err)
		return
	}
	hub := h.joinURL()
	deep := "rouse://enroll?hub=" + url.QueryEscape(hub) + "&code=" + url.QueryEscape(code)
	cmds := map[string]string{
		"linux":   fmt.Sprintf("curl -fsSL %s/install.sh | sudo sh -s -- --hub %s --code %s", releaseBase, hub, code),
		"darwin":  fmt.Sprintf("curl -fsSL %s/install.sh | sudo sh -s -- --hub %s --code %s", releaseBase, hub, code),
		"windows": fmt.Sprintf("& ([scriptblock]::Create((irm %s/install.ps1))) -Hub %s -Code %s", releaseBase, hub, code),
		"android": deep,
		"manual":  fmt.Sprintf("rouse enroll %s %s", hub, code),
	}
	h.audit(r, "", "enroll.code", "Add-device code for "+in.Platform)
	writeJSON(w, 200, map[string]any{"code": code, "expiresAt": exp.UnixMilli(), "hub": hub, "hubUrls": h.HubURLs(), "commands": cmds, "deepLink": deep, "setupFile": runtime.GOOS == "windows" && runtime.GOARCH == "amd64"})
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
