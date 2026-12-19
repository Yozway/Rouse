package hub

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/yozway/rouse/internal/proto"
	"github.com/yozway/rouse/internal/secure"
	"github.com/yozway/rouse/internal/store"
	"github.com/yozway/rouse/internal/wol"
)

func sortDevices(ds []*store.Device) {
	rank := map[string]int{"online": 0, "waking": 1, "asleep": 2, "offline": 3}
	sort.SliceStable(ds, func(i, j int) bool {
		if ds[i].IsHub != ds[j].IsHub {
			return ds[i].IsHub
		}
		if rank[ds[i].Status] != rank[ds[j].Status] {
			return rank[ds[i].Status] < rank[ds[j].Status]
		}
		return strings.ToLower(ds[i].Name) < strings.ToLower(ds[j].Name)
	})
}

// device loads a device the caller may act on with right.
func (h *Hub) device(r *http.Request, right int) (*store.Device, error) {
	h.mu.RLock()
	d := h.devices[r.PathValue("id")]
	var cp store.Device
	if d != nil {
		cp = *d
	}
	h.mu.RUnlock()
	c := ctxOf(r)
	if d == nil || !c.can(&cp, store.RView) {
		return nil, errNotFound
	}
	if !c.can(&cp, right) {
		return nil, errForbidden
	}
	return &cp, nil
}

// GET /api/devices
func (h *Hub) apiDevices(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, h.visibleDevices(ctxOf(r)))
}

// GET /api/devices/{id}
func (h *Hub) apiDevice(w http.ResponseWriter, r *http.Request) {
	d, err := h.device(r, store.RView)
	if err != nil {
		writeErr(w, err)
		return
	}
	since := time.Now().Add(-7 * 24 * time.Hour).UnixMilli()
	writeJSON(w, 200, map[string]any{
		"device":   deviceView(d, ctxOf(r).Rights[d.GroupID]),
		"timeline": h.st.PowerTimeline(d.ID, since),
	})
}

