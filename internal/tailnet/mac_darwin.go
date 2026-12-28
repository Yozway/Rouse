package tailnet

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

const macApp = "/Applications/Tailscale.app/Contents/MacOS/Tailscale"

// macCommands lists the ways to run tailscale on a Mac, best first. Our service
// doesn't have Homebrew's folders in its PATH, so they are spelled out.
func macCommands() []command {
	var cs []command
	if _, err := os.Stat(macApp); err == nil {
		cs = append(cs, command{argv: []string{macApp}})
		// The App Store version runs as the person at the screen and may not
		// answer root, so also ask as them.
		if uid := consoleUser(); uid != 0 && os.Geteuid() == 0 {
			cs = append(cs, command{argv: []string{"/bin/launchctl", "asuser", fmt.Sprint(uid),
				"/usr/bin/sudo", "-n", "-u", fmt.Sprintf("#%d", uid), "/usr/bin/env", cliEnv, macApp}})
		}
	}
	for _, p := range []string{"/opt/homebrew/bin/tailscale", "/usr/local/bin/tailscale"} {
		if real, err := filepath.EvalSymlinks(p); err == nil && real != macApp {
			cs = append(cs, command{argv: []string{real}, uid: ownerOf(real)})
		}
	}
	return cs
}

func ownerOf(path string) int {
	if fi, err := os.Stat(path); err == nil {
		if st, ok := fi.Sys().(*syscall.Stat_t); ok {
			return int(st.Uid)
		}
	}
	return 0
}

// consoleUser is the user signed in at the screen, or 0.
func consoleUser() int { return ownerOf("/dev/console") }

// runAs runs a program that belongs to a user (Homebrew's do) as that user:
// root must not run a file someone else can replace.
func runAs(c *exec.Cmd, uid int) {
	if uid != 0 && os.Geteuid() == 0 {
		c.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(uid), Gid: 20}} // 20 = staff
	}
}
