// Package mobile is the gomobile facade the Android app links against
// (`gomobile bind -target=android ./mobile`). It runs the same Hub
// and agent as the desktop binary inside the app's foreground service.
//
// gomobile only exports simple types, so structured values cross as JSON
// strings and errors come back as "" (ok) or a human-readable message.
package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/yozway/rouse/internal/agent"
	"github.com/yozway/rouse/internal/config"
	"github.com/yozway/rouse/internal/desktop"
	"github.com/yozway/rouse/internal/hub"
	"github.com/yozway/rouse/internal/metrics"
	"github.com/yozway/rouse/internal/proto"
	"github.com/yozway/rouse/internal/secure"
	"github.com/yozway/rouse/internal/tailnet"
	"github.com/yozway/rouse/internal/webui"
	"github.com/yozway/rouse/internal/wol"
)

// Version is set by the app build (-ldflags -X).
var Version = "dev"

// Platform is implemented in Kotlin. Calls may arrive on any goroutine.
type Platform interface {
	// Consent asks the person holding the phone (notification with Allow/Deny). Blocks, 30 s max.
	Consent(user, kind string) bool
	// Message shows a message from a dashboard user.
	Message(from, text string)
	// Indicator receives the active sessions as JSON ([] when none).
	Indicator(sessionsJSON string)
	// Lock locks the screen (device admin or accessibility). Returns false if not possible.
	Lock() bool

	// ScreenStatus returns "" when screen sharing can start, else the reason.
	ScreenStatus() string
	// StartScreen asks for MediaProjection (if needed) and starts MediaCodec.
	// Encoded frames come back through PushFrame. Returns "" or an error message.
	StartScreen(maxW, kbps, fps int) string
	StopScreen()
	RequestKeyframe()
	// ScreenSize returns "width,height" of the encoded stream.
	ScreenSize() string
	Tap(x, y int)
	Swipe(x1, y1, x2, y2, ms int)
	LongPress(x, y int)
	Global(action string)
	Text(s string)
	Key(code string)
	GetClipboard() string
	SetClipboard(s string)

	// Battery returns {"pct":n,"charging":b,"tempC":n} or "".
	Battery() string
	// DeviceInfo returns {"model":"…","manufacturer":"…","android":"14"}.
	DeviceInfo() string
	// BindToWifi binds a socket fd to the Wi-Fi network (so Wake-on-LAN
	// broadcasts don't vanish into the Tailscale VPN). Returns false if no Wi-Fi.
	BindToWifi(fd int) bool
	// OnState reports the Hub link state ("connecting", "online", "blocked"…).
	OnState(state, detail string)
}

var (
	mu      sync.Mutex
	plat    Platform
	ag      *agent.Agent
	hb      *hub.Hub
	srv     *http.Server
	cancel  context.CancelFunc
	dataDir string
	port    int
	frameMu sync.Mutex
	frameCB func(au []byte, key bool)
)

// Start runs Rouse. mode is "peer" (no Hub, the default), "hub" or "agent"
// ("" keeps the saved mode).
func Start(dir, mode string, p Platform) string {
	mu.Lock()
	defer mu.Unlock()
	if ag != nil {
		return ""
	}
	if err := start(dir, mode, p); err != nil {
		log.Printf("start: %v", err)
		return err.Error()
	}
	return ""
}

