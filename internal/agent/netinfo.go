package agent

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/yozway/rouse/internal/proto"
	"github.com/yozway/rouse/internal/wol"
)

var tsV4 = &net.IPNet{IP: net.IPv4(100, 64, 0, 0).To4(), Mask: net.CIDRMask(10, 32)}
var tsV6 = func() *net.IPNet { _, n, _ := net.ParseCIDR("fd7a:115c:a1e0::/48"); return n }()

// IsTailscale reports whether ip is a Tailscale address.
func IsTailscale(ip net.IP) bool { return tsV4.Contains(ip) || tsV6.Contains(ip) }

// IsAllowedLocal reports whether the agent may serve on this local address:
// loopback, Tailscale or private LAN ranges. Never public addresses.
func IsAllowedLocal(ip net.IP) bool {
	if v4 := ip.To4(); v4 != nil {
		ip = v4 // treat ::ffff:a.b.c.d like a.b.c.d
	}
	return ip.IsLoopback() || IsTailscale(ip) || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

// Addresses discovers how this device can be reached.
func Addresses() (proto.Addresses, []string) {
	a := proto.Addresses{Tailscale: []string{}, LAN: []string{}, Subnets: []string{}}
	macs := []string{}
	ifs, _ := net.Interfaces()
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		physical := !wol.IsVirtual(ifc.Name)
		hasLAN := false
		for _, ad := range addrs {
			ipn, ok := ad.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipn.IP
			switch {
			case IsTailscale(ip):
				if ip.To4() != nil {
					a.Tailscale = append([]string{ip.String()}, a.Tailscale...)
				} else {
					a.Tailscale = append(a.Tailscale, ip.String())
				}
			case ip.To4() != nil && ip.IsPrivate() && physical:
				a.LAN = append(a.LAN, ip.String())
				a.Subnets = append(a.Subnets, ipn.String())
				hasLAN = true
			}
		}
		if physical && hasLAN && len(ifc.HardwareAddr) == 6 {
			macs = append(macs, ifc.HardwareAddr.String())
			if isWired(ifc.Name) {
				a.Wired = true
			}
		}
	}
	a.MagicDNS = magicDNS()
	return a, macs
}

func isWired(name string) bool {
	switch runtime.GOOS {
	case "linux":
		if _, err := os.Stat("/sys/class/net/" + name + "/wireless"); err == nil {
			return false
		}
		return strings.HasPrefix(name, "e")
	case "windows":
		n := strings.ToLower(name)
		return strings.Contains(n, "ethernet") && !strings.Contains(n, "wi-fi")
	case "darwin":
		return false // en0 is usually Wi-Fi on laptops; unknown
	}
	return false
}

var magicCache struct {
	at  time.Time
	val string
}

// magicDNS asks the local Tailscale for this machine's MagicDNS name.
func magicDNS() string {
	if time.Since(magicCache.at) < 5*time.Minute {
		return magicCache.val
	}
	magicCache.at = time.Now()
	bin := "tailscale"
	if runtime.GOOS == "windows" {
		bin = `C:\Program Files\Tailscale\tailscale.exe`
	} else if runtime.GOOS == "darwin" {
		if _, err := os.Stat("/Applications/Tailscale.app/Contents/MacOS/Tailscale"); err == nil {
			bin = "/Applications/Tailscale.app/Contents/MacOS/Tailscale"
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "status", "--self", "--peers=false", "--json").Output()
	if err != nil {
		return magicCache.val
	}
	var st struct {
		Self struct {
			DNSName string `json:"DNSName"`
		} `json:"Self"`
	}
	if json.Unmarshal(out, &st) == nil {
		magicCache.val = strings.TrimSuffix(st.Self.DNSName, ".")
	}
	return magicCache.val
}
