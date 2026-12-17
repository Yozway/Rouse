package tailnet

import (
	"context"
	"errors"
	"net"
	"sync"
)

// TrustAll is used where Rouse can't ask Tailscale (the Android app has no
// tailscale command). Anyone calling from a Tailscale address counts as the
// owner, so it is only safe on a tailnet that holds just your own devices.
type TrustAll struct{}

// OwnerLogin is the login TrustAll reports.
const OwnerLogin = "tailnet-owner"

func (TrustAll) Status(context.Context) (*Status, error) { return nil, ErrUnavailable }

func (TrustAll) WhoIs(_ context.Context, ip string) (*Identity, error) {
	p := net.ParseIP(ip)
	if p == nil || !IsTailscaleIP(p) {
		return nil, errors.New("not a Tailscale address")
	}
	return &Identity{Login: OwnerLogin, Display: "Me", Node: ip}, nil
}

var (
	tsV4 = &net.IPNet{IP: net.IPv4(100, 64, 0, 0).To4(), Mask: net.CIDRMask(10, 32)}
	tsV6 = func() *net.IPNet { _, n, _ := net.ParseCIDR("fd7a:115c:a1e0::/48"); return n }()
)

// IsTailscaleIP reports whether ip is in Tailscale's address ranges.
func IsTailscaleIP(ip net.IP) bool { return tsV4.Contains(ip) || tsV6.Contains(ip) }

// Fake is a scripted tailnet for tests.
type Fake struct {
	Mu    sync.Mutex
	St    *Status
	Who   map[string]*Identity // ip → identity
	Calls int
}

func (f *Fake) Status(context.Context) (*Status, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.St == nil {
		return nil, ErrUnavailable
	}
	cp := *f.St
	cp.Peers = append([]Node(nil), f.St.Peers...)
	return &cp, nil
}

func (f *Fake) WhoIs(_ context.Context, ip string) (*Identity, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Calls++
	if id, ok := f.Who[ip]; ok {
		return id, nil
	}
	return nil, errors.New("unknown device")
}
