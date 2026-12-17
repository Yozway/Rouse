package hub

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/yozway/rouse/internal/notify"
	"github.com/yozway/rouse/internal/proto"
	"github.com/yozway/rouse/internal/secure"
	"github.com/yozway/rouse/internal/store"
)

// Built-in rules (editable; spec 5.1).
func (h *Hub) ensureBuiltinRules() {
	rules, _ := h.st.ListRules()
	have := map[string]bool{}
	for _, r := range rules {
		have[r.Builtin] = true
	}
	def := []store.Rule{
		{Name: "Device offline", Metric: "offline", Op: ">", Threshold: 5, ForSeconds: 300, Enabled: true, NotifyResolved: true, Builtin: "offline"},
		{Name: "CPU running hot", Metric: "temp_cpu", Op: ">", Threshold: 90, ForSeconds: 120, Enabled: true, NotifyResolved: true, Builtin: "temp_cpu"},
		{Name: "GPU running hot", Metric: "temp_gpu", Op: ">", Threshold: 90, ForSeconds: 120, Enabled: true, NotifyResolved: true, Builtin: "temp_gpu"},
		{Name: "Disk nearly full", Metric: "disk", Op: ">", Threshold: 90, ForSeconds: 60, Enabled: true, NotifyResolved: true, Builtin: "disk"},
		{Name: "Battery low", Metric: "battery", Op: "<", Threshold: 15, ForSeconds: 60, Enabled: true, NotifyResolved: false, Builtin: "battery"},
		{Name: "Remote session started", Metric: "session", Op: "=", Threshold: 1, Enabled: true, Builtin: "session"},
		{Name: "Device came online", Metric: "online", Op: "=", Threshold: 1, Enabled: false, Builtin: "online"},
		{Name: "Device went to sleep", Metric: "asleep", Op: "=", Threshold: 1, Enabled: false, Builtin: "asleep"},
	}
	for _, r := range def {
		if r.Builtin == "offline" && h.opt.PeerMode {
			r.Enabled = false // with no Hub, devices are off on purpose most of the time
		}
		if !have[r.Builtin] {
			r.ID = secure.RandomID()
			r.Devices = json.RawMessage(`"all"`)
			_ = h.st.SaveRule(&r)
		}
	}
}

type alertKey struct{ rule, dev string }

type alertState struct {
	since    time.Time // condition true since
	firing   bool
	lastSent time.Time
	value    float64
}

type alertEngine struct {
	h      *Hub
	mu     sync.Mutex
	states map[alertKey]*alertState
	rules  []*store.Rule
	loaded time.Time
}

func newAlertEngine(h *Hub) *alertEngine {
	return &alertEngine{h: h, states: map[alertKey]*alertState{}}
}

func (e *alertEngine) getRules() []*store.Rule {
	if time.Since(e.loaded) > 10*time.Second {
		e.rules, _ = e.h.st.ListRules()
		e.loaded = time.Now()
	}
	return e.rules
}

func (e *alertEngine) invalidate() {
	e.mu.Lock()
	e.loaded = time.Time{}
	e.mu.Unlock()
}

func ruleApplies(r *store.Rule, dev string) bool {
	var all string
	if json.Unmarshal(r.Devices, &all) == nil {
		return all == "all"
	}
	var ids []string
	_ = json.Unmarshal(r.Devices, &ids)
	for _, id := range ids {
		if id == dev {
			return true
		}
	}
	return false
}

// metricValue extracts a rule's metric from a sample; ok=false if unknown.
func metricValue(metric string, m *proto.Metrics) (float64, bool) {
	switch metric {
	case "temp_cpu":
		if m.TempCPU != nil {
			return *m.TempCPU, true
		}
	case "temp_gpu":
		if m.TempGPU != nil {
			return *m.TempGPU, true
		}
	case "cpu":
		if m.CPU != nil {
			return *m.CPU, true
		}
	case "mem":
		if m.MemTotal > 0 {
			return float64(m.MemUsed) / float64(m.MemTotal) * 100, true
		}
	case "disk":
		best, ok := 0.0, false
		for _, d := range m.Disks {
			if d.Total > 0 {
				p := float64(d.Used) / float64(d.Total) * 100
				if p > best {
					best, ok = p, true
				}
			}
		}
		return best, ok
	case "battery":
		if m.Battery != nil {
			if m.Battery.Charging {
				return 100, true // charging never counts as low
			}
			return m.Battery.Pct, true
		}
	}
	return 0, false
}

