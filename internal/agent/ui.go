package agent

import (
	"github.com/yozway/rouse/internal/desktop"
)

// UI is everything that must happen in the signed-in person's session:
// consent prompts, messages, the session indicator, lock, and the desktop
// itself. On desktops running as a service it is the session helper; in the
// foreground it is local; on Android it is the Kotlin app.
type UI interface {
	// Consent asks the person at the device. Returns false on deny/timeout (30 s).
	Consent(user, kind string) bool
	// Message shows a message from a dashboard user.
	Message(from, text string)
	// Indicator updates the visible "someone is connected" state.
	Indicator(sessions []SessionInfo)
	// Lock locks the screen.
	Lock() error
	// Desktop runs a remote desktop session on c.
	Desktop(c desktop.Conn, opt desktop.Options) error
	// DesktopAvailable says whether Desktop can work right now.
	DesktopAvailable() (bool, string)
}

// SessionInfo describes one active remote session (for the indicator).
type SessionInfo struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	User  string `json:"user"`
	Since int64  `json:"since"`
}

// NoUI is used when nobody is signed in (headless server, no helper yet).
type NoUI struct{}

func (NoUI) Consent(string, string) bool { return false }
func (NoUI) Message(string, string)      {}
func (NoUI) Indicator([]SessionInfo)     {}
func (NoUI) Lock() error                 { return errNoUser }
func (NoUI) Desktop(c desktop.Conn, _ desktop.Options) error {
	c.WriteMessage(false, []byte(`{"t":"error","message":"Nobody is signed in on this device, so there's no screen to show."}`))
	c.Close()
	return errNoUser
}
func (NoUI) DesktopAvailable() (bool, string) {
	return false, "Nobody is signed in on this device."
}

type uiErr string

func (e uiErr) Error() string { return string(e) }

const errNoUser = uiErr("Nobody is signed in on this device.")
