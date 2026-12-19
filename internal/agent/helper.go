package agent

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"os/user"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yozway/rouse/internal/desktop"
	"github.com/yozway/rouse/internal/proto"
	"github.com/yozway/rouse/internal/secure"
)

// ctl is a control-channel message between the service and a helper.
type ctl struct {
	T        string         `json:"t"`
	ID       string         `json:"id,omitempty"`
	User     string         `json:"user,omitempty"`
	Kind     string         `json:"kind,omitempty"`
	Text     string         `json:"text,omitempty"`
	From     string         `json:"from,omitempty"`
	OK       bool           `json:"ok,omitempty"`
	Error    string         `json:"error,omitempty"`
	Sessions []SessionInfo  `json:"sessions,omitempty"`
	Privacy  *proto.Privacy `json:"privacy,omitempty"`
	State    string         `json:"state,omitempty"`
	Hub      string         `json:"hub,omitempty"`
	ReadOnly bool           `json:"readOnly,omitempty"`
	Name     string         `json:"name,omitempty"`
}

// ---------------- service side ----------------

// helperUI is the UI provided by a connected session helper.
type helperUI struct {
	a       *Agent
	mux     *desktop.Mux
	ctl     *desktop.MuxConn
	user    string
	mu      sync.Mutex
	waiters map[string]chan ctl
	nextCh  atomic.Uint32
	avail   atomic.Value // [2]string{"1"/"0", note}
}

func (h *helperUI) send(m ctl) error {
	b, _ := json.Marshal(m)
	return h.ctl.WriteMessage(false, b)
}

func (h *helperUI) call(m ctl, timeout time.Duration) (ctl, error) {
	m.ID = secure.RandomID()
	ch := make(chan ctl, 1)
	h.mu.Lock()
	h.waiters[m.ID] = ch
	h.mu.Unlock()
	defer func() { h.mu.Lock(); delete(h.waiters, m.ID); h.mu.Unlock() }()
	if err := h.send(m); err != nil {
		return ctl{}, err
	}
	select {
	case r := <-ch:
		return r, nil
	case <-time.After(timeout):
		return ctl{}, errors.New("timeout")
	case <-h.mux.Done():
		return ctl{}, errors.New("helper gone")
	}
}

func (h *helperUI) Consent(user, kind string) bool {
	r, err := h.call(ctl{T: "consent", User: user, Kind: kind}, 35*time.Second)
	return err == nil && r.OK
}
func (h *helperUI) Message(from, text string) { _ = h.send(ctl{T: "message", From: from, Text: text}) }
func (h *helperUI) Indicator(s []SessionInfo) {
	if s == nil {
		s = []SessionInfo{}
	}
	_ = h.send(ctl{T: "indicator", Sessions: s})
}
func (h *helperUI) Lock() error {
	r, err := h.call(ctl{T: "lock"}, 10*time.Second)
	if err != nil {
		return err
	}
	if !r.OK {
		return errors.New(r.Error)
	}
	return nil
}
func (h *helperUI) DesktopAvailable() (bool, string) {
	if v, ok := h.avail.Load().([2]string); ok {
		return v[0] == "1", v[1]
	}
	return false, "The Rouse helper is starting."
}
func (h *helperUI) Desktop(c desktop.Conn, opt desktop.Options) error {
	id := h.nextCh.Add(1) + 1
	payload, _ := json.Marshal(ctl{T: "desktop", ReadOnly: opt.ReadOnly})
	hc, err := h.mux.Open(id, payload)
	if err != nil {
		return err
	}
	return pipeConns(c, hc)
}

// pipeConns copies messages both ways until either side closes.
func pipeConns(a, b desktop.Conn) error {
	done := make(chan error, 2)
	cp := func(dst, src desktop.Conn) {
		for {
			bin, data, err := src.ReadMessage()
			if err != nil {
				done <- err
				return
			}
			if err := dst.WriteMessage(bin, data); err != nil {
				done <- err
				return
			}
		}
	}
	go cp(a, b)
	go cp(b, a)
	err := <-done
	a.Close()
	b.Close()
	return err
}