func (e *alertEngine) onMetrics(dev string, m *proto.Metrics) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, r := range e.getRules() {
		if !r.Enabled || !ruleApplies(r, dev) {
			continue
		}
		v, ok := metricValue(r.Metric, m)
		if !ok {
			continue
		}
		cond := (r.Op == ">" && v > r.Threshold) || (r.Op == "<" && v < r.Threshold)
		e.evaluate(r, dev, cond, v)
	}
}

// onStatus handles online/offline/asleep transitions.
func (e *alertEngine) onStatus(dev, status string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, r := range e.getRules() {
		if !r.Enabled || !ruleApplies(r, dev) {
			continue
		}
		switch r.Metric {
		case "offline":
			if status == "online" {
				e.evaluate(r, dev, false, 0)
			}
			// offline duration is checked by loop()
		case "online":
			if status == "online" {
				e.fireOnce(r, dev, "is back online")
			}
		case "asleep":
			if status == "asleep" {
				e.fireOnce(r, dev, "went to sleep")
			}
		}
	}
}

// onEvent handles instantaneous events (remote session started).
func (e *alertEngine) onEvent(dev, metric, detail string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, r := range e.getRules() {
		if r.Enabled && r.Metric == metric && ruleApplies(r, dev) {
			e.fireOnce(r, dev, detail)
		}
	}
}

// loop checks time-based rules (offline for N minutes).
func (e *alertEngine) loop() {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-e.h.srvCtx.Done():
			return
		case <-t.C:
		}
		e.h.mu.RLock()
		type dv struct {
			id, status string
			last       int64
			wakeOnly   bool
		}
		var devs []dv
		for _, d := range e.h.devices {
			devs = append(devs, dv{d.ID, d.Status, d.LastSeen, d.WakeOnly})
		}
		e.h.mu.RUnlock()
		e.mu.Lock()
		for _, r := range e.getRules() {
			if !r.Enabled || r.Metric != "offline" {
				continue
			}
			for _, d := range devs {
				if !ruleApplies(r, d.id) || d.wakeOnly || !e.h.alertsAbout(d.id) {
					continue
				}
				// Sleeping on purpose isn't "offline".
				off := d.status == "offline" && d.last > 0
				mins := time.Since(time.UnixMilli(d.last)).Minutes()
				e.evaluate(r, d.id, off && mins > r.Threshold, mins)
			}
		}
		e.mu.Unlock()
	}
}

// evaluate runs the ok → pending → firing → resolved state machine.
// For value rules, ForSeconds is how long the condition must hold.
func (e *alertEngine) evaluate(r *store.Rule, dev string, cond bool, v float64) {
	k := alertKey{r.ID, dev}
	s := e.states[k]
	if s == nil {
		s = &alertState{}
		e.states[k] = s
	}
	now := time.Now()
	if !cond {
		s.since = time.Time{}
		if s.firing {
			s.firing = false
			if r.NotifyResolved {
				go e.h.deliver(r, dev, "resolved", e.h.describe(r, dev, v, true))
			}
		}
		return
	}
	if s.since.IsZero() {
		s.since = now
	}
	s.value = v
	hold := time.Duration(r.ForSeconds) * time.Second
	if r.Metric == "offline" {
		hold = 0 // threshold already is the duration
	}
	if !s.firing && now.Sub(s.since) >= hold {
		if now.Sub(s.lastSent) < 15*time.Minute {
			s.firing = true // cooldown: mark firing but don't spam
			return
		}
		s.firing = true
		s.lastSent = now
		go e.h.deliver(r, dev, "firing", e.h.describe(r, dev, v, false))
	}
}

func (e *alertEngine) fireOnce(r *store.Rule, dev, detail string) {
	name := e.h.deviceName(dev)
	go e.h.deliver(r, dev, "firing", notify.Message{Title: emoji(r.Metric) + " " + name + " " + detail})
}

func emoji(metric string) string {
	return map[string]string{"offline": "🔌", "temp_cpu": "🔥", "temp_gpu": "🔥", "disk": "💾", "battery": "🪫", "session": "🖥️", "online": "✅", "asleep": "🌙", "cpu": "📈", "mem": "📈"}[metric]
}

func (h *Hub) deviceName(id string) string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if d := h.devices[id]; d != nil {
		return d.Name
	}
	return "A device"
}

