//go:build windows

package main

// Double-click setup. A Rouse-Setup.exe from the dashboard is this same program
// with the Hub address and a one-time code appended (internal/setupfile). Opened
// from Explorer it asks Windows for admin rights (one "Yes"), installs itself to
// Program Files, opens the firewall for private networks and Tailscale only,
// joins the Hub and starts the service: the same steps as scripts/install.ps1.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/yozway/rouse/internal/config"
	"github.com/yozway/rouse/internal/setupfile"
	"golang.org/x/sys/windows"
)

const setupTitle = "Rouse setup"

var errCancelled = errors.New("cancelled")

// idOK is MessageBox's answer for the OK button.
const idOK = 1

// maybeSetup handles `rouse.exe` started with no arguments: a setup file runs
// setup, and a plain rouse.exe double-clicked in Explorer explains itself
// instead of flashing a console window. Returns false to carry on as before.
func maybeSetup() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	if _, _, err := setupfile.Read(exe); err == nil {
		startSetup(exe)
		return true
	}
	if startedFromExplorer() {
		msgBox("This is the Rouse program itself.\n\nTo add this PC to your Hub, use the setup file from your dashboard: Add device → Windows → Download setup file.", windows.MB_ICONINFORMATION)
		return true
	}
	return false
}

// startSetup asks for admin rights by starting itself again with "setup".
func startSetup(exe string) {
	if isAdmin() {
		runSetupOrExplain()
		return
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(exe)
	args, _ := windows.UTF16PtrFromString("setup")
	if err := windows.ShellExecute(0, verb, file, args, nil, windows.SW_SHOWNORMAL); err != nil {
		msgBox("Rouse wasn't installed: it needs your permission.\n\nDouble-click the setup file again and click Yes when Windows asks.", windows.MB_ICONWARNING)
	}
}

// cmdSetup is `rouse setup`, the elevated half of a double-click.
func cmdSetup() error {
	if !isAdmin() {
		return errors.New("Double-click Rouse-Setup.exe instead (it asks Windows for permission).")
	}
	runSetupOrExplain()
	return nil
}

func runSetupOrExplain() {
	fmt.Println()
	fmt.Println("  Rouse setup")
	fmt.Println("  ───────────")
	if err := runSetup(); err != nil {
		if errors.Is(err, errCancelled) {
			return
		}
		fmt.Println("\n  ✗", err)
		msgBox("Rouse couldn't be set up:\n\n"+err.Error(), windows.MB_ICONERROR)
		return
	}
	fmt.Println("\n  ✓ Done.")
	msgBox("Rouse is installed and connected. ✓\n\nThis PC now shows in your Rouse dashboard. Nothing else to do: Rouse starts by itself with Windows.", windows.MB_ICONINFORMATION)
}

func runSetup() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	d, progSize, err := setupfile.Read(self)
	if err != nil {
		if errors.Is(err, setupfile.ErrNone) {
			return errors.New("This isn't a setup file. Download one from your dashboard: Add device → Windows.")
		}
		return err
	}
	if cfg, err := config.LoadAgent(config.DataDir()); err == nil && cfg.Mode == "hub" {
		return errors.New("This PC is your Hub already, so it doesn't need adding.")
	}
	name := d.HubName
	if name == "" {
		name = d.Hub
	}
	// Release builds have no console window, so say what's about to happen and that it takes a moment.
	if msgBoxAsk(fmt.Sprintf("Rouse will be installed on this PC and connected to %s.\n\nIt takes about half a minute. A message tells you when it's done.\n\nClick OK to start.", name)) != idOK {
		return errCancelled
	}
	fmt.Printf("  Adding this PC to %s\n\n", name)

	dir := filepath.Join(os.Getenv("ProgramFiles"), "Rouse")
	target := filepath.Join(dir, "rouse.exe")
	if strings.EqualFold(filepath.Clean(self), filepath.Clean(target)) {
		return errors.New("Run the setup file from where you saved it, not from Program Files.")
	}

	step("Stopping any older Rouse")
	if _, err := os.Stat(target); err == nil {
		_ = quiet(target, "service", "stop")
		time.Sleep(2 * time.Second)
		// A service stuck starting can't be stopped normally; end Rouse's own processes (not this setup).
		_ = powershell(`Get-Process -Name rouse -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $env:ROUSE_EXE } | Stop-Process -Force`, target)
		time.Sleep(time.Second)
	}

	step("Copying Rouse to " + dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := copyProgram(self, progSize, target); err != nil {
		return fmt.Errorf("Couldn't copy Rouse: %w", err)
	}

	step("Allowing Rouse through the firewall (home network and Tailscale only)")
	// Same rules as install.ps1. Also: add Rouse to PATH, and give the service its
	// own copy of ffmpeg (it can't see the user's winget folder) for smooth video.
	script := `
$ErrorActionPreference = 'Stop'
$exe = $env:ROUSE_EXE; $dir = Split-Path $exe
$mp = [Environment]::GetEnvironmentVariable('Path', 'Machine')
if ($mp -notlike "*$dir*") { [Environment]::SetEnvironmentVariable('Path', "$mp;$dir", 'Machine') }
Get-NetFirewallRule -DisplayName 'Rouse*' -ErrorAction SilentlyContinue | Remove-NetFirewallRule
New-NetFirewallRule -DisplayName 'Rouse (private networks)' -Direction Inbound -Program $exe -Action Allow -Protocol TCP -LocalPort 8765 -Profile Private | Out-Null
New-NetFirewallRule -DisplayName 'Rouse (Tailscale)' -Direction Inbound -Program $exe -Action Allow -Protocol TCP -LocalPort 8765 -RemoteAddress 100.64.0.0/10 -Profile Any | Out-Null
$ff = Get-Command ffmpeg -ErrorAction SilentlyContinue
if ($ff) { New-Item -ItemType Directory -Force -Path (Join-Path $dir 'ffmpeg\bin') | Out-Null; Copy-Item $ff.Source (Join-Path $dir 'ffmpeg\bin\ffmpeg.exe') -Force }
`
	if err := powershell(script, target); err != nil {
		return fmt.Errorf("Couldn't set up the firewall: %w", err)
	}

	step("Joining " + name)
	if out, err := runExe(target, "enroll", d.Hub, d.Code); err != nil {
		return joinError(out, d.Hub)
	}

	step("Starting Rouse (it will start by itself with Windows from now on)")
	if out, err := runExe(target, "service", "install"); err != nil {
		return fmt.Errorf("Couldn't start the Rouse service: %s", lastLine(out))
	}
	return nil
}

// joinError turns enroll's output into advice a non-technical person can act on.
func joinError(out, hub string) error {
	l := strings.ToLower(out)
	switch {
	case strings.Contains(l, "expired") || strings.Contains(l, "invalid") || strings.Contains(l, "code"):
		return errors.New("This setup file has expired or was already used.\n\nAsk for a new one (they work once, for 24 hours).")
	case strings.Contains(l, "connect") || strings.Contains(l, "timeout") || strings.Contains(l, "no such host") || strings.Contains(l, "refused"):
		return fmt.Errorf("Couldn't reach the Hub (%s).\n\nCheck that Tailscale is on and signed in on this PC, then double-click the setup file again.", hub)
	}
	return fmt.Errorf("Couldn't join the Hub: %s", lastLine(out))
}

func copyProgram(src string, size int64, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".new"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.CopyN(out, in, size); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

func step(s string) { fmt.Println("  ›", s) }

// run starts the installed rouse.exe and returns what it printed.
func runExe(exe string, args ...string) (string, error) {
	c := exec.Command(exe, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := c.CombinedOutput()
	return string(out), err
}

func quiet(exe string, args ...string) error { _, err := runExe(exe, args...); return err }

func powershell(script, exe string) error {
	c := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	c.Env = append(os.Environ(), "ROUSE_EXE="+exe)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := c.CombinedOutput()
	if err != nil {
		return errors.New(lastLine(string(out)))
	}
	return nil
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(strings.TrimLeft(lines[i], "✗ ")); l != "" {
			return l
		}
	}
	return "unknown error"
}

func msgBox(text string, icon uint32) {
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString(setupTitle)
	_, _ = windows.MessageBox(0, t, c, icon|windows.MB_OK|windows.MB_SETFOREGROUND)
}

func msgBoxAsk(text string) int32 {
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString(setupTitle)
	r, _ := windows.MessageBox(0, t, c, windows.MB_ICONQUESTION|windows.MB_OKCANCEL|windows.MB_SETFOREGROUND)
	return r
}

var procGetConsoleProcessList = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleProcessList")

// startedFromExplorer reports whether we own our console alone, which is what
// happens when a console program is double-clicked rather than run from a terminal.
func startedFromExplorer() bool {
	var ids [2]uint32
	n, _, _ := procGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&ids[0])), 2)
	return n == 1
}
