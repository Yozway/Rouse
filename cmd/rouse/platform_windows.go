//go:build windows

package main

import (
	"os"
	"os/exec"
	"strings"
	"syscall"

	"github.com/yozway/rouse/internal/agent"
	"github.com/yozway/rouse/internal/desktop"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func isAdmin() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

func runningAsSystem() bool {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	return err == nil && u.User.Sid.IsWellKnown(windows.WinLocalSystemSid)
}

func installingUser() string { return "" }

func setupPlatformHooks(a *agent.Agent) {
	// Ctrl+Alt+Del must come from the SYSTEM service.
	agent.CADHook = func() { _ = desktop.SendSAS() }
}

const runKey = `SOFTWARE\Microsoft\Windows\CurrentVersion\Run`

func installHelperAutostart() error {
	exe, _ := os.Executable()
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.SetStringValue("RouseHelper", `"`+exe+`" session-helper`); err != nil {
		return err
	}
	// Allow services to send Ctrl+Alt+Del (SoftwareSASGeneration = 1: services).
	if p, _, err := registry.CreateKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System`, registry.SET_VALUE); err == nil {
		_ = p.SetDWordValue("SoftwareSASGeneration", 1)
		p.Close()
	}
	return nil
}

func removeHelperAutostart() {
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, runKey, registry.SET_VALUE); err == nil {
		_ = k.DeleteValue("RouseHelper")
		k.Close()
	}
	c := exec.Command("taskkill", "/F", "/IM", "rouse.exe", "/FI", "SESSION ne 0")
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = c.Run()
}

func startHelperNow() {
	exe, _ := os.Executable()
	if strings.Contains(strings.ToLower(exe), "rouse") {
		c := exec.Command(exe, "session-helper")
		c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x00000008 /*DETACHED_PROCESS*/}
		_ = c.Start()
	}
}
