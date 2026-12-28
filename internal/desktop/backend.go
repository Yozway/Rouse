// Package desktop implements remote desktop: screen capture, change
// detection, JPEG-tile and H.264 encoding, input injection and clipboard,
// streamed over a message connection (WebSocket, or the helper pipe).
package desktop

import (
	"errors"
	"image"

	"github.com/yozway/rouse/internal/proto"
)

// ErrUnavailable means this machine can't share its screen right now.
var ErrUnavailable = errors.New("Remote desktop isn't available on this device right now.")

// Backend captures screens and injects input for one OS.
type Backend interface {
	Monitors() ([]proto.Monitor, error)
	// Capture returns the current image of a monitor (RGBA).
	Capture(m proto.Monitor) (*image.RGBA, error)
	Input
	Clipboard
	Close()
}

// Input injects mouse and keyboard events.
type Input interface {
	// MouseMove moves to absolute virtual-desktop pixel coordinates.
	MouseMove(x, y int)
	MouseButton(button int, down bool) // 0 left, 1 middle, 2 right, 3 back, 4 forward
	Wheel(dx, dy int)                  // in "clicks" (120 units on Windows)
	Key(code string, down bool)        // DOM KeyboardEvent.code
	Text(s string)
	CtrlAltDel()
}

// Clipboard reads and writes plain text.
type Clipboard interface {
	GetClipboard() (string, error)
	SetClipboard(string) error
}

// FileClipboard is implemented by backends that can put files on the
// clipboard, so that a paste drops them into the focused folder or app.
type FileClipboard interface {
	SetClipboardFiles(paths []string) error
}

// ClipboardStater is implemented by backends that can tell cheaply whether
// the clipboard changed, whatever it holds.
type ClipboardStater interface {
	ClipboardState() (seq uint32, empty bool)
}

// Encoded is a source that produces H.264 itself (Android MediaCodec).
type Encoded interface {
	Monitors() ([]proto.Monitor, error)
	// StartEncoded begins streaming Annex-B access units to out.
	StartEncoded(mon int, maxW, kbps, fps int, out func(au []byte, key bool)) error
	RequestKeyframe()
	StopEncoded()
	Input
	Clipboard
	// Touch gestures (phone screens).
	Tap(x, y int)
	Swipe(x1, y1, x2, y2, ms int)
	LongPress(x, y int)
	Global(action string) // back, home, recents, notifications, lock
	Close()
}

// Open returns the backend for this OS session (set per platform).
var Open func() (Backend, error) = openPlatform

// OpenEncoded is set by the Android bridge.
var OpenEncoded func() (Encoded, error)

// Available reports whether a desktop session could start, with a
// human-readable reason when not.
func Available() (bool, string) { return availablePlatform() }

// CADHook, when set, performs Ctrl+Alt+Del from the SYSTEM service
// (SendSAS only works there). The helper forwards the request.
var CADHook func()

// EnableDPIAwarenessIfWindows is a no-op elsewhere.
func EnableDPIAwarenessIfWindows() { enableDPI() }
