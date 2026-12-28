// Command rouse is the one Rouse program: Hub, Agent, session helper and
// CLI tools, depending on how it's started.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/skip2/go-qrcode"
	"github.com/yozway/rouse/internal/agent"
	"github.com/yozway/rouse/internal/config"
	"github.com/yozway/rouse/internal/hub"
	"github.com/yozway/rouse/internal/proto"
	"github.com/yozway/rouse/internal/secure"
	"github.com/yozway/rouse/internal/store"
	"github.com/yozway/rouse/internal/tailnet"
	"github.com/yozway/rouse/internal/webui"
	"github.com/yozway/rouse/internal/wol"
)

var version = "dev"

const usage = `Rouse — wake, watch, and take control of all your devices.

Usage:
  rouse peer                Run with no Hub (sign in with Tailscale) in the foreground
  rouse hub                 Run as the Hub (dashboard + this device) in the foreground
  rouse agent               Run as an Agent in the foreground
  rouse run                 Run in the mode chosen at setup (used by the service)
  rouse enroll <hub> <code> Join a Hub with a one-time code from "Add device"
  rouse setup               (Windows) install from a Rouse-Setup.exe; double-click the file instead
  rouse service <install|uninstall|start|stop|restart|status> [--peer|--hub]
  rouse setup-code          Show the Hub's first-run code (and QR) to create the owner account
  rouse reset-password <user>  Set a new temporary password (run on the Hub)
  rouse wake <MAC>          Send a wake signal from this device
  rouse status              Show connection state and settings
  rouse doctor              Check Tailscale, firewall, permissions and Wake-on-LAN
  rouse session-helper      (started automatically) tray icon and screen access for the signed-in user
  rouse version

Flags for hub/agent/run: --data DIR, --port N, --dev, --dev-fake-devices N
`

func main() {
	log.SetFlags(log.LstdFlags)
	if len(os.Args) < 2 {
		if isService() {
			runService()
			return
		}
		if maybeSetup() {
			return
		}
		fmt.Print(usage)
		return
	}
	cmd, args := os.Args[1], os.Args[2:]
	var err error
	switch cmd {
	case "peer":
		err = runForeground("peer", args)
	case "hub":
		err = runForeground("hub", args)
	case "agent":
		err = runForeground("agent", args)
	case "run":
		// The installed service starts us as `rouse run`; under the service
		// manager we must report "running" through it (Windows otherwise
		// leaves the service at StartPending and can't stop it cleanly).
		if isService() {
			runService()
			return
		}
		err = runForeground("", args)
	case "setup":
		err = cmdSetup()
	case "enroll":
		err = cmdEnroll(args)
	case "service":
		err = cmdService(args)
	case "setup-code", "pair":
		err = cmdSetupCode(args)
	case "reset-password":
		err = cmdResetPassword(args)
	case "wake":
		if len(args) < 1 {
			err = errors.New("usage: rouse wake <MAC>")
		} else if err = wol.Send(args[0], ""); err == nil {
			fmt.Println("✓ Wake signal sent to", args[0])
		}
	case "status":
		err = cmdStatus(args)
	case "doctor":
		err = cmdDoctor(args)
	case "session-helper":
		runHelper()
	case "screen-helper":
		runScreenHelper()
	case "version", "--version", "-v":
		fmt.Println("rouse", version, runtime.GOOS+"/"+runtime.GOARCH)
	case "help", "--help", "-h":
		fmt.Print(usage)
	default:
		err = fmt.Errorf("unknown command %q. Run `rouse help`", cmd)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "✗", err)
		os.Exit(1)
	}
}

type runFlags struct {
	data     string
	port     int
	dev      bool
	fakeDevs int
}

func parseRunFlags(args []string) runFlags {
	fs := flag.NewFlagSet("rouse", flag.ExitOnError)
	var f runFlags
	fs.StringVar(&f.data, "data", config.DataDir(), "data directory")
	fs.IntVar(&f.port, "port", 0, "port (default 8765)")
	fs.BoolVar(&f.dev, "dev", false, "development mode")
	fs.IntVar(&f.fakeDevs, "dev-fake-devices", 0, "simulated devices (dev mode)")
	_ = fs.Parse(args)
	return f
}