func (h *Hub) describe(r *store.Rule, dev string, v float64, resolved bool) notify.Message {
	name := h.deviceName(dev)
	dur := ""
	if r.ForSeconds >= 60 {
		dur = fmt.Sprintf(" for %d min", r.ForSeconds/60)
	}
	var t string
	switch r.Metric {
	case "offline":
		if resolved {
			t = name + " is back online"
		} else {
			t = fmt.Sprintf("%s has been offline for %.0f min", name, v)
		}
	case "temp_cpu", "temp_gpu":
		part := map[string]string{"temp_cpu": "CPU", "temp_gpu": "GPU"}[r.Metric]
		if resolved {
			t = fmt.Sprintf("%s has cooled down: %s %.0f °C", name, part, v)
		} else {
			t = fmt.Sprintf("%s is running hot: %s %.0f °C%s", name, part, v, dur)
		}
	case "disk":
		if resolved {
			t = name + " has enough disk space again"
		} else {
			t = fmt.Sprintf("%s's disk is %.0f%% full", name, v)
		}
	case "battery":
		if resolved {
			t = name + " is charged again"
		} else {
			t = fmt.Sprintf("%s's battery is low: %.0f%% and not charging", name, v)
		}
	default:
		if resolved {
			t = fmt.Sprintf("%s: %s is back to normal", name, r.Name)
		} else {
			t = fmt.Sprintf("%s: %s (%.0f)", name, r.Name, v)
		}
	}
	prefix := emoji(r.Metric)
	if resolved {
		prefix = "✅"
	}
	return notify.Message{Title: prefix + " " + t}
}

func inQuietHours(q QuietHours, now time.Time) bool {
	if !q.Enabled {
		return false
	}
	parse := func(s string) int {
		var hh, mm int
		fmt.Sscanf(s, "%d:%d", &hh, &mm)
		return hh*60 + mm
	}
	s, e, n := parse(q.Start), parse(q.End), now.Hour()*60+now.Minute()
	if s <= e {
		return n >= s && n < e
	}
	return n >= s || n < e
}

// deliver records an alert event and sends it to the rule's channels.
func (h *Hub) deliver(r *store.Rule, dev, state string, m notify.Message) {
	m.Link = h.DashboardURL() + "/#/devices/" + dev
	ev := &store.AlertEvent{RuleID: r.ID, DeviceID: dev, State: state, Message: m.Title}
	h.st.AddAlertEvent(ev)
	h.broadcastDeviceEvent(dev, "alert", ev)
	if inQuietHours(h.settings().QuietHours, time.Now()) && r.Metric != "session" {
		h.st.SetAlertDelivered(ev.ID, "quiet hours")
		return
	}
	chans, _ := h.st.ListChannels()
	var sent []string
	for _, c := range chans {
		if !c.Enabled {
			continue
		}
		if len(r.Channels) > 0 && !contains(r.Channels, c.ID) {
			continue
		}
		cfg := h.openChannel(c)
		if err := notify.Send(c.Kind, cfg, m); err != nil {
			logf("alert to %s failed: %v", c.Name, err)
			sent = append(sent, c.Name+": failed")
		} else {
			sent = append(sent, c.Name)
		}
	}
	h.st.SetAlertDelivered(ev.ID, strings.Join(sent, ", "))
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

var secretFields = map[string]bool{"botToken": true, "webhookUrl": true}

func (h *Hub) openChannel(c *store.Channel) map[string]string {
	out := map[string]string{}
	for k, v := range c.Config {
		if secretFields[k] {
			out[k] = h.box.open(v)
		} else {
			out[k] = v
		}
	}
	return out
}

// redacted hides secrets from the dashboard.
func redacted(c *store.Channel) *store.Channel {
	cp := *c
	cp.Config = map[string]string{}
	for k, v := range c.Config {
		if secretFields[k] {
			if v != "" {
				cp.Config[k] = "••••••••"
			}
		} else {
			cp.Config[k] = v
		}
	}
	return &cp
}

// ---- API ----

func (h *Hub) apiRules(w http.ResponseWriter, r *http.Request) {
	rs, err := h.st.ListRules()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, rs)
}

func (h *Hub) apiSaveRule(w http.ResponseWriter, r *http.Request) {
	if !ctxOf(r).isAdmin() {
		writeErr(w, errForbidden)
		return
	}
	var in store.Rule
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if id := r.PathValue("id"); id != "" {
		in.ID = id
		rs, _ := h.st.ListRules()
		for _, x := range rs {
			if x.ID == id {
				in.Builtin = x.Builtin
				if x.Builtin != "" {
					in.Metric = x.Metric
				}
			}
		}
	} else {
		in.ID = secure.RandomID()
		in.Builtin = ""
	}
	valid := map[string]bool{"offline": true, "temp_cpu": true, "temp_gpu": true, "disk": true, "battery": true, "cpu": true, "mem": true, "session": true, "online": true, "asleep": true}
	if !valid[in.Metric] || (in.Op != ">" && in.Op != "<" && in.Op != "=") {
		writeErr(w, errf(400, "bad_rule", "That alert rule isn't complete.", ""))
		return
	}
	if strings.TrimSpace(in.Name) == "" {
		in.Name = in.Metric
	}
	if in.ForSeconds < 0 || in.ForSeconds > 86400 {
		in.ForSeconds = 60
	}
	if err := h.st.SaveRule(&in); err != nil {
		writeErr(w, err)
		return
	}
	h.alerts.invalidate()
	h.audit(r, "", "alerts.rule", in.Name)
	writeJSON(w, 200, in)
}

