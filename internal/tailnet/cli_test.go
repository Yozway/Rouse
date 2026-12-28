//go:build !windows

package tailnet

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// fakeMacApp behaves like Tailscale's Mac app: it only acts as the command line
// tool when told to, or when it looks like it was started from a terminal.
const fakeMacApp = `#!/bin/sh
if [ -z "$TAILSCALE_BE_CLI$TERM$PS1" ]; then echo "The Tailscale GUI failed to start" >&2; exit 1; fi
case "$1" in
status) echo '{"BackendState":"Running","Self":{"ID":"n1","HostName":"mac","DNSName":"mac.tail1.ts.net.","OS":"macOS","UserID":7},"User":{"7":{"LoginName":"octocat@github"}}}' ;;
whois) echo '{"Node":{"StableID":"n2","Name":"iphone.tail1.ts.net."},"UserProfile":{"ID":7,"LoginName":"octocat@github"}}' ;;
esac
`

func script(t *testing.T, body string) command {
	t.Helper()
	p := filepath.Join(t.TempDir(), "tailscale")
	if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return command{argv: []string{p}}
}

func client(cs ...command) *CLI {
	c := New()
	c.find = func() []command { return cs }
	return c
}

// A background service has no terminal variables; the Mac app must still answer.
func TestMacAppFromService(t *testing.T) {
	for _, k := range []string{"TERM", "PS1", "TAILSCALE_BE_CLI"} {
		t.Setenv(k, "")
	}
	c := client(script(t, fakeMacApp))
	id, err := c.WhoIs(context.Background(), "100.64.0.2")
	if err != nil || id.Login != "octocat@github" {
		t.Fatal(id, err)
	}
	if st, err := c.Status(context.Background()); err != nil || st.Self.Login != "octocat@github" {
		t.Fatal(st, err)
	}
}

// With two copies installed, use the one that reaches the running Tailscale.
func TestFallsBackToWorkingCommand(t *testing.T) {
	broken := script(t, "#!/bin/sh\necho 'failed to connect to local Tailscale service' >&2\nexit 1\n")
	stopped := script(t, "#!/bin/sh\necho '{\"BackendState\":\"Stopped\",\"Self\":{}}'\n")
	c := client(broken, stopped, script(t, fakeMacApp))
	if id, err := c.WhoIs(context.Background(), "100.64.0.2"); err != nil || id.Node != "iphone" {
		t.Fatal(id, err)
	}
	if _, err := client(broken, stopped).WhoIs(context.Background(), "100.64.0.2"); err != ErrUnavailable {
		t.Fatal(err)
	}
	if _, err := client().Status(context.Background()); err != ErrUnavailable {
		t.Fatal(err)
	}
}