// ServeHelpers accepts session helpers (service mode). The newest helper
// becomes the UI; when it disconnects the previous one (or NoUI) returns.
func (a *Agent) ServeHelpers() error {
	l, err := listenHelper()
	if err != nil {
		return err
	}
	var mu sync.Mutex
	var stack []*helperUI
	go func() {
		<-a.stop
		l.Close()
	}()
	for {
		c, err := l.Accept()
		if err != nil {
			return err
		}
		go func(c net.Conn) {
			h := &helperUI{a: a, mux: desktop.NewMux(c), waiters: map[string]chan ctl{}}
			h.nextCh.Store(100)
			h.ctl = h.mux.Chan(0)
			go h.mux.Run()
			// read control messages
			first := true
			for {
				_, data, err := h.ctl.ReadMessage()
				if err != nil {
					break
				}
				var m ctl
				if json.Unmarshal(data, &m) != nil {
					continue
				}
				if first && m.T == "hello" {
					first = false
					h.user = m.User
					h.avail.Store([2]string{boolStr(m.OK), m.Text})
					mu.Lock()
					stack = append(stack, h)
					mu.Unlock()
					a.SetUI(h)
					st, detail := a.State()
					p := a.Cfg.Privacy
					h.send(ctl{T: "state", State: st, Error: detail, Hub: a.HubHost(), Privacy: &p, Name: a.Cfg.Name})
					h.Indicator(a.Sessions())
					log.Printf("session helper connected for %s", m.User)
					continue
				}
				a.helperMessage(h, m)
			}
			h.mux.Close()
			mu.Lock()
			for i, x := range stack {
				if x == h {
					stack = append(stack[:i], stack[i+1:]...)
					break
				}
			}
			var next UI = NoUI{}
			if len(stack) > 0 {
				next = stack[len(stack)-1]
			}
			mu.Unlock()
			if a.getUI() == UI(h) {
				a.SetUI(next)
			}
			log.Printf("session helper for %s disconnected", h.user)
		}(c)
	}
}

