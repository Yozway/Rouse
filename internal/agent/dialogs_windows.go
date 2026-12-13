//go:build windows

package agent

import (
	"os/exec"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32            = windows.NewLazySystemDLL("user32.dll")
	procMsgBoxTimeout = user32.NewProc("MessageBoxTimeoutW")
	procLock          = user32.NewProc("LockWorkStation")
)

const (
	mbYesNo       = 0x04
	mbIconWarning = 0x30
	mbIconInfo    = 0x40
	mbDefButton2  = 0x100
	mbTopmost     = 0x40000
	mbSetFg       = 0x10000
	idYes         = 6
)

func msgBox(title, text string, flags uint32, timeoutMS uint32) int {
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(text)
	r, _, _ := procMsgBoxTimeout.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), uintptr(flags), 0, uintptr(timeoutMS))
	return int(r)
}

func askYesNo(title, text string) bool {
	return msgBox(title, text, mbYesNo|mbIconWarning|mbDefButton2|mbTopmost|mbSetFg, 30000) == idYes
}

func showInfo(title, text string) {
	msgBox(title, text, mbIconInfo|mbTopmost|mbSetFg, 0)
}

func notify(title, text string) {
	// A toast via PowerShell (no extra dependencies).
	ps := `[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] > $null;` +
		`$t = [Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent([Windows.UI.Notifications.ToastTemplateType]::ToastText02);` +
		`$x = $t.GetElementsByTagName('text'); $x.Item(0).AppendChild($t.CreateTextNode('` + psq(title) + `')) > $null; $x.Item(1).AppendChild($t.CreateTextNode('` + psq(text) + `')) > $null;` +
		`[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('Rouse').Show([Windows.UI.Notifications.ToastNotification]::new($t))`
	c := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", ps)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	_ = c.Start()
}

func psq(s string) string { return strings.ReplaceAll(s, "'", "''") }

func askText(title, prompt string) string {
	ps := `Add-Type -AssemblyName Microsoft.VisualBasic; [Microsoft.VisualBasic.Interaction]::InputBox('` + psq(prompt) + `', '` + psq(title) + `', '')`
	c := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", ps)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := c.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func lockScreen() error {
	r, _, e := procLock.Call()
	if r == 0 {
		return e
	}
	return nil
}