func start(dir, mode string, p Platform) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	os.Setenv("ROUSE_DATA", dir)
	logTo(dir)
	plat, dataDir = p, dir
	installHooks(p)
	cfg, err := config.LoadAgent(dir)
	if err != nil {
		return err
	}
	if mode != "" && cfg.Mode != mode {
		cfg.Mode = mode
		_ = cfg.Save()
	}
	if cfg.Mode == "" {
		if cfg.Enrolled() {
			cfg.Mode = "agent" // joined a Hub with an older version
		} else {
			cfg.Mode = "peer"
		}
		_ = cfg.Save()
	}
	if cfg.Port == 0 {
		cfg.Port = proto.DefaultPort
	}
	port = cfg.Port
	if cfg.Mode == "agent" && !cfg.Enrolled() {
		return errors.New("This phone hasn't joined a Hub yet. Scan the code from \"Add device\".")
	}
	if cfg.FileRoots == nil {
		cfg.FileRoots = []string{"/storage/emulated/0"}
	}
	a, err := agent.New(cfg, dir, Version)
	if err != nil {
		return err
	}
	var handler http.Handler
	if cfg.Mode == "hub" || cfg.Mode == "peer" {
		opt := hub.Options{DataDir: dir, Version: Version, Port: cfg.Port, WebFS: webui.FS(), LocalAuth: localSecret(dir)}
		if cfg.Mode == "peer" {
			// Android has no tailscale command to ask who is calling, so anyone
			// on your tailnet counts as you. Fine for a personal tailnet.
			opt.PeerMode, opt.Tailnet = true, tailnet.TrustAll{}
		}
		h, err := hub.New(opt)
		if err != nil {
			return err
		}
		if !cfg.Enrolled() || !h.HasDevice(cfg.DeviceID) {
			hn := deviceName(p)
			id, err := h.EnrollSelf(secure.PubString(a.Key.Pub), hn, "android")
			if err != nil {
				h.Close()
				return err
			}
			cfg.DeviceID, cfg.HubPubKey = id, h.PubKey()
			_ = cfg.Save()
			if a, err = agent.New(cfg, dir, Version); err != nil {
				h.Close()
				return err
			}
		}
		cfg.HubURL = fmt.Sprintf("http://127.0.0.1:%d", cfg.Port)
		a.IsHub = true
		h.SetSelf(cfg.DeviceID)
		h.SetLocalAgent(a)
		h.Start()
		handler = h.Handler(a.Register)
		hb = h
	} else {
		mux := http.NewServeMux()
		a.Register(mux)
		handler = agent.LocalOnly(mux)
	}
	a.SetUI(&androidUI{p: p})
	a.OnState = func(s, d string) { p.OnState(s, d) }
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.Port))
	if err != nil {
		if hb != nil {
			hb.Close()
			hb = nil
		}
		return fmt.Errorf("port %d is busy: %v", cfg.Port, err)
	}
	srv = &http.Server{Handler: handler, ReadHeaderTimeout: 15 * time.Second}
	go srv.Serve(ln)
	ctx, c := context.WithCancel(context.Background())
	cancel = c
	ag = a
	go a.Run()
	go watchNetwork(ctx, a)
	log.Printf("Rouse %s running as %s on port %d", Version, cfg.Mode, cfg.Port)
	return nil
}

// Stop shuts everything down.
func Stop() {
	mu.Lock()
	defer mu.Unlock()
	if ag == nil {
		return
	}
	cancel()
	ag.Stop()
	ctx, c := context.WithTimeout(context.Background(), 3*time.Second)
	defer c()
	_ = srv.Shutdown(ctx)
	if hb != nil {
		hb.Close()
	}
	ag, hb, srv = nil, nil, nil
}

// Enroll joins a Hub (agent mode). Returns "" or an error message.
func Enroll(dir, hubURL, code string) string {
	os.Setenv("ROUSE_DATA", dir)
	cfg, err := agent.Enroll(dir, hubURL, code, Version)
	if err != nil {
		return err.Error()
	}
	cfg.Mode = "agent"
	if err := cfg.Save(); err != nil {
		return err.Error()
	}
	return ""
}

// ParseEnrollLink extracts hub and code from rouse://enroll?hub=…&code=… as JSON.
func ParseEnrollLink(link string) string {
	i := strings.Index(link, "?")
	if !strings.HasPrefix(link, "rouse://enroll") || i < 0 {
		return ""
	}
	q, err := parseQuery(link[i+1:])
	if err != nil || q["hub"] == "" || q["code"] == "" {
		return ""
	}
	b, _ := json.Marshal(q)
	return string(b)
}

// Status returns a JSON snapshot for the app's home screen.
func Status() string {
	mu.Lock()
	defer mu.Unlock()
	st := map[string]any{"running": ag != nil, "version": Version, "port": port}
	if cfg, err := config.LoadAgent(dataDir); err == nil {
		st["mode"] = cfg.Mode
		st["enrolled"] = cfg.Enrolled()
		st["deviceId"] = cfg.DeviceID
		st["hubUrl"] = cfg.HubURL
	}
	if ag != nil {
		s, d := ag.State()
		st["link"], st["linkDetail"] = s, d
		st["privacy"] = ag.Privacy()
		st["sessions"] = ag.Sessions()
		ad, _ := agent.Addresses()
		st["addresses"] = ad
	}
	if hb != nil {
		st["setupCode"] = hb.SetupCode()
		st["dashboard"] = hb.DashboardURL()
		st["devices"] = hb.DeviceCount()
	}
	b, _ := json.Marshal(st)
	return string(b)
}