// runForeground runs hub or agent until interrupted.
func runForeground(mode string, args []string) error {
	f := parseRunFlags(args)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return run(ctx, mode, f)
}

// run starts everything for the chosen mode and blocks until ctx ends.
func run(ctx context.Context, mode string, f runFlags) error {
	if err := os.MkdirAll(f.data, 0o700); err != nil {
		return fmt.Errorf("can't create the data folder %s: %w", f.data, err)
	}
	if err := secure.RestrictDir(f.data); err != nil {
		log.Printf("couldn't lock down the data folder %s: %v", f.data, err)
	}
	logToFile(f.data)
	cfg, err := config.LoadAgent(f.data)
	if err != nil {
		return err
	}
	if mode == "" {
		mode = cfg.Mode
	}
	if mode == "" && !cfg.Enrolled() {
		mode = "peer" // nothing chosen yet: no Hub, sign in with Tailscale
	}
	if mode == "" {
		return errors.New("Rouse isn't set up yet. Run `rouse hub` to make this the Hub, or use the command from \"Add device\" to join one.")
	}
	if f.port != 0 {
		cfg.Port = f.port
	}
	if cfg.Port == 0 {
		cfg.Port = proto.DefaultPort
	}
	if (mode == "hub" || mode == "peer") && cfg.Mode != mode {
		cfg.Mode = mode
		_ = cfg.Save()
	}
	if mode == "agent" && !cfg.Enrolled() {
		return errors.New("This device hasn't joined a Hub yet. Use the command from \"Add device\" in the dashboard.")
	}

	a, err := agent.New(cfg, f.data, version)
	if err != nil {
		return err
	}
	agent.UninstallHook = func() {
		_ = os.Remove(cfg.Path())
		_ = serviceControl("uninstall")
		os.Exit(0)
	}
	// After a self-update, exit with an error so the service manager starts the new binary:
	// Windows recovery (restart after 5 s), systemd Restart=always and launchd KeepAlive all do.
	// Asking our own service to restart doesn't work on Windows: the stop half ends this process
	// before the start half is sent, and a clean stop doesn't trigger recovery, so Rouse stayed
	// stopped after every update.
	agent.RestartHook = func() {
		log.Printf("Updated; exiting so the service manager starts the new version")
		time.Sleep(500 * time.Millisecond) // let the update's reply reach the dashboard
		os.Exit(3)
	}
	setupPlatformHooks(a)

	mux := http.NewServeMux()
	var handler http.Handler
	if mode == "hub" || mode == "peer" {
		opt := hub.Options{DataDir: f.data, Version: version, Port: cfg.Port, Dev: f.dev, FakeDevs: f.fakeDevs, WebFS: webui.FS(), LocalAuth: localAuthSecret(f.data)}
		if mode == "peer" {
			opt.PeerMode, opt.Tailnet = true, tailnet.Shared()
		}
		h, err := hub.New(opt)
		if err != nil {
			return err
		}
		defer h.Close()
		// The Hub is also an agent: enroll it into itself the first time
		// (or again, if it used to belong to another Hub).
		if !cfg.Enrolled() || !h.HasDevice(cfg.DeviceID) {
			hn, _ := os.Hostname()
			id, err := h.EnrollSelf(secure.PubString(a.Key.Pub), hn, runtime.GOOS)
			if err != nil {
				return err
			}
			cfg.DeviceID, cfg.HubPubKey = id, h.PubKey()
			cfg.HubURL = fmt.Sprintf("http://127.0.0.1:%d", cfg.Port)
			_ = cfg.Save()
			a, _ = agent.New(cfg, f.data, version)
			setupPlatformHooks(a)
		}
		cfg.HubURL = fmt.Sprintf("http://127.0.0.1:%d", cfg.Port)
		a.IsHub = true
		h.SetSelf(cfg.DeviceID)
		h.SetLocalAgent(a)
		h.Start()
		handler = h.Handler(a.Register)
		if code := h.SetupCode(); code != "" {
			printSetup(h, code, cfg.Port)
		}
	} else {
		a.Register(mux)
		handler = agent.LocalOnly(mux)
	}

	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 15 * time.Second, IdleTimeout: 120 * time.Second}
	ln, err := listen(cfg)
	if err != nil {
		return err
	}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("http: %v", err)
		}
	}()
	log.Printf("Rouse %s running as %s on port %d (data: %s)", version, mode, cfg.Port, f.data)

	// Session UI: a helper in the user's session when we're a service,
	// otherwise this process shows prompts itself.
	if runningAsSystem() {
		go func() {
			if err := a.ServeHelpers(); err != nil {
				log.Printf("session helper socket: %v", err)
			}
		}()
		startScreenHelper(a)
	} else {
		a.SetUI(&agent.LocalUI{})
	}
	a.OnState = func(s, d string) {
		log.Printf("hub link: %s %s", s, d)
		a.BroadcastState()
	}
	go a.Run()
	go watchNetwork(ctx, a)

	<-ctx.Done()
	log.Printf("stopping")
	a.Stop()
	sctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = srv.Shutdown(sctx)
	return nil
}

