// Package tailnet asks the local Tailscale who is calling and which other
// devices are on the tailnet. Rouse uses it instead of its own accounts: a
// request from a device signed in to your Tailscale account is you.
//
// It runs the `tailscale` command (status --json, whois --json) rather than
// linking Tailscale's client library, which keeps the binary small.
package tailnet

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Node is one device on the tailnet.
type Node struct {
	ID       string   `json:"id"` // stable node ID
	Name     string   `json:"name"`
	DNSName  string   `json:"dnsName"`
	OS       string   `json:"os"`
	IPs      []string `json:"ips"`
	Online   bool     `json:"online"`
	UserID   int64    `json:"userId"`
	Login    string   `json:"login"`
	IsSelf   bool     `json:"self"`
	IsTagged bool     `json:"tagged"`
}

// Identity is who owns the device a request came from.
type Identity struct {
	Login   string // e.g. you@gmail.com
	Display string
	UserID  int64
	Node    string // device name
	NodeID  string
	Tagged  bool
}

// Status is this device and its peers.
type Status struct {
	Self  Node
	Peers []Node
}

// Client is the part of Tailscale Rouse needs. Tests use a fake.
type Client interface {
	Status(ctx context.Context) (*Status, error)
	WhoIs(ctx context.Context, ip string) (*Identity, error)
}

// ErrUnavailable means Tailscale isn't installed or isn't running here.
var ErrUnavailable = errors.New("Tailscale isn't running on this device")

// CLI talks to the local tailscaled through the tailscale command.
type CLI struct {
	find func() []command // ways to run tailscale here, best first

	pickMu sync.Mutex // one search for a working command at a time
	mu     sync.Mutex
	cmd    *command // the one that last worked
	status *Status
	stAt   time.Time
	who    map[string]whoEntry
}

// command is one way to run tailscale. Some computers have several (the Mac
// app and Homebrew's, say) and only one of them reaches the running Tailscale.
type command struct {
	argv []string // program, then any arguments that come before tailscale's own
	uid  int      // run as this user; 0 = as ourselves
	api  string   // instead of a program: folder describing Tailscale's local API
}

type whoEntry struct {
	id  *Identity
	err error
	at  time.Time
}

// New returns a client that finds the tailscale command when it's first needed.
func New() *CLI {
	return &CLI{find: findCommands, who: map[string]whoEntry{}}
}

// Shared is the client for this process, so everything reuses one cache.
var Shared = sync.OnceValue(New)

func findCommands() []command {
	switch runtime.GOOS {
	case "windows":
		for _, p := range []string{os.Getenv("ProgramFiles") + `\Tailscale\tailscale.exe`, `C:\Program Files\Tailscale\tailscale.exe`} {
			if _, err := os.Stat(p); err == nil {
				return []command{{argv: []string{p}}}
			}
		}
	case "darwin":
		if cs := macCommands(); len(cs) > 0 {
			return cs
		}
	}
	if p, err := exec.LookPath("tailscale"); err == nil {
		return []command{{argv: []string{p}}}
	}
	return nil
}

// cliEnv makes Tailscale's Mac app act as the command line tool. Without it the
// app guesses from TERM, SHLVL and the like, which a background service doesn't
// have, and tries to open its window instead of answering.
const cliEnv = "TAILSCALE_BE_CLI=1"

func (c command) run(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	if c.api != "" {
		return callAPI(ctx, c.api, args)
	}
	argv := append(append([]string(nil), c.argv...), args...)
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = append(os.Environ(), cliEnv)
	cmd.WaitDelay = time.Second // don't hang on a child that keeps the output open
	hide(cmd)
	runAs(cmd, c.uid)
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return nil, errors.New(strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, ErrUnavailable
	}
	return out, nil
}

// refresh asks for the status, trying the command that worked last time first
// and then every other one, and remembers which one answered.
func (c *CLI) refresh(ctx context.Context) (*Status, error) {
	c.pickMu.Lock()
	defer c.pickMu.Unlock()
	c.mu.Lock()
	last, st, at := c.cmd, c.status, c.stAt
	c.mu.Unlock()
	if st != nil && time.Since(at) < statusTTL { // someone else just did
		return st, nil
	}
	var tries []command
	if last != nil {
		tries = append(tries, *last)
	}
	for _, cm := range c.find() {
		if last == nil || !reflect.DeepEqual(cm, *last) {
			tries = append(tries, cm)
		}
	}
	// Finding the right command may take several tries; don't let one slow one
	// use up the caller's time and hide the others.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	for _, cm := range tries {
		out, err := cm.run(ctx, "status", "--json")
		if err != nil {
			continue
		}
		st, err := ParseStatus(out)
		if err != nil {
			continue
		}
		c.mu.Lock()
		c.cmd, c.status, c.stAt = &cm, st, time.Now()
		c.mu.Unlock()
		return st, nil
	}
	c.mu.Lock()
	c.cmd, c.status = nil, nil
	c.mu.Unlock()
	return nil, ErrUnavailable
}