// SetPrivacy changes this phone's own switches (they always win over the Hub's).
func SetPrivacy(allowControl, askConsent, paused bool) string {
	mu.Lock()
	a := ag
	mu.Unlock()
	if a == nil {
		return "Rouse isn't running."
	}
	if err := a.SetLocalPrivacy(proto.Privacy{AllowControl: allowControl, AskConsent: askConsent, Paused: paused}); err != nil {
		return err.Error()
	}
	return ""
}

// EndAllSessions disconnects everyone controlling this phone right now.
func EndAllSessions() {
	mu.Lock()
	a := ag
	mu.Unlock()
	if a != nil {
		a.EndAll()
	}
}

// LocalToken signs the in-app dashboard in as the owner (Hub mode only). "" if not possible yet.
func LocalToken() string {
	mu.Lock()
	h, p, d := hb, port, dataDir
	mu.Unlock()
	if h == nil || h.SetupCode() != "" {
		return ""
	}
	req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/api/local-login", p), strings.NewReader(`{"browserName":"Rouse app on this phone"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Rouse-Local", localSecret(d))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	var out struct{ Token string }
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&out) != nil {
		return ""
	}
	return out.Token
}

// NewSetupCode replaces the owner setup code (before the owner exists) and returns it.
func NewSetupCode() string {
	mu.Lock()
	h := hb
	mu.Unlock()
	if h == nil {
		return ""
	}
	return h.SetupCode()
}

// PushFrame delivers one H.264 access unit (Annex B) from MediaCodec.
func PushFrame(au []byte, key bool) {
	frameMu.Lock()
	cb := frameCB
	frameMu.Unlock()
	if cb != nil {
		cp := make([]byte, len(au))
		copy(cp, au)
		cb(cp, key)
	}
}

// SendChat sends a reply typed on the phone to the dashboard.
func SendChat(text string) {
	mu.Lock()
	a := ag
	mu.Unlock()
	if a != nil && strings.TrimSpace(text) != "" {
		a.SendChat(text)
	}
}

// ---- internals ----

func installHooks(p Platform) {
	metrics.Extra = func(m *proto.Metrics) {
		var b proto.Battery
		if s := p.Battery(); s != "" && json.Unmarshal([]byte(s), &b) == nil {
			m.Battery = &b
			if b.TempC != nil && m.TempCPU == nil {
				m.TempCPU = b.TempC
			}
		}
	}
	metrics.DetailsExtra = func(d *proto.Details) {
		var info map[string]string
		if json.Unmarshal([]byte(p.DeviceInfo()), &info) == nil {
			d.Model = strings.TrimSpace(info["manufacturer"] + " " + info["model"])
			d.OS = "Android " + info["android"]
			for k, v := range info {
				d.Extra[k] = v
			}
		}
	}
	wol.Dialer = func(local *net.UDPAddr) (*net.UDPConn, error) {
		lc := net.ListenConfig{Control: func(network, address string, c syscall.RawConn) error {
			var serr error
			err := c.Control(func(fd uintptr) {
				_ = p.BindToWifi(int(fd))
				serr = setBroadcast(fd)
			})
			if err != nil {
				return err
			}
			return serr
		}}
		addr := ":0"
		if local != nil && local.IP != nil {
			addr = net.JoinHostPort(local.IP.String(), "0")
		}
		pc, err := lc.ListenPacket(context.Background(), "udp4", addr)
		if err != nil {
			return nil, err
		}
		return pc.(*net.UDPConn), nil
	}
	desktop.OpenEncoded = func() (desktop.Encoded, error) {
		if why := p.ScreenStatus(); why != "" {
			return nil, errors.New(why)
		}
		return &screen{p: p}, nil
	}
}

// androidUI routes prompts and sessions to Kotlin.
type androidUI struct{ p Platform }