// listen binds all interfaces; requests on public addresses are refused by
// agent.LocalOnly, and installers open the firewall for private networks only.
func listen(cfg *config.Agent) (net.Listener, error) {
	addr := fmt.Sprintf(":%d", cfg.Port)
	if len(cfg.Bind) > 0 {
		addr = net.JoinHostPort(cfg.Bind[0], fmt.Sprint(cfg.Port))
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("port %d is busy. Is Rouse already running? (%v)", cfg.Port, err)
	}
	return ln, nil
}

// watchNetwork reconnects quickly when addresses change (Wi-Fi switch, Tailscale up).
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
			log.Printf("network changed; reconnecting")
			a.Reconnect()
		}
		last = cur
	}
}

func localAuthSecret(dir string) string {
	p := filepath.Join(dir, "local-auth")
	if b, err := os.ReadFile(p); err == nil && len(b) > 20 {
		return strings.TrimSpace(string(b))
	}
	s := secure.RandomToken(32)
	_ = os.WriteFile(p, []byte(s), 0o600)
	return s
}

func logToFile(dir string) {
	if !isService() && os.Getenv("ROUSE_LOG_FILE") == "" {
		return
	}
	p := filepath.Join(dir, "rouse.log")
	if st, err := os.Stat(p); err == nil && st.Size() > 10<<20 {
		_ = os.Rename(p, p+".1")
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err == nil {
		log.SetOutput(f)
	}
}

func printSetup(h *hub.Hub, code string, port int) {
	urls := h.HubURLs()
	base := fmt.Sprintf("http://localhost:%d", port)
	if len(urls) > 0 {
		base = urls[0]
	}
	link := base + "/#/setup/" + code
	fmt.Println()
	fmt.Println("  Welcome to Rouse! Create your owner account:")
	fmt.Println("  Scan this with your phone (Tailscale on), or open the link:")
	if q, err := qrcode.New(link, qrcode.Low); err == nil {
		fmt.Println(q.ToSmallString(false))
	}
	fmt.Println("  ", link)
	fmt.Println("   Setup code:", code)
	fmt.Println()
}

func cmdSetupCode(args []string) error {
	dir := config.DataDir()
	if len(args) >= 2 && args[0] == "--data" {
		dir = args[1]
	}
	if c, _ := config.LoadAgent(dir); c != nil && c.Mode == "peer" {
		fmt.Println("No setup code needed: open Rouse in a browser on any device signed in to your Tailscale account.")
		return nil
	}
	b, err := os.ReadFile(filepath.Join(dir, "setup-code"))
	if err != nil {
		return errors.New("This Hub already has an owner (or isn't running yet). Sign in with your username, or use `rouse reset-password`.")
	}
	code := strings.TrimSpace(string(b))
	cfg, _ := config.LoadAgent(dir)
	port := proto.DefaultPort
	if cfg != nil && cfg.Port != 0 {
		port = cfg.Port
	}
	host := "localhost"
	ad, _ := agent.Addresses()
	if ad.MagicDNS != "" {
		host = strings.SplitN(ad.MagicDNS, ".", 2)[0]
	} else if len(ad.Tailscale) > 0 {
		host = ad.Tailscale[0]
	} else if len(ad.LAN) > 0 {
		host = ad.LAN[0]
	}
	link := fmt.Sprintf("http://%s:%d/#/setup/%s", host, port, code)
	if q, err := qrcode.New(link, qrcode.Low); err == nil {
		fmt.Println(q.ToSmallString(false))
	}
	fmt.Println(link)
	fmt.Println("Setup code:", code)
	return nil
}

func cmdResetPassword(args []string) error {
	if len(args) < 1 {
		return errors.New("usage: rouse reset-password <username>")
	}
	st, err := store.Open(config.DataDir())
	if err != nil {
		return err
	}
	defer st.Close()
	u, err := st.UserByName(args[0])
	if err != nil {
		return fmt.Errorf("no user named %q on this Hub", args[0])
	}
	pw := secure.RandomToken(9)
	u.PWHash = secure.HashPassword(pw)
	u.Disabled = false
	if err := st.UpdateUser(u); err != nil {
		return err
	}
	st.DeleteUserSessions(u.ID)
	st.AddActivity(&store.Activity{UserID: u.ID, UserName: u.Username, Action: "auth.password_reset", Detail: "Reset from the Hub's command line"})
	fmt.Printf("✓ New temporary password for %s: %s\n  Sign in and change it in Settings → Account.\n", u.Username, pw)
	return nil
}

func cmdEnroll(args []string) error {
	if len(args) < 2 {
		return errors.New("usage: rouse enroll <hub-url> <code>")
	}
	dir := config.DataDir()
	cfg, err := agent.Enroll(dir, args[0], args[1], version)
	if err != nil {
		return err
	}
	fmt.Printf("✓ Joined the Hub as %q.\n", cfg.Name)
	fmt.Println("  Next: `sudo rouse service install` (installers do this for you). Your device appears in the dashboard when Rouse starts.")
	return nil
}

func cmdStatus(args []string) error {
	dir := config.DataDir()
	cfg, err := config.LoadAgent(dir)
	if err != nil {
		return err
	}
	fmt.Println("Rouse", version)
	fmt.Println("  Data folder: ", dir)
	fmt.Println("  Mode:        ", orDash(cfg.Mode))
	fmt.Println("  Device name: ", orDash(cfg.Name))
	fmt.Println("  Hub:         ", orDash(cfg.HubURL))
	fmt.Printf("  Remote control allowed: %v · Ask first: %v · Paused: %v\n", cfg.Privacy.AllowControl, cfg.Privacy.AskConsent, cfg.Privacy.Paused)
	st, _ := serviceStatus()
	fmt.Println("  Service:     ", st)
	ad, macs := agent.Addresses()
	fmt.Println("  Tailscale:   ", orDash(strings.Join(ad.Tailscale, ", ")), orDash(ad.MagicDNS))
	fmt.Println("  LAN:         ", orDash(strings.Join(ad.LAN, ", ")))
	fmt.Println("  MAC:         ", orDash(strings.Join(macs, ", ")))
	if cfg.HubURL != "" {
		cl := &http.Client{Timeout: 3 * time.Second}
		if resp, err := cl.Get(strings.TrimRight(cfg.HubURL, "/") + "/api/health"); err == nil {
			resp.Body.Close()
			fmt.Println("  Hub reachable: yes")
		} else {
			fmt.Println("  Hub reachable: NO — check Tailscale on both devices")
		}
	}
	return nil
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
