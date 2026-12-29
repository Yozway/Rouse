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
	// Asking the app's local API needs no second copy of the app, which can hang
	// when it's started by a service. Root may read what it takes.
	if _, err := os.Lstat(macAPIDir + "/ipnport"); err == nil && os.Geteuid() == 0 {
		cs = append(cs, command{api: macAPIDir})
	}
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
// root must not run a file someone else can replace. If it takes too long,
// everything it started is stopped with it: the Mac app can hang for good when
// Tailscale isn't set up yet, and we ask again every few seconds.
func runAs(c *exec.Cmd, uid int) {
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if uid != 0 && os.Geteuid() == 0 {
		c.SysProcAttr.Credential = &syscall.Credential{Uid: uint32(uid), Gid: 20} // 20 = staff
	}
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
}