func (h *Hub) apiDeleteRule(w http.ResponseWriter, r *http.Request) {
	if !ctxOf(r).isAdmin() {
		writeErr(w, errForbidden)
		return
	}
	_ = h.st.DeleteRule(r.PathValue("id"))
	h.alerts.invalidate()
	h.audit(r, "", "alerts.rule_delete", "")
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (h *Hub) apiChannels(w http.ResponseWriter, r *http.Request) {
	cs, err := h.st.ListChannels()
	if err != nil {
		writeErr(w, err)
		return
	}
	out := make([]*store.Channel, 0, len(cs))
	for _, c := range cs {
		out = append(out, redacted(c))
	}
	writeJSON(w, 200, out)
}

func (h *Hub) apiSaveChannel(w http.ResponseWriter, r *http.Request) {
	if !ctxOf(r).isAdmin() {
		writeErr(w, errForbidden)
		return
	}
	var in store.Channel
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if in.Kind != "telegram" && in.Kind != "discord" {
		writeErr(w, errf(400, "bad_kind", "Pick Telegram or Discord.", ""))
		return
	}
	var old *store.Channel
	if id := r.PathValue("id"); id != "" {
		in.ID = id
		old, _ = h.st.ChannelByID(id)
	} else {
		in.ID = secure.RandomID()
	}
	cfg := map[string]string{}
	for k, v := range in.Config {
		if secretFields[k] {
			if v == "••••••••" && old != nil {
				cfg[k] = old.Config[k] // unchanged
			} else {
				cfg[k] = h.box.seal(strings.TrimSpace(v))
			}
		} else {
			cfg[k] = strings.TrimSpace(v)
		}
	}
	in.Config = cfg
	if strings.TrimSpace(in.Name) == "" {
		in.Name = map[string]string{"telegram": "Telegram", "discord": "Discord"}[in.Kind]
	}
	if old != nil {
		in.CreatedAt = old.CreatedAt
	}
	if err := h.st.SaveChannel(&in); err != nil {
		writeErr(w, err)
		return
	}
	h.audit(r, "", "alerts.channel", in.Name)
	writeJSON(w, 200, redacted(&in))
}

func (h *Hub) apiDeleteChannel(w http.ResponseWriter, r *http.Request) {
	if !ctxOf(r).isAdmin() {
		writeErr(w, errForbidden)
		return
	}
	_ = h.st.DeleteChannel(r.PathValue("id"))
	h.audit(r, "", "alerts.channel_delete", "")
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// POST /api/alerts/channels/{id}/test
func (h *Hub) apiTestChannel(w http.ResponseWriter, r *http.Request) {
	c, err := h.st.ChannelByID(r.PathValue("id"))
	if err != nil {
		writeErr(w, errNotFound)
		return
	}
	m := notify.Message{Title: "👋 Test from Rouse", Text: "Alerts from " + h.settings().Name + " will arrive here.", Link: h.DashboardURL()}
	if err := notify.Send(c.Kind, h.openChannel(c), m); err != nil {
		writeErr(w, errf(502, "send_failed", err.Error(), "Check the details and that the Hub has internet access."))
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// POST /api/alerts/telegram/chats {botToken}
func (h *Hub) apiTelegramChats(w http.ResponseWriter, r *http.Request) {
	var in struct{ BotToken string }
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	chats, err := notify.TelegramChats(strings.TrimSpace(in.BotToken))
	if err != nil {
		writeErr(w, errf(502, "telegram", err.Error(), ""))
		return
	}
	writeJSON(w, 200, chats)
}

// GET /api/alerts/history?before=
func (h *Hub) apiAlertHistory(w http.ResponseWriter, r *http.Request) {
	var before int64
	fmt.Sscan(r.URL.Query().Get("before"), &before)
	evs, err := h.st.ListAlertEvents(before, 50)
	if err != nil {
		writeErr(w, err)
		return
	}
	c := ctxOf(r)
	out := []*store.AlertEvent{}
	h.mu.RLock()
	for _, e := range evs {
		if d := h.devices[e.DeviceID]; d == nil || c.Rights[d.GroupID]&store.RView != 0 {
			out = append(out, e)
		}
	}
	h.mu.RUnlock()
	writeJSON(w, 200, out)
}