func boolStr(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func (a *Agent) helperMessage(h *helperUI, m ctl) {
	switch m.T {
	case "reply":
		h.mu.Lock()
		ch := h.waiters[m.ID]
		h.mu.Unlock()
		if ch != nil {
			ch <- m
		}
	case "avail":
		h.avail.Store([2]string{boolStr(m.OK), m.Text})
		a.sendHello()
	case "privacy":
		if m.Privacy != nil {
			_ = a.SetLocalPrivacy(*m.Privacy)
		}
	case "end":
		a.EndSession(m.ID)
	case "end_all":
		a.EndAll()
	case "chat":
		a.SendChat(m.Text)
	case "cad":
		if CADHook != nil {
			CADHook()
		}
	}
}

// CADHook performs Ctrl+Alt+Del from the service (Windows).
var CADHook func()

// BroadcastState tells helpers the hub link state (tray tooltip).
func (a *Agent) BroadcastState() {
	if h, ok := a.getUI().(*helperUI); ok {
		st, detail := a.State()
		p := a.Cfg.Privacy
		h.send(ctl{T: "state", State: st, Error: detail, Hub: a.HubHost(), Privacy: &p, Name: a.Cfg.Name})
	}
}

// ---------------- helper side ----------------

// Tray is implemented per platform by the helper's tray icon.
type Tray interface {
	SetState(state, hub, name string, p proto.Privacy)
	SetSessions(s []SessionInfo)
}

// HelperClient is the session helper process.
type HelperClient struct {
	// Dial connects to the service; nil means the normal session-helper pipe.
	Dial func() (net.Conn, error)
	UI   *LocalUI
	Tray Tray
	mux  *desktop.Mux
	ctl  *desktop.MuxConn
	wmu  sync.Mutex
}

func (hc *HelperClient) send(m ctl) {
	if hc.ctl == nil {
		return
	}
	b, _ := json.Marshal(m)
	_ = hc.ctl.WriteMessage(false, b)
}

// SetPrivacy sends a privacy change to the service (tray toggles).
func (hc *HelperClient) SetPrivacy(p proto.Privacy) { hc.send(ctl{T: "privacy", Privacy: &p}) }

// EndSession / EndAll end sessions from the tray.
func (hc *HelperClient) EndSession(id string) { hc.send(ctl{T: "end", ID: id}) }
func (hc *HelperClient) EndAll()              { hc.send(ctl{T: "end_all"}) }

// Reply sends a chat reply typed by the person at the device.
func (hc *HelperClient) Reply() {
	if t := askText("Reply with Rouse", "Type a message for the person helping you:"); t != "" {
		hc.send(ctl{T: "chat", Text: t})
	}
}

// Run connects to the service and serves requests forever.
func (hc *HelperClient) Run() {
	desktop.RequestPermissions()
	// Find the H.264 encoder now, not when the first session starts (that
	// test runs ffmpeg a few times and made the first seconds stutter).
	go desktop.H264Available()
	if CADHook == nil {
		desktop.CADHook = func() { hc.send(ctl{T: "cad"}) }
	}
	dial := hc.Dial
	if dial == nil {
		dial = dialHelper
	}
	for {
		c, err := dial()
		if err != nil {
			if hc.Tray != nil {
				hc.Tray.SetState("offline", "", "", proto.Privacy{})
			}
			time.Sleep(3 * time.Second)
			continue
		}
		hc.serve(c)
		time.Sleep(time.Second)
	}
}

func (hc *HelperClient) serve(c io.ReadWriteCloser) {
	hc.mux = desktop.NewMux(c)
	hc.ctl = hc.mux.Chan(0)
	hc.mux.OnOpen = func(id uint32, payload []byte, ch *desktop.MuxConn) {
		var m ctl
		_ = json.Unmarshal(payload, &m)
		if m.T == "desktop" {
			_ = desktop.Serve(ch, desktop.Options{ReadOnly: m.ReadOnly})
			ch.Close()
		}
	}
	go hc.mux.Run()
	name := ""
	if u, err := user.Current(); err == nil {
		name = u.Username
	}
	ok, note := desktop.Available()
	hc.send(ctl{T: "hello", User: name, OK: ok, Text: note})
	go func() { // re-check availability (permissions granted later, display changed)
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		last := ok
		for {
			select {
			case <-hc.mux.Done():
				return
			case <-t.C:
				ok, note := desktop.Available()
				if ok != last {
					last = ok
					hc.send(ctl{T: "avail", OK: ok, Text: note})
				}
			}
		}
	}()
	for {
		_, data, err := hc.ctl.ReadMessage()
		if err != nil {
			return
		}
		var m ctl
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		switch m.T {
		case "consent":
			go func(m ctl) {
				hc.send(ctl{T: "reply", ID: m.ID, OK: hc.UI.Consent(m.User, m.Kind)})
			}(m)
		case "message":
			hc.UI.Message(m.From, m.Text)
		case "indicator":
			hc.UI.Indicator(m.Sessions)
			if hc.Tray != nil {
				hc.Tray.SetSessions(m.Sessions)
			}
		case "lock":
			err := hc.UI.Lock()
			r := ctl{T: "reply", ID: m.ID, OK: err == nil}
			if err != nil {
				r.Error = err.Error()
			}
			hc.send(r)
		case "state":
			if hc.Tray != nil && m.Privacy != nil {
				hc.Tray.SetState(m.State, m.Hub, m.Name, *m.Privacy)
			}
		}
	}
}

// ServeScreenHelpers accepts the SYSTEM screen helper on Windows. It can see
// and control the sign-in and lock screens, which a helper running as the
// signed-in person can't, so remote desktop prefers it. Prompts and the tray
// still go through the person's own session helper.
func (a *Agent) ServeScreenHelpers() error {
	l, err := listenScreenHelper()
	if err != nil {
		return err
	}
	go func() {
		<-a.stop
		l.Close()
	}()
	for {
		c, err := l.Accept()
		if err != nil {
			return err
		}
		go func(c net.Conn) {
			h := &helperUI{a: a, mux: desktop.NewMux(c), waiters: map[string]chan ctl{}}
			h.nextCh.Store(100)
			h.ctl = h.mux.Chan(0)
			go h.mux.Run()
			for {
				_, data, err := h.ctl.ReadMessage()
				if err != nil {
					break
				}
				var m ctl
				if json.Unmarshal(data, &m) != nil {
					continue
				}
				switch m.T {
				case "hello":
					h.user = "SYSTEM"
					h.avail.Store([2]string{boolStr(m.OK), m.Text})
					a.screen.Store(h)
					a.sendHello()
					log.Printf("screen helper connected")
				case "avail":
					h.avail.Store([2]string{boolStr(m.OK), m.Text})
					a.sendHello()
				case "cad":
					a.helperMessage(h, m)
				}
			}
			h.mux.Close()
			if a.screen.CompareAndSwap(h, nil) {
				a.sendHello()
			}
			log.Printf("screen helper disconnected")
		}(c)
	}
}

// desktopUI picks who serves remote desktop: the screen helper when it's
// connected and working, otherwise the person's session helper.
func (a *Agent) desktopUI() UI {
	if h := a.screen.Load(); h != nil {
		if ok, _ := h.DesktopAvailable(); ok {
			return h
		}
	}
	return a.getUI()
}
