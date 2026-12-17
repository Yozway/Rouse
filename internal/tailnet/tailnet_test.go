package tailnet

import "testing"

const statusJSON = `{"BackendState":"Running",
"Self":{"ID":"n1","HostName":"gaming-pc","DNSName":"gaming-pc.tail1.ts.net.","OS":"windows","TailscaleIPs":["100.1.1.1","fd7a:115c:a1e0::1"],"Online":true,"UserID":7},
"Peer":{"k2":{"ID":"n2","HostName":"laptop","DNSName":"laptop.tail1.ts.net.","OS":"windows","TailscaleIPs":["100.1.1.2"],"Online":false,"UserID":7},
        "k3":{"ID":"n3","HostName":"server","OS":"linux","TailscaleIPs":["100.1.1.3"],"Online":true,"UserID":9,"Tags":["tag:srv"]}},
"User":{"7":{"LoginName":"me@example.com"},"9":{"LoginName":"other@example.com"}}}`

func TestParseStatus(t *testing.T) {
	st, err := ParseStatus([]byte(statusJSON))
	if err != nil {
		t.Fatal(err)
	}
	if st.Self.Login != "me@example.com" || st.Self.DNSName != "gaming-pc.tail1.ts.net" || !st.Self.IsSelf {
		t.Fatalf("%+v", st.Self)
	}
	if len(st.Peers) != 2 {
		t.Fatal(len(st.Peers))
	}
	for _, p := range st.Peers {
		if p.ID == "n3" && (!p.IsTagged || p.Login != "other@example.com") {
			t.Fatalf("%+v", p)
		}
	}
	if _, err := ParseStatus([]byte(`{"BackendState":"Stopped"}`)); err != ErrUnavailable {
		t.Fatal("stopped tailscale accepted")
	}
}

func TestParseWhoIs(t *testing.T) {
	id, err := ParseWhoIs([]byte(`{"Node":{"StableID":"n2","Name":"laptop.tail1.ts.net.","Hostinfo":{"Hostname":"laptop"}},"UserProfile":{"ID":7,"LoginName":"me@example.com","DisplayName":"Me"}}`))
	if err != nil || id.Login != "me@example.com" || id.Node != "laptop" || id.NodeID != "n2" {
		t.Fatal(id, err)
	}
	if _, err := ParseWhoIs([]byte(`{}`)); err == nil {
		t.Fatal("empty whois accepted")
	}
}

func TestTrustAll(t *testing.T) {
	if _, err := (TrustAll{}).WhoIs(nil, "192.168.1.5"); err == nil {
		t.Fatal("LAN address trusted")
	}
	if id, err := (TrustAll{}).WhoIs(nil, "100.100.1.2"); err != nil || id.Login != OwnerLogin {
		t.Fatal(id, err)
	}
}
