package wol

import (
	"bytes"
	"net"
	"testing"
)

func TestMagicPacket(t *testing.T) {
	m, err := ParseMAC("aabbccddeeff")
	if err != nil {
		t.Fatal(err)
	}
	p := MagicPacket(m)
	if len(p) != 102 || !bytes.Equal(p[:6], []byte{255, 255, 255, 255, 255, 255}) || !bytes.Equal(p[96:], m) {
		t.Fatal("bad packet")
	}
	if _, err := ParseMAC("nope"); err == nil {
		t.Fatal("accepted bad mac")
	}
}

func TestBroadcast(t *testing.T) {
	_, n, _ := net.ParseCIDR("192.168.1.37/24")
	if b := Broadcast(n); b.String() != "192.168.1.255" {
		t.Fatal(b)
	}
	_, n, _ = net.ParseCIDR("10.0.0.5/22")
	if b := Broadcast(n); b.String() != "10.0.3.255" {
		t.Fatal(b)
	}
}

func TestSubnets(t *testing.T) {
	if !SameSubnet([]string{"192.168.1.0/24"}, "192.168.1.9") || SameSubnet([]string{"192.168.1.0/24"}, "10.0.0.1") {
		t.Fatal("SameSubnet")
	}
	if !SubnetsOverlap([]string{"192.168.1.4/24"}, []string{"192.168.1.200/24"}) {
		t.Fatal("overlap")
	}
	if !IsVirtual("tailscale0") || IsVirtual("eth0") {
		t.Fatal("virtual")
	}
}
