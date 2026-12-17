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
	Bin string

	mu     sync.Mutex
	status *Status
	stAt   time.Time
	who    map[string]whoEntry
}

type whoEntry struct {
	id  *Identity
	err error
	at  time.Time
}

// New finds the tailscale command for this platform.
func New() *CLI {
	return &CLI{Bin: findBin(), who: map[string]whoEntry{}}
}

func findBin() string {
	switch runtime.GOOS {
	case "windows":
		for _, p := range []string{os.Getenv("ProgramFiles") + `\Tailscale\tailscale.exe`, `C:\Program Files\Tailscale\tailscale.exe`} {
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	case "darwin":
		if _, err := os.Stat("/Applications/Tailscale.app/Contents/MacOS/Tailscale"); err == nil {
			return "/Applications/Tailscale.app/Contents/MacOS/Tailscale"
		}
	}
	if p, err := exec.LookPath("tailscale"); err == nil {
		return p
	}
	return "tailscale"
}

func (c *CLI) run(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.Bin, args...)
	hide(cmd)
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

// Status returns this device and its peers (cached for 10 s).
func (c *CLI) Status(ctx context.Context) (*Status, error) {
	c.mu.Lock()
	if c.status != nil && time.Since(c.stAt) < 10*time.Second {
		st := c.status
		c.mu.Unlock()
		return st, nil
	}
	c.mu.Unlock()
	out, err := c.run(ctx, "status", "--json")
	if err != nil {
		return nil, err
	}
	st, err := ParseStatus(out)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.status, c.stAt = st, time.Now()
	c.mu.Unlock()
	return st, nil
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
	c.mu.Unlock()
	out, err := c.run(ctx, "whois", "--json", ip)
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
