package hub

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/yozway/rouse/internal/desktop"
	"github.com/yozway/rouse/internal/files"
	"github.com/yozway/rouse/internal/proto"
	"github.com/yozway/rouse/internal/secure"
	"github.com/yozway/rouse/internal/store"
)

// fakeFleet simulates devices for development and tests (--dev-fake-devices).
type fakeFleet struct {
	h    *Hub
	mu   sync.Mutex
	devs map[string]*fakeDevice
}

type fakeDevice struct {
	f      *fakeFleet
	id     string
	plat   string
	online bool
	t0     time.Time
	gpu    bool
	batt   bool
	dir    string
}

var fakeSpecs = []struct {
	name, plat, os, host string
	gpu, batt            bool
}{
	{"Gaming PC", "windows", "Windows 11 Pro 24H2", "gaming-pc", true, false},
	{"Living-room Pi", "linux", "Raspberry Pi OS 12", "pi", false, false},
	{"MacBook Air", "darwin", "macOS 15.2", "macbook", false, true},
	{"Old Pixel (Hub)", "android", "Android 14", "pixel", false, true},
	{"Office laptop", "linux", "Ubuntu 24.04", "office", false, true},
	{"NAS", "linux", "Debian 12", "nas", false, false},
}

func newFakeFleet(h *Hub, n int) *fakeFleet {
	f := &fakeFleet{h: h, devs: map[string]*fakeDevice{}}
	gs, _ := h.st.ListGroups()
	existing := map[string]*store.Device{}
	for _, d := range h.devices {
		existing[d.Hostname] = d
	}
	for i := 0; i < n && i < len(fakeSpecs); i++ {
		sp := fakeSpecs[i]
		d := existing["fake-"+sp.host]
		if d == nil {
			d = &store.Device{ID: secure.RandomID(), GroupID: gs[0].ID, Name: sp.name, Hostname: "fake-" + sp.host, Platform: sp.plat, OS: sp.os, Arch: "amd64",
				Version: "dev", AllowControl: true, Port: proto.DefaultPort, MACs: []string{fmt.Sprintf("02:00:00:00:00:%02x", i+1)},
				Addresses: proto.Addresses{LAN: []string{fmt.Sprintf("192.168.1.%d", 20+i)}, Subnets: []string{"192.168.1.0/24"}, Tailscale: []string{fmt.Sprintf("100.101.102.%d", 10+i)}},
				Tags:      []string{"demo"}}
			_ = h.st.CreateDevice(d)
			h.devices[d.ID] = d
		}
		pw := []string{"sleep", "restart", "shutdown", "lock"}
		if sp.plat == "android" {
			pw = []string{"lock"}
		}
		d.Capabilities = proto.Capabilities{Desktop: true, Codecs: []string{"jpeg"}, Terminal: true, Files: true, Power: pw, Wake: true, Message: true, GPU: sp.gpu, Battery: sp.batt, Shells: []string{"sh"}}
		d.Details = proto.Details{OS: sp.os, CPUModel: "Simulated CPU", Cores: 8, MemTotal: 16 << 30, Model: "Simulated", User: "demo"}
		d.DevPrivacy = proto.Privacy{AllowControl: true}
		dir := filepath.Join(os.TempDir(), "rouse-fake-"+d.ID)
		_ = os.MkdirAll(filepath.Join(dir, "Documents"), 0o755)
		_ = os.WriteFile(filepath.Join(dir, "Documents", "hello.txt"), []byte("Hello from a simulated device.\n"), 0o644)
		f.devs[d.ID] = &fakeDevice{f: f, id: d.ID, plat: sp.plat, online: i != 2, t0: time.Now(), gpu: sp.gpu, batt: sp.batt, dir: dir}
	}
	return f
}

func (f *fakeFleet) get(id string) *fakeDevice {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.devs[id]
}

func (f *fakeFleet) run() {
	for id, fd := range f.devs {
		if fd.online {
			f.connect(id)
		}
	}
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-f.h.srvCtx.Done():
			return
		case <-t.C:
		}
		f.mu.Lock()
		list := make([]*fakeDevice, 0, len(f.devs))
		for _, d := range f.devs {
			list = append(list, d)
		}
		f.mu.Unlock()
		for _, d := range list {
			if d.online {
				f.h.ingestMetrics(d.id, d.sample())
			}
		}
	}
}

func (f *fakeFleet) connect(id string) {
	ac := &agentConn{h: f.h, id: id, pending: map[string]chan proto.Result{}, closed: make(chan struct{}), fake: f.devs[id]}
	f.h.mu.Lock()
	f.h.agents[id] = ac
	f.h.mu.Unlock()
	f.h.broadcastDevice(id)
	f.h.setOnline(id, true)
}