type rawNode struct {
	ID           string   `json:"ID"`
	HostName     string   `json:"HostName"`
	DNSName      string   `json:"DNSName"`
	OS           string   `json:"OS"`
	TailscaleIPs []string `json:"TailscaleIPs"`
	Online       bool     `json:"Online"`
	UserID       int64    `json:"UserID"`
	Tags         []string `json:"Tags"`
}

type rawStatus struct {
	BackendState string              `json:"BackendState"`
	Self         *rawNode            `json:"Self"`
	Peer         map[string]*rawNode `json:"Peer"`
	User         map[string]struct {
		LoginName string `json:"LoginName"`
	} `json:"User"`
}

// ParseStatus turns `tailscale status --json` into a Status.
func ParseStatus(b []byte) (*Status, error) {
	var rs rawStatus
	if err := json.Unmarshal(b, &rs); err != nil {
		return nil, err
	}
	if rs.Self == nil || rs.BackendState != "Running" {
		return nil, ErrUnavailable
	}
	login := func(uid int64) string {
		if u, ok := rs.User[itoa(uid)]; ok {
			return u.LoginName
		}
		return ""
	}
	conv := func(n *rawNode, self bool) Node {
		return Node{ID: n.ID, Name: n.HostName, DNSName: strings.TrimSuffix(n.DNSName, "."), OS: n.OS, IPs: n.TailscaleIPs,
			Online: n.Online || self, UserID: n.UserID, Login: login(n.UserID), IsSelf: self, IsTagged: len(n.Tags) > 0}
	}
	st := &Status{Self: conv(rs.Self, true)}
	for _, p := range rs.Peer {
		st.Peers = append(st.Peers, conv(p, false))
	}
	return st, nil
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

const statusTTL = 10 * time.Second

// Status returns this device and its peers (cached for 10 s).
func (c *CLI) Status(ctx context.Context) (*Status, error) {
	c.mu.Lock()
	st, at := c.status, c.stAt
	c.mu.Unlock()
	if st != nil && time.Since(at) < statusTTL {
		return st, nil
	}
	return c.refresh(ctx)
}

// ParseWhoIs turns `tailscale whois --json` into an Identity.
func ParseWhoIs(b []byte) (*Identity, error) {
	var w struct {
		Node struct {
			StableID string   `json:"StableID"`
			Name     string   `json:"Name"`
			Tags     []string `json:"Tags"`
			Hostinfo struct {
				Hostname string `json:"Hostname"`
			} `json:"Hostinfo"`
		} `json:"Node"`
		UserProfile struct {
			ID          int64  `json:"ID"`
			LoginName   string `json:"LoginName"`
			DisplayName string `json:"DisplayName"`
		} `json:"UserProfile"`
	}
	if err := json.Unmarshal(b, &w); err != nil {
		return nil, err
	}
	if w.UserProfile.LoginName == "" {
		return nil, errors.New("unknown device")
	}
	name := w.Node.Hostinfo.Hostname
	if name == "" {
		name = strings.SplitN(w.Node.Name, ".", 2)[0]
	}
	return &Identity{Login: w.UserProfile.LoginName, Display: w.UserProfile.DisplayName, UserID: w.UserProfile.ID,
		Node: name, NodeID: w.Node.StableID, Tagged: len(w.Node.Tags) > 0}, nil
}

// WhoIs identifies the owner of the device at ip (cached for a minute).
func (c *CLI) WhoIs(ctx context.Context, ip string) (*Identity, error) {
	if net.ParseIP(ip) == nil {
		return nil, errors.New("bad address")
	}
	c.mu.Lock()
	if e, ok := c.who[ip]; ok && time.Since(e.at) < time.Minute {
		c.mu.Unlock()
		return e.id, e.err
	}
	cmd := c.cmd
	c.mu.Unlock()
	if cmd == nil {
		if _, err := c.refresh(ctx); err != nil {
			return nil, err
		}
		c.mu.Lock()
		cmd = c.cmd
		c.mu.Unlock()
		if cmd == nil {
			return nil, ErrUnavailable
		}
	}
	out, err := cmd.run(ctx, "whois", "--json", ip)
	var id *Identity
	if err == nil {
		id, err = ParseWhoIs(out)
	}
	if errors.Is(err, ErrUnavailable) {
		return nil, err // don't cache: Tailscale may be starting
	}
	c.mu.Lock()
	if len(c.who) > 500 {
		c.who = map[string]whoEntry{}
	}
	c.who[ip] = whoEntry{id: id, err: err, at: time.Now()}
	c.mu.Unlock()
	return id, err
}