// PATCH /api/devices/{id}
func (h *Hub) apiPatchDevice(w http.ResponseWriter, r *http.Request) {
	d, err := h.device(r, store.RManage)
	if err != nil {
		writeErr(w, err)
		return
	}
	var in struct {
		Name         *string  `json:"name"`
		Icon         *string  `json:"icon"`
		Tags         []string `json:"tags"`
		Notes        *string  `json:"notes"`
		GroupID      *string  `json:"groupId"`
		AllowControl *bool    `json:"allowControl"`
		AskConsent   *bool    `json:"askConsent"`
		Paused       *bool    `json:"paused"`
		WakeIP       *string  `json:"wakeIp"`
		WakePorts    []int    `json:"wakePorts"`
		MACs         []string `json:"macs"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	c := ctxOf(r)
	var changes []string
	h.mu.Lock()
	cur := h.devices[d.ID]
	if cur == nil {
		h.mu.Unlock()
		writeErr(w, errNotFound)
		return
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		cur.Name = trunc(strings.TrimSpace(*in.Name), 60)
		changes = append(changes, "name")
	}
	if in.Icon != nil {
		cur.Icon = trunc(*in.Icon, 30)
	}
	if in.Tags != nil {
		tags := []string{}
		for _, t := range in.Tags {
			if t = strings.TrimSpace(t); t != "" && len(tags) < 20 {
				tags = append(tags, trunc(t, 30))
			}
		}
		cur.Tags = tags
	}
	if in.Notes != nil {
		cur.Notes = trunc(*in.Notes, 10000)
	}
	if in.GroupID != nil && *in.GroupID != cur.GroupID {
		if c.Rights[*in.GroupID]&store.RManage == 0 {
			h.mu.Unlock()
			writeErr(w, errForbidden)
			return
		}
		cur.GroupID = *in.GroupID
		changes = append(changes, "group")
	}
	if in.AllowControl != nil {
		cur.AllowControl = *in.AllowControl
		changes = append(changes, fmt.Sprintf("allow control=%v", *in.AllowControl))
	}
	if in.AskConsent != nil {
		cur.AskConsent = *in.AskConsent
		changes = append(changes, fmt.Sprintf("ask first=%v", *in.AskConsent))
	}
	if in.Paused != nil {
		cur.Paused = *in.Paused
		changes = append(changes, fmt.Sprintf("paused=%v", *in.Paused))
	}
	if in.WakeIP != nil {
		cur.WakeIP = strings.TrimSpace(*in.WakeIP)
	}
	if in.WakePorts != nil {
		cur.WakePorts = in.WakePorts
	}
	if in.MACs != nil {
		var ms []string
		for _, m := range in.MACs {
			hw, err := wol.ParseMAC(m)
			if err != nil {
				h.mu.Unlock()
				writeErr(w, errf(400, "bad_mac", err.Error(), ""))
				return
			}
			ms = append(ms, hw.String())
		}
		cur.MACs = ms
	}
	err = h.st.SaveDevice(cur)
	h.mu.Unlock()
	if err != nil {
		writeErr(w, err)
		return
	}
	h.pushPolicy(d.ID)
	h.broadcastDevice(d.ID)
	if len(changes) > 0 {
		h.audit(r, d.ID, "device.change", strings.Join(changes, ", "))
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// POST /api/devices/{id}/block {blocked} — "Disconnect this device": the
// agent's key stops working at once and every session drops.
func (h *Hub) apiBlockDevice(w http.ResponseWriter, r *http.Request) {
	d, err := h.device(r, store.RManage)
	if err != nil {
		writeErr(w, err)
		return
	}
	var in struct{ Blocked bool }
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	h.mu.Lock()
	cur := h.devices[d.ID]
	cur.Blocked = in.Blocked
	_ = h.st.SaveDevice(cur)
	h.mu.Unlock()
	if d.PeerURL != "" {
		if in.Blocked {
			h.forgetPeer(d.ID)
			h.signOutFrom(d)
			h.setOnline(d.ID, false)
		}
		if ctxOf(r).IP != "" && !h.calledByPeer(r) {
			h.blockPeerEverywhere(d.ID, in.Blocked)
		}
	}
	if in.Blocked {
		if a := h.agent(d.ID); a != nil {
			a.send("revoke", "", proto.Revoke{All: true})
			time.AfterFunc(200*time.Millisecond, func() {
				if a.c != nil {
					a.c.Close()
				}
			})
		}
		h.audit(r, d.ID, "device.disconnect", "Device disconnected: it can't be controlled until reconnected")
	} else {
		h.audit(r, d.ID, "device.reconnect", "Device allowed to connect again")
	}
	h.broadcastDevice(d.ID)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// DELETE /api/devices/{id}
func (h *Hub) apiDeleteDevice(w http.ResponseWriter, r *http.Request) {
	d, err := h.device(r, store.RManage)
	if err != nil {
		writeErr(w, err)
		return
	}
	if d.IsHub && d.ID == h.selfID {
		writeErr(w, errf(400, "hub", "You can't remove the Hub itself.", ""))
		return
	}
	if a := h.agent(d.ID); a != nil {
		a.send("revoke", "", proto.Revoke{All: true})
		a.send("removed", "", nil)
	}
	if d.PeerURL != "" {
		h.forgetPeer(d.ID)
	}
	if err := h.st.DeleteDevice(d.ID); err != nil {
		writeErr(w, err)
		return
	}
	h.mu.Lock()
	delete(h.devices, d.ID)
	h.mu.Unlock()
	h.audit(r, "", "device.remove", d.Name)
	h.broadcastDevice(d.ID)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// POST /api/devices/wake-only {name, mac, ip, ports, groupId}
func (h *Hub) apiAddWakeOnly(w http.ResponseWriter, r *http.Request) {
	c := ctxOf(r)
	var in struct {
		Name    string `json:"name"`
		MAC     string `json:"mac"`
		IP      string `json:"ip"`
		Ports   []int  `json:"ports"`
		GroupID string `json:"groupId"`
		Icon    string `json:"icon"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if in.GroupID == "" {
		gs, _ := h.st.ListGroups()
		in.GroupID = gs[0].ID
	}
	if c.Rights[in.GroupID]&store.RManage == 0 {
		writeErr(w, errForbidden)
		return
	}
	mac, err := wol.ParseMAC(in.MAC)
	if err != nil {
		writeErr(w, errf(400, "bad_mac", err.Error(), "Find it in the device's network settings, or on a sticker on the device."))
		return
	}
	if strings.TrimSpace(in.Name) == "" {
		in.Name = "Wake-only device"
	}
	sub := []string{}
	if in.IP != "" {
		sub = append(sub, in.IP+"/24")
	}
	d := &store.Device{ID: secure.RandomID(), GroupID: in.GroupID, Name: trunc(in.Name, 60), Icon: in.Icon, WakeOnly: true,
		MACs: []string{mac.String()}, WakeIP: in.IP, WakePorts: in.Ports, Addresses: proto.Addresses{Subnets: sub, LAN: []string{}, Tailscale: []string{}}}
	if in.IP != "" {
		d.Addresses.LAN = []string{in.IP}
	}
	if err := h.st.CreateDevice(d); err != nil {
		writeErr(w, err)
		return
	}
	d.Status = "offline"
	h.mu.Lock()
	h.devices[d.ID] = d
	h.mu.Unlock()
	h.audit(r, d.ID, "device.add", "Wake-only device "+d.Name)
	h.broadcastDevice(d.ID)
	writeJSON(w, 200, d)
}

// GET /api/devices/{id}/metrics?range=1h|24h|7d
func (h *Hub) apiMetrics(w http.ResponseWriter, r *http.Request) {
	d, err := h.device(r, store.RView)
	if err != nil {
		writeErr(w, err)
		return
	}
	rng := time.Hour
	switch r.URL.Query().Get("range") {
	case "24h":
		rng = 24 * time.Hour
	case "7d":
		rng = 7 * 24 * time.Hour
	case "30d":
		rng = 30 * 24 * time.Hour
	}
	writeJSON(w, 200, h.st.History(d.ID, rng, 360))
}

// GET /api/devices/{id}/timeline?days=7
func (h *Hub) apiTimeline(w http.ResponseWriter, r *http.Request) {
	d, err := h.device(r, store.RView)
	if err != nil {
		writeErr(w, err)
		return
	}
	since := time.Now().Add(-7 * 24 * time.Hour).UnixMilli()
	writeJSON(w, 200, h.st.PowerTimeline(d.ID, since))
}

// POST /api/devices/{id}/power {op, pin}
func (h *Hub) apiPower(w http.ResponseWriter, r *http.Request) {
	d, err := h.device(r, store.RPower)
	if err != nil {
		writeErr(w, err)
		return
	}
	var in struct{ Op, PIN string }
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if err := h.checkPIN(r, "power", in.PIN); err != nil {
		writeErr(w, err)
		return
	}
	ok := false
	for _, s := range d.Capabilities.Power {
		if s == in.Op {
			ok = true
		}
	}
	if !ok {
		writeErr(w, errf(400, "unsupported", "This device can't do that.", ""))
		return
	}
	a := h.agent(d.ID)
	if a == nil {
		writeErr(w, errOffline)
		return
	}
	// Allow time for an "Ask first" prompt on the device (30 s).
	res, err := a.call(proto.Command{Action: "power", Op: in.Op, User: displayName(ctxOf(r).User)}, 45*time.Second)
	if err != nil {
		h.auditResult(r, d.ID, "power."+in.Op, "", "failed")
		writeErr(w, err)
		return
	}
	if !res.OK {
		h.auditResult(r, d.ID, "power."+in.Op, res.Error, "failed")
		writeErr(w, errf(409, "power_failed", res.Error, ""))
		return
	}
	if in.Op == "sleep" {
		h.mu.Lock()
		if cur := h.devices[d.ID]; cur != nil {
			cur.Status = "asleep-pending"
		}
		h.mu.Unlock()
	}
	h.audit(r, d.ID, "power."+in.Op, "")
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (h *Hub) checkPIN(r *http.Request, kind, pin string) error {
	if !h.needsPIN(kind) {
		return nil
	}
	c := ctxOf(r)
	if !c.User.HasPIN {
		return errf(403, "pin_required", "This Hub asks for a PIN first.", "Set your PIN in Settings → Account.")
	}
	if !h.loginLimit.Allow("pin:" + c.User.ID) {
		return errTooMany
	}
	if pin == "" {
		return errf(403, "pin_required", "Enter your PIN to continue.", "")
	}
	if !secure.CheckPassword(c.User.PINHash, pin) {
		return errf(403, "bad_pin", "That PIN isn't right.", "")
	}
	return nil
}

// POST /api/devices/{id}/update — ask the agent to update itself.
func (h *Hub) apiUpdateDevice(w http.ResponseWriter, r *http.Request) {
	d, err := h.device(r, store.RManage)
	if err != nil {
		writeErr(w, err)
		return
	}
	a := h.agent(d.ID)
	if a == nil {
		writeErr(w, errOffline)
		return
	}
	res, err := a.call(proto.Command{Action: "update", User: displayName(ctxOf(r).User)}, 45*time.Second)
	if err != nil {
		writeErr(w, err)
		return
	}
	if !res.OK {
		writeErr(w, errf(409, "update_failed", res.Error, ""))
		return
	}
	h.audit(r, d.ID, "device.update", "")
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// POST /api/devices/{id}/autoupdate {on} — the device's "Update automatically" switch.
func (h *Hub) apiAutoUpdate(w http.ResponseWriter, r *http.Request) {
	d, err := h.device(r, store.RManage)
	if err != nil {
		writeErr(w, err)
		return
	}
	var in struct {
		On bool `json:"on"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	a := h.agent(d.ID)
	if a == nil {
		writeErr(w, errOffline)
		return
	}
	res, err := a.call(proto.Command{Action: "autoupdate", On: &in.On, User: displayName(ctxOf(r).User)}, 15*time.Second)
	if err != nil {
		writeErr(w, err)
		return
	}
	if !res.OK {
		writeErr(w, errf(409, "autoupdate_failed", res.Error, ""))
		return
	}
	h.audit(r, d.ID, "device.autoupdate", map[bool]string{true: "Automatic updates on", false: "Automatic updates off"}[in.On])
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---- messages / chat ----

// GET /api/devices/{id}/messages
func (h *Hub) apiMessages(w http.ResponseWriter, r *http.Request) {
	d, err := h.device(r, store.RMessage)
	if err != nil {
		writeErr(w, err)
		return
	}
	ms, err := h.st.ListMessages(d.ID, 200)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, ms)
}

// POST /api/devices/{id}/messages {text}
func (h *Hub) apiSendMessage(w http.ResponseWriter, r *http.Request) {
	d, err := h.device(r, store.RMessage)
	if err != nil {
		writeErr(w, err)
		return
	}
	var in struct{ Text string }
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	in.Text = strings.TrimSpace(in.Text)
	if in.Text == "" || len(in.Text) > 4000 {
		writeErr(w, errf(400, "empty", "Write a message first.", ""))
		return
	}
	a := h.agent(d.ID)
	if a == nil {
		writeErr(w, errOffline)
		return
	}
	c := ctxOf(r)
	from := c.User.Display
	if from == "" {
		from = c.User.Username
	}
	if err := a.send("chat", "", map[string]string{"from": from, "text": in.Text}); err != nil {
		writeErr(w, errOffline)
		return
	}
	m := &store.Message{DeviceID: d.ID, UserName: from, Text: in.Text}
	h.st.AddMessage(m)
	h.broadcastDeviceEvent(d.ID, "message", m)
	h.audit(r, d.ID, "message.send", "")
	writeJSON(w, 200, m)
}
