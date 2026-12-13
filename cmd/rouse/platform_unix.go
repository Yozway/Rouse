//go:build !windows && !android

package main

import (
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"

	"github.com/yozway/rouse/internal/agent"
)

func isAdmin() bool         { return os.Geteuid() == 0 }
func runningAsSystem() bool { return os.Geteuid() == 0 }

// installingUser: the person who ran sudo (terminals open as them).
func installingUser() string {
	if u := os.Getenv("SUDO_USER"); u != "" && u != "root" {
		return u
	}
	if u, err := user.Current(); err == nil && u.Username != "root" {
		return u.Username
	}
	return ""
}

func setupPlatformHooks(a *agent.Agent) {}

const linuxAutostart = "/etc/xdg/autostart/rouse-helper.desktop"
const macAgentPlist = "/Library/LaunchAgents/com.rouse.helper.plist"

func installHelperAutostart() error {
	exe, _ := os.Executable()
	exe, _ = filepath.EvalSymlinks(exe)
	if runtime.GOOS == "darwin" {
		plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>com.rouse.helper</string>
<key>ProgramArguments</key><array><string>` + exe + `</string><string>session-helper</string></array>
<key>RunAtLoad</key><true/><key>KeepAlive</key><true/>
<key>LimitLoadToSessionType</key><string>Aqua</string>
<key>ProcessType</key><string>Interactive</string>
</dict></plist>
`
		return os.WriteFile(macAgentPlist, []byte(plist), 0o644)
	}
	desk := `[Desktop Entry]
Type=Application
Name=Rouse
Comment=Shows when someone is connected, and lets Rouse share this screen
Exec=` + exe + ` session-helper
Icon=rouse
X-GNOME-Autostart-enabled=true
NoDisplay=true
`
	_ = os.MkdirAll(filepath.Dir(linuxAutostart), 0o755)
	return os.WriteFile(linuxAutostart, []byte(desk), 0o644)
}

func removeHelperAutostart() {
	_ = os.Remove(linuxAutostart)
	if runtime.GOOS == "darwin" {
		_ = exec.Command("launchctl", "bootout", "gui/"+os.Getenv("SUDO_UID"), macAgentPlist).Run()
		_ = os.Remove(macAgentPlist)
	}
}

// startHelperNow launches the helper for the person who ran the installer.
func startHelperNow() {
	if runtime.GOOS == "darwin" {
		if uid := os.Getenv("SUDO_UID"); uid != "" {
			_ = exec.Command("launchctl", "bootstrap", "gui/"+uid, macAgentPlist).Run()
		}
		return
	}
	u := os.Getenv("SUDO_USER")
	if u == "" || os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return // starts at next sign-in
	}
	exe, _ := os.Executable()
	c := exec.Command("sudo", "-u", u, "--preserve-env=DISPLAY,WAYLAND_DISPLAY,XAUTHORITY,DBUS_SESSION_BUS_ADDRESS,XDG_RUNTIME_DIR", exe, "session-helper")
	_ = c.Start()
}