func (f *fakeFleet) disconnect(id string) {
	f.h.mu.Lock()
	if a := f.h.agents[id]; a != nil {
		close(a.closed)
		delete(f.h.agents, id)
	}
	f.h.mu.Unlock()
	f.h.setOnline(id, false)
}

func (d *fakeDevice) sample() *proto.Metrics {
	t := time.Since(d.t0).Seconds()
	cpu := 18 + 12*math.Sin(t/9) + rand.Float64()*6
	temp := 48 + cpu/3
	m := &proto.Metrics{TS: time.Now().UnixMilli(), CPU: &cpu, MemUsed: uint64((6 + math.Sin(t/30)) * float64(1<<30)), MemTotal: 16 << 30,
		Disks: []proto.Disk{{Mount: "/", Used: 412 << 30, Total: 1000 << 30}}, NetRx: 40000 + rand.Float64()*90000, NetTx: 9000 + rand.Float64()*20000,
		TempCPU: &temp, Uptime: uint64(t) + 86400, Procs: 240}
	if d.gpu {
		g := 30 + 25*math.Sin(t/12)
		gt := 52 + g/4
		m.GPU = &proto.GPU{Name: "Simulated RTX", Pct: &g, MemUsed: 3 << 30, MemTotal: 12 << 30}
		m.TempGPU = &gt
	}
	if d.batt {
		m.Battery = &proto.Battery{Pct: 64 + 10*math.Sin(t/200), Charging: true}
	}
	return m
}

// receive handles hub → fake agent messages.
func (d *fakeDevice) receive(t, id string, v any) error {
	if t != "cmd" {
		return nil
	}
	c, _ := v.(proto.Command)
	res := proto.Result{OK: true}
	switch c.Action {
	case "power":
		switch c.Op {
		case "sleep", "shutdown":
			go func() { time.Sleep(time.Second); d.online = false; d.f.disconnect(d.id) }()
		case "restart":
			go func() {
				time.Sleep(time.Second)
				d.online = false
				d.f.disconnect(d.id)
				time.Sleep(6 * time.Second)
				d.online = true
				d.f.connect(d.id)
			}()
		}
	case "wake":
		// Find the fake device with this MAC and boot it.
		d.f.mu.Lock()
		for _, other := range d.f.devs {
			d.f.h.mu.RLock()
			dev := d.f.h.devices[other.id]
			match := dev != nil && len(dev.MACs) > 0 && dev.MACs[0] == c.MAC
			d.f.h.mu.RUnlock()
			if match && !other.online {
				o := other
				go func() { time.Sleep(8 * time.Second); o.online = true; d.f.connect(o.id) }()
			}
		}
		d.f.mu.Unlock()
	case "probe":
		res.OK = false
	case "exec":
		res.Output = "simulated output for: " + c.Script + "\n"
	}
	go func() {
		a := d.f.h.agent(d.id)
		if a == nil {
			return
		}
		a.pmu.Lock()
		ch := a.pending[id]
		a.pmu.Unlock()
		if ch != nil {
			ch <- res
		}
	}()
	return nil
}

func (d *fakeDevice) serve(kind string, c desktop.Conn, ticket string) {
	if kind == "desktop" {
		old := desktop.Open
		_ = old
		fake := desktop.NewFake()
		desktop.Open = func() (desktop.Backend, error) { return fake, nil }
		_ = desktop.Serve(c, desktop.Options{})
		return
	}
	// Echo terminal.
	c.ReadMessage() // size
	c.WriteMessage(true, []byte("\x1b[1;33mRouse demo terminal\x1b[0m (simulated). Type something:\r\n$ "))
	for {
		bin, data, err := c.ReadMessage()
		if err != nil {
			return
		}
		if !bin {
			continue
		}
		out := string(data)
		if out == "\r" {
			out = "\r\n$ "
		}
		c.WriteMessage(true, []byte(out))
	}
}

func (d *fakeDevice) files() http.Handler {
	sb := &files.Sandbox{Roots: []string{d.dir}, Home: func() (string, error) { return d.dir, nil }}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/session" {
			writeJSON(w, 200, map[string]any{"token": "fake", "readOnly": false})
			return
		}
		if r.URL.Path == "/end" {
			writeJSON(w, 200, map[string]bool{"ok": true})
			return
		}
		sb.Handler(false).ServeHTTP(w, r)
	})
}

var _ = json.Marshal
