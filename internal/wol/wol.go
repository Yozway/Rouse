// Package wol sends Wake-on-LAN magic packets and probes TCP ports.
package wol

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

// ParseMAC accepts aa:bb:cc:dd:ee:ff, aa-bb-..., or aabbccddeeff.
func ParseMAC(s string) (net.HardwareAddr, error) {
	s = strings.TrimSpace(s)
	if len(s) == 12 && !strings.ContainsAny(s, ":-.") {
		var b strings.Builder
		for i := 0; i < 12; i += 2 {
			if i > 0 {
				b.WriteByte(':')
			}
			b.WriteString(s[i : i+2])
		}
		s = b.String()
	}
	m, err := net.ParseMAC(s)
	if err != nil || len(m) != 6 {
		return nil, fmt.Errorf("%q isn't a valid MAC address. It looks like AA:BB:CC:DD:EE:FF", s)
	}
	return m, nil
}

// MagicPacket builds FF×6 + MAC×16.
func MagicPacket(mac net.HardwareAddr) []byte {
	p := make([]byte, 0, 102)
	for i := 0; i < 6; i++ {
		p = append(p, 0xFF)
	}
	for i := 0; i < 16; i++ {
		p = append(p, mac...)
	}
	return p
}

// Broadcast returns the directed broadcast address of an IPv4 network.
func Broadcast(n *net.IPNet) net.IP {
	ip := n.IP.To4()
	if ip == nil {
		return nil
	}
	mask := net.IP(n.Mask).To4()
	if mask == nil && len(n.Mask) == 4 {
		mask = net.IP(n.Mask)
	}
	if mask == nil {
		return nil
	}
	b := binary.BigEndian.Uint32(ip) | ^binary.BigEndian.Uint32(mask)
	out := make(net.IP, 4)
	binary.BigEndian.PutUint32(out, b)
	return out
}

var cgnat = &net.IPNet{IP: net.IPv4(100, 64, 0, 0).To4(), Mask: net.CIDRMask(10, 32)}

// IsVirtual reports interfaces that must not carry wake packets.
func IsVirtual(name string) bool {
	n := strings.ToLower(name)
	for _, p := range []string{"tailscale", "utun", "tun", "wg", "docker", "veth", "br-", "virbr", "vmnet", "vboxnet", "zt", "lo"} {
		if strings.HasPrefix(n, p) {
			return true
		}
	}
	return false
}

// PhysicalNets lists IPv4 networks on physical, up interfaces.
func PhysicalNets() []struct {
	Iface string
	Net   *net.IPNet
} {
	var out []struct {
		Iface string
		Net   *net.IPNet
	}
	ifs, _ := net.Interfaces()
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 || IsVirtual(ifc.Name) {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.To4() == nil || cgnat.Contains(ipn.IP) || ipn.IP.IsLinkLocalUnicast() {
				continue
			}
			out = append(out, struct {
				Iface string
				Net   *net.IPNet
			}{ifc.Name, ipn})
		}
	}
	return out
}

// Dialer lets Android bind sockets to the Wi-Fi network (Tailscale's VPN
// would otherwise swallow the broadcast). nil = default.
var Dialer func(local *net.UDPAddr) (*net.UDPConn, error)

// Send wakes mac. extra is an optional broadcast or unicast IP to also target.
// It sends to every physical subnet's broadcast and 255.255.255.255, on
// ports 9 and 7, three times 100 ms apart.
func Send(macStr, extra string) error {
	mac, err := ParseMAC(macStr)
	if err != nil {
		return err
	}
	pkt := MagicPacket(mac)
	nets := PhysicalNets()
	type target struct {
		local *net.UDPAddr
		dst   net.IP
	}
	var targets []target
	for _, n := range nets {
		targets = append(targets, target{&net.UDPAddr{IP: n.Net.IP}, Broadcast(n.Net)})
		targets = append(targets, target{&net.UDPAddr{IP: n.Net.IP}, net.IPv4bcast})
	}
	if extra != "" {
		if ip := net.ParseIP(extra); ip != nil {
			targets = append(targets, target{nil, ip})
		}
	}
	if len(nets) == 0 {
		targets = append(targets, target{nil, net.IPv4bcast})
	}
	sent := 0
	var lastErr error
	for round := 0; round < 3; round++ {
		for _, t := range targets {
			conn, err := openUDP(t.local)
			if err != nil {
				lastErr = err
				continue
			}
			for _, port := range []int{9, 7} {
				if _, err := conn.WriteToUDP(pkt, &net.UDPAddr{IP: t.dst, Port: port}); err == nil {
					sent++
				} else {
					lastErr = err
				}
			}
			conn.Close()
		}
		if round < 2 {
			time.Sleep(100 * time.Millisecond)
		}
	}
	if sent == 0 {
		if lastErr == nil {
			lastErr = errors.New("no network interface")
		}
		return fmt.Errorf("couldn't send the wake signal: %v", lastErr)
	}
	return nil
}

func openUDP(local *net.UDPAddr) (*net.UDPConn, error) {
	if Dialer != nil {
		return Dialer(local)
	}
	if local == nil {
		local = &net.UDPAddr{}
	}
	c, err := net.ListenUDP("udp4", local)
	if err != nil {
		return nil, err
	}
	if err := setBroadcast(c); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

// Probe returns true if any of the TCP ports on host accepts a connection.
func Probe(ctx context.Context, host string, ports []int) bool {
	if len(ports) == 0 {
		ports = []int{8765, 22, 3389, 445, 80, 5900}
	}
	ctx, cancel := context.WithTimeout(ctx, 800*time.Millisecond)
	defer cancel()
	var wg sync.WaitGroup
	ok := make(chan struct{}, len(ports))
	for _, p := range ports {
		wg.Add(1)
		go func(p int) {
			defer wg.Done()
			var d net.Dialer
			c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, fmt.Sprint(p)))
			if err == nil {
				c.Close()
				ok <- struct{}{}
			}
		}(p)
	}
	wg.Wait()
	return len(ok) > 0
}

// SameSubnet reports whether ip falls into any of the CIDRs.
func SameSubnet(cidrs []string, ip string) bool {
	p := net.ParseIP(ip)
	if p == nil {
		return false
	}
	for _, c := range cidrs {
		if _, n, err := net.ParseCIDR(c); err == nil && n.Contains(p) {
			return true
		}
	}
	return false
}

// SubnetsOverlap reports whether two CIDR lists share a network.
func SubnetsOverlap(a, b []string) bool {
	for _, x := range a {
		_, nx, err := net.ParseCIDR(x)
		if err != nil {
			continue
		}
		for _, y := range b {
			_, ny, err := net.ParseCIDR(y)
			if err == nil && nx.String() == ny.String() {
				return true
			}
		}
	}
	return false
}
