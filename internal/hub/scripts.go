package hub

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/yozway/rouse/internal/proto"
	"github.com/yozway/rouse/internal/secure"
	"github.com/yozway/rouse/internal/store"
)

func (h *Hub) apiScripts(w http.ResponseWriter, r *http.Request) {
	ss, err := h.st.ListScripts()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, ss)
}

func (h *Hub) apiSaveScript(w http.ResponseWriter, r *http.Request) {
	c := ctxOf(r)
	if c.User.Role == store.RoleViewer {
		writeErr(w, errForbidden)
		return
	}
	var in store.Script
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.Body) == "" {
		writeErr(w, errf(400, "incomplete", "Give the script a name and some commands.", ""))
		return
	}
	if len(in.Body) > 64<<10 {
		writeErr(w, errf(400, "too_big", "Scripts can be up to 64 KB.", ""))
		return
	}
	if id := r.PathValue("id"); id != "" {
		old, err := h.st.ScriptByID(id)
		if err != nil {
			writeErr(w, errNotFound)
			return
		}
		in.ID, in.CreatedAt = id, old.CreatedAt
	} else {
		in.ID = secure.RandomID()
	}
	if in.Shell == "" {
		in.Shell = "auto"
	}
	if err := h.st.SaveScript(&in); err != nil {
		writeErr(w, err)
		return
	}
	h.audit(r, "", "script.save", in.Name)
	writeJSON(w, 200, in)
}

