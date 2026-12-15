package agent

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yozway/rouse/internal/config"
	"github.com/yozway/rouse/internal/desktop"
	"github.com/yozway/rouse/internal/proto"
)

func reqFrom(local, remote string) *http.Request {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = remote
	if local != "" {
		la := &net.TCPAddr{IP: net.ParseIP(local), Port: 8765}
		r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, net.Addr(la)))
	}
	return r
}

func TestLocalOnly(t *testing.T) {
	cases := []struct {
		local, remote string
		want          bool
	}{
		{"127.0.0.1", "127.0.0.1:5000", true},
		{"192.168.1.5", "192.168.1.9:5000", true},
		{"100.101.1.2", "100.90.3.4:5000", true},
		{"::ffff:192.168.1.5", "[::ffff:192.168.1.9]:5000", true},
		{"192.168.1.5", "8.8.8.8:5000", false}, // router port-forward
		{"203.0.113.7", "192.168.1.9:5000", false},
		{"", "127.0.0.1:5000", false}, // unknown local address: fail closed
		{"127.0.0.1", "garbage", false},
	}
	for _, c := range cases {
		if got := requestIsLocal(reqFrom(c.local, c.remote)); got != c.want {
			t.Errorf("local %s remote %s: got %v want %v", c.local, c.remote, got, c.want)
		}
	}
}

type consentUI struct {
	NoUI
	allow bool
	asked []string
}

func (u *consentUI) Consent(user, kind string) bool { u.asked = append(u.asked, kind); return u.allow }
func (u *consentUI) Lock() error                     { return nil }
func (u *consentUI) Desktop(desktop.Conn, desktop.Options) error {
	return nil
}

func testAgent(p proto.Privacy, ui UI) *Agent {
	a := &Agent{Cfg: &config.Agent{Privacy: p}, ui: ui}
	a.policy = proto.Policy{AllowControl: true}
	return a
}

func TestCommandsHonourAskFirst(t *testing.T) {
	ui := &consentUI{allow: false}
	a := testAgent(proto.Privacy{AllowControl: true, AskConsent: true}, ui)
	if r := a.command(proto.Command{Action: "exec", Shell: "sh", Script: "echo hi", User: "Mallory"}); r.OK || r.Error == "" {
		t.Fatal("script ran without consent")
	}
	// A made-up op: if the check ever broke, power.Do must not touch this PC.
	if r := a.command(proto.Command{Action: "power", Op: "test-noop"}); r.OK {
		t.Fatal("power action without consent")
	}
	if len(ui.asked) != 2 || ui.asked[0] != "script" || ui.asked[1] != "power-test-noop" {
		t.Fatalf("unexpected prompts: %v", ui.asked)
	}
	// Locking needs no prompt.
	if r := a.command(proto.Command{Action: "power", Op: "lock"}); !r.OK {
		t.Fatal("lock should work:", r.Error)
	}
}

func TestCommandsHonourControlOff(t *testing.T) {
	ui := &consentUI{allow: true}
	a := testAgent(proto.Privacy{AllowControl: false}, ui)
	if r := a.command(proto.Command{Action: "power", Op: "test-noop"}); r.OK {
		t.Fatal("power action allowed with remote control off")
	}
	if r := a.command(proto.Command{Action: "exec", Shell: "sh", Script: "exit 0"}); r.OK {
		t.Fatal("script allowed with remote control off")
	}
	if r := a.command(proto.Command{Action: "power", Op: "lock"}); !r.OK {
		t.Fatal("lock should still work:", r.Error)
	}
}
