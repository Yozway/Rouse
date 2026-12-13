//go:build (linux && !android) || darwin

package agent

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

func osaEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
}

// askYesNo shows a modal question; false on No, timeout, or no dialog tool.
func askYesNo(title, text string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 31*time.Second)
	defer cancel()
	if runtime.GOOS == "darwin" {
		script := `display dialog "` + osaEscape(text) + `" with title "` + osaEscape(title) + `" buttons {"Deny", "Allow"} default button "Deny" cancel button "Deny" giving up after 30 with icon caution`
		out, err := exec.CommandContext(ctx, "osascript", "-e", script).Output()
		return err == nil && strings.Contains(string(out), "button returned:Allow") && !strings.Contains(string(out), "gave up:true")
	}
	if p, err := exec.LookPath("zenity"); err == nil {
		return exec.CommandContext(ctx, p, "--question", "--title="+title, "--text="+text, "--ok-label=Allow", "--cancel-label=Deny", "--timeout=30", "--default-cancel").Run() == nil
	}
	if p, err := exec.LookPath("kdialog"); err == nil {
		return exec.CommandContext(ctx, p, "--title", title, "--yesno", text, "--yes-label", "Allow", "--no-label", "Deny").Run() == nil
	}
	notify(title, "A remote session was denied because this computer has no dialog tool (install zenity).")
	return false
}

func showInfo(title, text string) {
	if runtime.GOOS == "darwin" {
		_ = exec.Command("osascript", "-e", `display dialog "`+osaEscape(text)+`" with title "`+osaEscape(title)+`" buttons {"OK"} default button "OK"`).Run()
		return
	}
	if p, err := exec.LookPath("zenity"); err == nil {
		_ = exec.Command(p, "--info", "--title="+title, "--text="+text, "--no-markup").Run()
		return
	}
	if p, err := exec.LookPath("kdialog"); err == nil {
		_ = exec.Command(p, "--title", title, "--msgbox", text).Run()
		return
	}
	notify(title, text)
}

// askText asks the person to type a reply ("" if cancelled).
func askText(title, prompt string) string {
	if runtime.GOOS == "darwin" {
		out, err := exec.Command("osascript", "-e", `text returned of (display dialog "`+osaEscape(prompt)+`" with title "`+osaEscape(title)+`" default answer "")`).Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	if p, err := exec.LookPath("zenity"); err == nil {
		out, err := exec.Command(p, "--entry", "--title="+title, "--text="+prompt).Output()
		if err == nil {
			return strings.TrimSpace(string(out))
		}
	}
	if p, err := exec.LookPath("kdialog"); err == nil {
		out, err := exec.Command(p, "--title", title, "--inputbox", prompt).Output()
		if err == nil {
			return strings.TrimSpace(string(out))
		}
	}
	return ""
}

func notify(title, text string) {
	if runtime.GOOS == "darwin" {
		_ = exec.Command("osascript", "-e", `display notification "`+osaEscape(text)+`" with title "`+osaEscape(title)+`"`).Start()
		return
	}
	if p, err := exec.LookPath("notify-send"); err == nil {
		_ = exec.Command(p, "-a", "Rouse", "-u", "critical", title, text).Start()
	}
}

func lockScreen() error {
	if runtime.GOOS == "darwin" {
		// Ctrl+Cmd+Q locks the screen on macOS 10.13+.
		err := exec.Command("osascript", "-e", `tell application "System Events" to keystroke "q" using {control down, command down}`).Run()
		if err != nil {
			return exec.Command("pmset", "displaysleepnow").Run()
		}
		return nil
	}
	for _, c := range [][]string{{"loginctl", "lock-session"}, {"xdg-screensaver", "lock"}, {"gnome-screensaver-command", "-l"}, {"dm-tool", "lock"}} {
		if p, err := exec.LookPath(c[0]); err == nil {
			if exec.Command(p, c[1:]...).Run() == nil {
				return nil
			}
		}
	}
	return uiErr("Rouse couldn't lock this screen.")
}