func (h *Hub) apiDeleteScript(w http.ResponseWriter, r *http.Request) {
	if ctxOf(r).User.Role == store.RoleViewer {
		writeErr(w, errForbidden)
		return
	}
	_ = h.st.DeleteScript(r.PathValue("id"))
	h.audit(r, "", "script.delete", "")
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// POST /api/scripts/run {scriptId | name+body+shell, devices[], timeout}
func (h *Hub) apiRunScript(w http.ResponseWriter, r *http.Request) {
	c := ctxOf(r)
	var in struct {
		ScriptID string   `json:"scriptId"`
		Name     string   `json:"name"`
		Body     string   `json:"body"`
		Shell    string   `json:"shell"`
		Devices  []string `json:"devices"`
		Timeout  int      `json:"timeout"`
		PIN      string   `json:"pin"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if err := h.checkPIN(r, "terminal", in.PIN); err != nil {
		writeErr(w, err)
		return
	}
	if in.ScriptID != "" {
		sc, err := h.st.ScriptByID(in.ScriptID)
		if err != nil {
			writeErr(w, errNotFound)
			return
		}
		in.Name, in.Body, in.Shell = sc.Name, sc.Body, sc.Shell
	}
	if strings.TrimSpace(in.Body) == "" || len(in.Devices) == 0 {
		writeErr(w, errf(400, "incomplete", "Pick at least one device and a command.", ""))
		return
	}
	if in.Name == "" {
		in.Name = trunc(strings.SplitN(strings.TrimSpace(in.Body), "\n", 2)[0], 60)
	}
	h.mu.RLock()
	var targets []store.Device
	for _, id := range in.Devices {
		d := h.devices[id]
		if d == nil || c.Rights[d.GroupID]&store.RScripts == 0 {
			h.mu.RUnlock()
			writeErr(w, errForbidden)
			return
		}
		targets = append(targets, *d)
	}
	h.mu.RUnlock()
	run := &store.ScriptRun{ID: secure.RandomID(), ScriptID: in.ScriptID, Name: in.Name, UserName: displayName(c.User), TS: time.Now().UnixMilli(), Results: map[string]*store.RunResult{}}
	for _, d := range targets {
		run.Results[d.ID] = &store.RunResult{DeviceName: d.Name, State: "pending"}
	}
	_ = h.st.SaveRun(run)
	for _, d := range targets {
		h.audit(r, d.ID, "script.run", in.Name)
	}
	go h.executeRun(run, targets, in.Shell, in.Body, in.Timeout)
	writeJSON(w, 200, run)
}

func (h *Hub) executeRun(run *store.ScriptRun, targets []store.Device, shell, body string, timeout int) {
	if timeout <= 0 || timeout > 1800 {
		timeout = 300
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	update := func(id string, f func(*store.RunResult)) {
		mu.Lock()
		f(run.Results[id])
		_ = h.st.SaveRun(run)
		cp := *run
		mu.Unlock()
		h.broadcastAll("script_run", &cp)
	}
	for _, d := range targets {
		wg.Add(1)
		go func(d store.Device) {
			defer wg.Done()
			a := h.agent(d.ID)
			if a == nil && !(d.PeerURL != "" && h.online(d.ID)) {
				update(d.ID, func(r *store.RunResult) { r.State, r.Error = "offline", "Device is offline" })
				return
			}
			sh := shell
			if sh == "auto" || sh == "" {
				if d.Platform == "windows" {
					sh = "powershell"
				} else {
					sh = "sh"
				}
			}
			update(d.ID, func(r *store.RunResult) { r.State = "running" })
			var res proto.Result
			var err error
			if a != nil {
				res, err = a.call(proto.Command{Action: "exec", Shell: sh, Script: body, Timeout: timeout, User: run.UserName}, time.Duration(timeout+45)*time.Second)
			} else {
				res.Output, res.Code, res.Error, err = h.peerExec(&d, sh, body, timeout, run.UserName)
			}
			update(d.ID, func(r *store.RunResult) {
				if err != nil {
					r.State, r.Error = "error", err.Error()
					return
				}
				r.Output, r.Code = res.Output, res.Code
				if res.Error != "" {
					r.State, r.Error = "error", res.Error
				} else {
					r.State = "done"
				}
			})
		}(d)
	}
	wg.Wait()
}

func (h *Hub) apiRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := h.st.ListRuns(50)
	if err != nil {
		writeErr(w, err)
		return
	}
	c := ctxOf(r)
	if c.isAdmin() {
		writeJSON(w, 200, runs)
		return
	}
	// Only show results for devices the caller can see.
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := []*store.ScriptRun{}
	for _, run := range runs {
		res := map[string]*store.RunResult{}
		for id, rr := range run.Results {
			if d := h.devices[id]; d != nil && c.Rights[d.GroupID]&store.RView != 0 {
				res[id] = rr
			}
		}
		if len(res) > 0 {
			run.Results = res
			out = append(out, run)
		}
	}
	writeJSON(w, 200, out)
}

// ---- schedules ----

func (h *Hub) apiSchedules(w http.ResponseWriter, r *http.Request) {
	ss, err := h.st.ListSchedules()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, ss)
}

func (h *Hub) apiSaveSchedule(w http.ResponseWriter, r *http.Request) {
	c := ctxOf(r)
	if c.User.Role == store.RoleViewer {
		writeErr(w, errForbidden)
		return
	}
	var in store.Schedule
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	right := map[string]int{"wake": store.RWake, "sleep": store.RPower, "shutdown": store.RPower, "restart": store.RPower, "lock": store.RPower, "script": store.RScripts}[in.Action]
	if right == 0 {
		writeErr(w, errf(400, "bad_action", "Pick what should happen.", ""))
		return
	}
	var hh, mm int
	if n, _ := fmt.Sscanf(in.At, "%d:%d", &hh, &mm); n != 2 || hh < 0 || hh > 23 || mm < 0 || mm > 59 {
		writeErr(w, errf(400, "bad_time", "Use a time like 18:00.", ""))
		return
	}
	in.At = fmt.Sprintf("%02d:%02d", hh, mm)
	if len(in.Devices) == 0 || in.Days&127 == 0 {
		writeErr(w, errf(400, "incomplete", "Pick at least one device and one day.", ""))
		return
	}
	h.mu.RLock()
	for _, id := range in.Devices {
		d := h.devices[id]
		if d == nil || c.Rights[d.GroupID]&right == 0 {
			h.mu.RUnlock()
			writeErr(w, errForbidden)
			return
		}
	}
	h.mu.RUnlock()
	if id := r.PathValue("id"); id != "" {
		// Editing: only the person who made it (or an admin) may change it.
		if !c.isAdmin() {
			ss, _ := h.st.ListSchedules()
			for _, s := range ss {
				if s.ID == id && s.CreatedBy != displayName(c.User) {
					writeErr(w, errForbidden)
					return
				}
			}
		}
		in.ID = id
	} else {
		in.ID = secure.RandomID()
	}
	in.CreatedBy = displayName(c.User)
	if strings.TrimSpace(in.Name) == "" {
		in.Name = strings.ToUpper(in.Action[:1]) + in.Action[1:] + " at " + in.At
	}
	if err := h.st.SaveSchedule(&in); err != nil {
		writeErr(w, err)
		return
	}
	h.audit(r, "", "schedule.save", in.Name)
	writeJSON(w, 200, in)
}

func (h *Hub) apiDeleteSchedule(w http.ResponseWriter, r *http.Request) {
	if ctxOf(r).User.Role == store.RoleViewer {
		writeErr(w, errForbidden)
		return
	}
	_ = h.st.DeleteSchedule(r.PathValue("id"))
	h.audit(r, "", "schedule.delete", "")
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// scheduler fires due schedules (Hub local time).
func (h *Hub) scheduler() {
	t := time.NewTicker(20 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-h.srvCtx.Done():
			return
		case <-t.C:
		}
		now := time.Now()
		hm := now.Format("15:04")
		ss, _ := h.st.ListSchedules()
		for _, s := range ss {
			if !s.Enabled || s.At != hm || s.Days&(1<<uint(now.Weekday())) == 0 {
				continue
			}
			if time.Since(time.UnixMilli(s.LastRun)) < 90*time.Second {
				continue
			}
			s.LastRun = now.UnixMilli()
			_ = h.st.SaveSchedule(s)
			go h.runSchedule(s)
		}
	}
}

func (h *Hub) runSchedule(s *store.Schedule) {
	for _, id := range s.Devices {
		h.mu.RLock()
		d := h.devices[id]
		var cp store.Device
		if d != nil {
			cp = *d
		}
		h.mu.RUnlock()
		if d == nil {
			continue
		}
		var err error
		switch s.Action {
		case "wake":
			if !h.online(id) {
				_, _, err = h.wake(&cp)
			}
		case "script":
			sc, e := h.st.ScriptByID(s.ScriptID)
			if e != nil {
				err = e
				break
			}
			run := &store.ScriptRun{ID: secure.RandomID(), ScriptID: sc.ID, Name: sc.Name + " (scheduled)", UserName: "Schedule: " + s.Name, TS: time.Now().UnixMilli(),
				Results: map[string]*store.RunResult{id: {DeviceName: cp.Name, State: "pending"}}}
			h.executeRun(run, []store.Device{cp}, sc.Shell, sc.Body, 300)
		default:
			a := h.agent(id)
			if a == nil && cp.PeerURL != "" && h.online(id) {
				err = h.peerDo(cp.PeerURL, "POST", "/api/devices/"+id+"/power", map[string]string{"op": s.Action}, nil)
				break
			}
			if a == nil {
				err = errOffline
				break
			}
			res, e := a.call(proto.Command{Action: "power", Op: s.Action, User: "Schedule: " + s.Name}, 45*time.Second)
			if e != nil {
				err = e
			} else if !res.OK {
				err = fmt.Errorf("%s", res.Error)
			}
		}
		result := "ok"
		detail := "Schedule: " + s.Name
		if err != nil {
			result = "failed"
			detail += " (" + err.Error() + ")"
		}
		a := &store.Activity{DeviceID: id, DeviceName: cp.Name, Action: "schedule." + s.Action, Detail: detail, Result: result, UserName: s.CreatedBy}
		h.st.AddActivity(a)
		h.broadcastActivity(a)
	}
}

// GET /api/activity?before=&device=&user=&action=
func (h *Hub) apiActivity(w http.ResponseWriter, r *http.Request) {
	c := ctxOf(r)
	q := r.URL.Query()
	var before int64
	fmt.Sscan(q.Get("before"), &before)
	f := store.ActivityFilter{Before: before, DeviceID: q.Get("device"), UserID: q.Get("user"), Action: q.Get("action"), Limit: 50}
	if !c.isAdmin() {
		vis := map[string]bool{}
		h.mu.RLock()
		for id, d := range h.devices {
			if c.Rights[d.GroupID]&store.RView != 0 {
				vis[id] = true
			}
		}
		h.mu.RUnlock()
		f.Devices = vis
	}
	as, err := h.st.ListActivity(f)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, as)
}