func (u *androidUI) Consent(user, kind string) bool { return u.p.Consent(user, kind) }
func (u *androidUI) Message(from, text string)      { u.p.Message(from, text) }
func (u *androidUI) Indicator(s []agent.SessionInfo) {
	if s == nil {
		s = []agent.SessionInfo{}
	}
	b, _ := json.Marshal(s)
	u.p.Indicator(string(b))
}
func (u *androidUI) Lock() error {
	if u.p.Lock() {
		return nil
	}
	return errors.New("Rouse needs the Accessibility permission to lock this phone.")
}
func (u *androidUI) Desktop(c desktop.Conn, opt desktop.Options) error { return desktop.Serve(c, opt) }
func (u *androidUI) DesktopAvailable() (bool, string) {
	if why := u.p.ScreenStatus(); why != "" {
		return false, why
	}
	return true, ""
}

// screen adapts the Kotlin MediaCodec pipeline to desktop.Encoded.
type screen struct{ p Platform }

func (s *screen) Monitors() ([]proto.Monitor, error) {
	var w, h int
	if _, err := fmt.Sscanf(s.p.ScreenSize(), "%d,%d", &w, &h); err != nil || w == 0 {
		return nil, errors.New("screen size unknown")
	}
	return []proto.Monitor{{Index: 0, Name: "Phone screen", W: w, H: h, Primary: true}}, nil
}
func (s *screen) StartEncoded(mon int, maxW, kbps, fps int, out func(au []byte, key bool)) error {
	frameMu.Lock()
	frameCB = out
	frameMu.Unlock()
	if msg := s.p.StartScreen(maxW, kbps, fps); msg != "" {
		frameMu.Lock()
		frameCB = nil
		frameMu.Unlock()
		return errors.New(msg)
	}
	return nil
}
func (s *screen) RequestKeyframe() { s.p.RequestKeyframe() }
func (s *screen) StopEncoded() {
	frameMu.Lock()
	frameCB = nil
	frameMu.Unlock()
	s.p.StopScreen()
}
func (s *screen) MouseMove(x, y int)           {}
func (s *screen) MouseButton(b int, down bool) {}
func (s *screen) Wheel(dx, dy int)             {}
func (s *screen) Key(code string, down bool) {
	if down {
		s.p.Key(code)
	}
}
func (s *screen) Text(t string)                 { s.p.Text(t) }
func (s *screen) CtrlAltDel()                   {}
func (s *screen) GetClipboard() (string, error) { return s.p.GetClipboard(), nil }
func (s *screen) SetClipboard(t string) error   { s.p.SetClipboard(t); return nil }
func (s *screen) Tap(x, y int)                  { s.p.Tap(x, y) }
func (s *screen) Swipe(x1, y1, x2, y2, ms int)  { s.p.Swipe(x1, y1, x2, y2, ms) }
func (s *screen) LongPress(x, y int)            { s.p.LongPress(x, y) }
func (s *screen) Global(a string)               { s.p.Global(a) }
func (s *screen) Close()                        {}

func deviceName(p Platform) string {
	var info map[string]string
	if json.Unmarshal([]byte(p.DeviceInfo()), &info) == nil && info["model"] != "" {
		return info["model"]
	}
	return "Android phone"
}

func localSecret(dir string) string {
	f := filepath.Join(dir, "local-auth")
	if b, err := os.ReadFile(f); err == nil && len(b) > 20 {
		return strings.TrimSpace(string(b))
	}
	s := secure.RandomToken(32)
	_ = os.WriteFile(f, []byte(s), 0o600)
	return s
}

func watchNetwork(ctx context.Context, a *agent.Agent) {
	last := ""
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		ad, _ := agent.Addresses()
		cur := strings.Join(ad.Tailscale, ",") + "|" + strings.Join(ad.LAN, ",")
		if last != "" && cur != last {
			a.Reconnect()
		}
		last = cur
	}
}

func logTo(dir string) {
	p := filepath.Join(dir, "rouse.log")
	if st, err := os.Stat(p); err == nil && st.Size() > 5<<20 {
		_ = os.Rename(p, p+".1")
	}
	if f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
		log.SetOutput(f)
	}
}

func parseQuery(s string) (map[string]string, error) {
	out := map[string]string{}
	for _, kv := range strings.Split(s, "&") {
		k, v, _ := strings.Cut(kv, "=")
		dk, err1 := url.QueryUnescape(k)
		dv, err2 := url.QueryUnescape(v)
		if err1 != nil || err2 != nil {
			return nil, errors.New("bad link")
		}
		out[dk] = dv
	}
	return out, nil
}
