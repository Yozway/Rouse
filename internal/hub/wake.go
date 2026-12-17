package hub

import (
	"context"
	"net/http"
	"time"

	"github.com/yozway/rouse/internal/proto"
	"github.com/yozway/rouse/internal/store"
	"github.com/yozway/rouse/internal/wol"
)

const wakeTimeout = 2 * time.Minute

type wakeState struct {
	started time.Time
	by      string
}

// pickWaker chooses an online agent on the target's subnet (wired first),
// else the Hub itself.
func (h *Hub) pickWaker(target *store.Device) (*agentConn, string) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	subnets := target.Addresses.Subnets
	var best *agentConn
	bestName := ""
	bestScore := -1
	for id, a := range h.agents {
		if id == target.ID {
			continue
		}
		d := h.devices[id]
		if d == nil || !d.Capabilities.Wake {
			continue
		}
		score := 0
		if wol.SubnetsOverlap(d.Addresses.Subnets, subnets) || (target.WakeIP != "" && wol.SameSubnet(d.Addresses.Subnets, target.WakeIP)) {
			score += 10
			if d.Addresses.Wired {
				score += 5
			}
		}
		if d.IsHub {
			score += 1
		}
		if score > bestScore {
			best, bestName, bestScore = a, d.Name, score
		}
	}
	return best, bestName
}

// POST /api/devices/{id}/wake
func (h *Hub) apiWake(w http.ResponseWriter, r *http.Request) {
	d, err := h.device(r, store.RWake)
	if err != nil {
		writeErr(w, err)
		return
	}
	if h.online(d.ID) {
		writeJSON(w, 200, map[string]any{"ok": true, "already": true})
		return
	}
	waker, wname, err := h.wake(d)
	if err != nil {
		h.auditResult(r, d.ID, "power.wake", err.Error(), "failed")
		writeErr(w, err)
		return
	}
	_ = waker
	h.audit(r, d.ID, "power.wake", "via "+wname)
	writeJSON(w, 200, map[string]any{"ok": true, "waker": wname})
}

func (h *Hub) wake(d *store.Device) (*agentConn, string, error) {
	if len(d.MACs) == 0 {
		return nil, "", errf(400, "no_mac", "Rouse doesn't know this device's network address yet.", "Start Rouse on it once while it's on, or add its MAC address in Settings.")
	}
	if h.opt.PeerMode {
		wname, err := h.wakeViaPeers(d)
		if err != nil {
			return nil, "", err
		}
		h.markWaking(d.ID, wname)
		return nil, wname, nil
	}
	waker, wname := h.pickWaker(d)
	if waker == nil {
		return nil, "", errf(409, "no_waker", "No device is online to send the wake signal.", "The Hub must be on the same home network as the device you want to wake.")
	}
	bcast := ""
	if d.WakeIP != "" {
		bcast = d.WakeIP
	}
	var lastErr error
	for _, mac := range d.MACs {
		res, err := waker.call(proto.Command{Action: "wake", MAC: mac, Broadcast: bcast}, 10*time.Second)
		if err != nil {
			lastErr = err
			continue
		}
		if !res.OK {
			lastErr = errf(409, "wake_failed", res.Error, "")
		}
	}
	if lastErr != nil {
		return nil, "", lastErr
	}
	h.markWaking(d.ID, wname)
	return waker, wname, nil
}

func (h *Hub) markWaking(id, wname string) {
	h.mu.Lock()
	h.wakes[id] = &wakeState{started: time.Now(), by: wname}
	if cur := h.devices[id]; cur != nil {
		cur.Status = "waking"
		cur.WakingAt = time.Now().UnixMilli()
		cur.WakedBy = wname
	}
	h.mu.Unlock()
	h.broadcastDevice(id)
	go h.watchWake(id)
}

// watchWake probes until the device is up or the wake times out.
func (h *Hub) watchWake(id string) {
	deadline := time.Now().Add(wakeTimeout)
	for time.Now().Before(deadline) {
		time.Sleep(3 * time.Second)
		if h.online(id) {
			h.finishWake(id, true)
			return
		}
		h.mu.RLock()
		d := h.devices[id]
		var cp store.Device
		if d != nil {
			cp = *d
		}
		h.mu.RUnlock()
		if d == nil {
			return
		}
		if cp.PeerURL != "" {
			h.discoverPeers() // it comes back as soon as it answers
		} else if cp.WakeOnly && h.probeDevice(&cp) {
			h.finishWake(id, true)
			return
		}
	}
	h.finishWake(id, false)
}

func (h *Hub) finishWake(id string, ok bool) {
	h.mu.Lock()
	ws := h.wakes[id]
	delete(h.wakes, id)
	d := h.devices[id]
	if d != nil {
		d.WakingAt, d.WakedBy = 0, ""
		if ok {
			d.Status = "online"
		} else if d.Status == "waking" {
			d.Status = "offline"
		}
	}
	h.mu.Unlock()
	if ws == nil {
		return
	}
	if d != nil && d.WakeOnly && ok {
		h.st.AddPowerEvent(id, "online")
	}
	h.broadcastDevice(id)
	h.broadcastDeviceEvent(id, "wake_result", map[string]any{"ok": ok, "seconds": int(time.Since(ws.started).Seconds())})
	if !ok {
		h.systemAudit(id, "power.wake_failed", "Didn't wake up within 2 minutes")
	}
}

// probeDevice checks a wake-only device through an agent on its network.
func (h *Hub) probeDevice(d *store.Device) bool {
	host := d.WakeIP
	if host == "" && len(d.Addresses.LAN) > 0 {
		host = d.Addresses.LAN[0]
	}
	if host == "" {
		return false
	}
	waker, _ := h.pickWaker(d)
	if waker == nil {
		return wol.Probe(context.Background(), host, d.WakePorts)
	}
	res, err := waker.call(proto.Command{Action: "probe", Host: host, Ports: d.WakePorts}, 5*time.Second)
	return err == nil && res.OK
}

// wakeOnlyProber refreshes wake-only device status every 30 s.
func (h *Hub) wakeOnlyProber() {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-h.srvCtx.Done():
			return
		case <-t.C:
		}
		h.mu.RLock()
		var list []store.Device
		for _, d := range h.devices {
			if d.WakeOnly && d.Status != "waking" && (d.WakeIP != "" || len(d.Addresses.LAN) > 0) {
				list = append(list, *d)
			}
		}
		h.mu.RUnlock()
		for _, d := range list {
			up := h.probeDevice(&d)
			status := "offline"
			if up {
				status = "online"
			}
			h.mu.Lock()
			cur := h.devices[d.ID]
			changed := cur != nil && cur.Status != status && cur.Status != "waking"
			if changed {
				cur.Status = status
				if up {
					cur.LastSeen = time.Now().UnixMilli()
				}
			}
			h.mu.Unlock()
			if changed {
				h.st.AddPowerEvent(d.ID, status)
				h.broadcastDevice(d.ID)
				h.alerts.onStatus(d.ID, status)
			}
		}
	}
}
