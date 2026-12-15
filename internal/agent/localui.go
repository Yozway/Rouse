package agent

import (
	"fmt"
	"sync"

	"github.com/yozway/rouse/internal/desktop"
)

// LocalUI runs in the signed-in person's session (the helper, or a
// foreground agent). OnIndicator lets the tray react.
type LocalUI struct {
	mu          sync.Mutex
	OnIndicator func([]SessionInfo)
	last        int
}

func kindLabel(kind string) string {
	switch kind {
	case "desktop":
		return "see and control this screen"
	case "desktop-view":
		return "see this screen"
	case "terminal":
		return "open a terminal on this device"
	case "files":
		return "browse files on this device"
	case "script":
		return "run a script on this device"
	case "update":
		return "update Rouse on this device"
	case "uninstall":
		return "remove Rouse from this device"
	case "power-shutdown":
		return "shut down this device"
	case "power-restart":
		return "restart this device"
	case "power-sleep":
		return "put this device to sleep"
	}
	if len(kind) > 6 && kind[:6] == "power-" {
		return "change this device's power (" + kind[6:] + ")"
	}
	return kind
}

func (u *LocalUI) Consent(user, kind string) bool {
	return askYesNo("Rouse: allow remote access?",
		fmt.Sprintf("%s wants to %s.\n\nAllow? (Rouse will deny automatically in 30 seconds.)", user, kindLabel(kind)))
}

func (u *LocalUI) Message(from, text string) {
	go showInfo("Message from "+from+" (Rouse)", text)
}

func (u *LocalUI) Indicator(s []SessionInfo) {
	u.mu.Lock()
	prev := u.last
	u.last = len(s)
	cb := u.OnIndicator
	u.mu.Unlock()
	if cb != nil {
		cb(s)
	}
	if len(s) > prev && len(s) > 0 {
		last := s[len(s)-1]
		notify("Rouse: remote session started", fmt.Sprintf("%s is connected (%s).", last.User, last.Kind))
	}
	if len(s) == 0 && prev > 0 {
		notify("Rouse", "The remote session ended.")
	}
}

func (u *LocalUI) Lock() error { return lockScreen() }

func (u *LocalUI) Desktop(c desktop.Conn, opt desktop.Options) error {
	return desktop.Serve(c, opt)
}

func (u *LocalUI) DesktopAvailable() (bool, string) { return desktop.Available() }
