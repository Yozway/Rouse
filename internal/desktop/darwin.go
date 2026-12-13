//go:build darwin && cgo

package desktop

/*
#cgo LDFLAGS: -framework CoreGraphics -framework ApplicationServices
#include <CoreGraphics/CoreGraphics.h>
#include <ApplicationServices/ApplicationServices.h>

static int rouse_has_access(void) { return AXIsProcessTrusted() ? 1 : 0; }
static int rouse_has_screen(void) {
    if (__builtin_available(macOS 10.15, *)) { return CGPreflightScreenCaptureAccess() ? 1 : 0; }
    return 1;
}
static void rouse_request_screen(void) {
    if (__builtin_available(macOS 10.15, *)) { CGRequestScreenCaptureAccess(); }
}
static void rouse_move(double x, double y, int dragButton) {
    CGEventType t = kCGEventMouseMoved;
    CGMouseButton b = kCGMouseButtonLeft;
    if (dragButton == 0) { t = kCGEventLeftMouseDragged; }
    if (dragButton == 2) { t = kCGEventRightMouseDragged; b = kCGMouseButtonRight; }
    if (dragButton == 1) { t = kCGEventOtherMouseDragged; b = kCGMouseButtonCenter; }
    CGEventRef e = CGEventCreateMouseEvent(NULL, t, CGPointMake(x, y), b);
    CGEventPost(kCGHIDEventTap, e);
    CFRelease(e);
}
static void rouse_button(double x, double y, int button, int down, int clicks) {
    CGEventType t; CGMouseButton b;
    if (button == 0) { t = down ? kCGEventLeftMouseDown : kCGEventLeftMouseUp; b = kCGMouseButtonLeft; }
    else if (button == 2) { t = down ? kCGEventRightMouseDown : kCGEventRightMouseUp; b = kCGMouseButtonRight; }
    else { t = down ? kCGEventOtherMouseDown : kCGEventOtherMouseUp; b = (CGMouseButton)button == 1 ? kCGMouseButtonCenter : (CGMouseButton)button; }
    CGEventRef e = CGEventCreateMouseEvent(NULL, t, CGPointMake(x, y), b);
    CGEventSetIntegerValueField(e, kCGMouseEventClickState, clicks);
    CGEventPost(kCGHIDEventTap, e);
    CFRelease(e);
}
static void rouse_wheel(int dx, int dy) {
    CGEventRef e = CGEventCreateScrollWheelEvent(NULL, kCGScrollEventUnitLine, 2, -dy, -dx);
    CGEventPost(kCGHIDEventTap, e);
    CFRelease(e);
}
static void rouse_key(int vk, int down, unsigned long long flags) {
    CGEventRef e = CGEventCreateKeyboardEvent(NULL, (CGKeyCode)vk, down ? true : false);
    CGEventSetFlags(e, (CGEventFlags)flags);
    CGEventPost(kCGHIDEventTap, e);
    CFRelease(e);
}
static void rouse_unichar(unsigned short c) {
    CGEventRef d = CGEventCreateKeyboardEvent(NULL, 0, true);
    CGEventKeyboardSetUnicodeString(d, 1, &c);
    CGEventPost(kCGHIDEventTap, d);
    CFRelease(d);
    CGEventRef u = CGEventCreateKeyboardEvent(NULL, 0, false);
    CGEventKeyboardSetUnicodeString(u, 1, &c);
    CGEventPost(kCGHIDEventTap, u);
    CFRelease(u);
}
*/
import "C"

import (
	"errors"
	"image"
	"os/exec"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/kbinani/screenshot"
	"github.com/yozway/rouse/internal/proto"
)

func availablePlatform() (bool, string) {
	if C.rouse_has_screen() == 0 {
		return false, "Allow Rouse in System Settings → Privacy & Security → Screen Recording on this Mac."
	}
	if C.rouse_has_access() == 0 {
		return true, "View only until you allow Rouse in System Settings → Privacy & Security → Accessibility."
	}
	return true, ""
}

// RequestPermissions shows the macOS prompts (called by the helper at start).
func RequestPermissions() {
	if C.rouse_has_screen() == 0 {
		C.rouse_request_screen()
	}
}

type mac struct {
	mu       sync.Mutex
	x, y     float64
	held     int // dragging button or -1
	lastDown time.Time
	clicks   int
	mods     uint64
}

func openPlatform() (Backend, error) {
	if C.rouse_has_screen() == 0 {
		C.rouse_request_screen()
		return nil, errors.New("Allow Rouse in System Settings → Privacy & Security → Screen Recording on this Mac, then try again.")
	}
	return &mac{held: -1}, nil
}

func (m *mac) Monitors() ([]proto.Monitor, error) {
	n := screenshot.NumActiveDisplays()
	out := make([]proto.Monitor, 0, n)
	for i := 0; i < n; i++ {
		b := screenshot.GetDisplayBounds(i)
		out = append(out, proto.Monitor{Index: i, Name: "Display " + string(rune('1'+i)), X: b.Min.X, Y: b.Min.Y, W: b.Dx(), H: b.Dy(), Primary: i == 0})
	}
	return out, nil
}

func (m *mac) Capture(mon proto.Monitor) (*image.RGBA, error) {
	img, err := screenshot.CaptureRect(image.Rect(mon.X, mon.Y, mon.X+mon.W, mon.Y+mon.H))
	if err != nil {
		return nil, err
	}
	// Retina: capture is in physical pixels; mouse coords are points.
	return img, nil
}

func (m *mac) MouseMove(x, y int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.x, m.y = float64(x), float64(y)
	C.rouse_move(C.double(m.x), C.double(m.y), C.int(m.held))
}

func (m *mac) MouseButton(b int, down bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if down {
		if time.Since(m.lastDown) < 400*time.Millisecond {
			m.clicks++
		} else {
			m.clicks = 1
		}
		m.lastDown = time.Now()
		m.held = b
	} else {
		m.held = -1
	}
	C.rouse_button(C.double(m.x), C.double(m.y), C.int(b), C.int(boolInt(down)), C.int(m.clicks))
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (m *mac) Wheel(dx, dy int) { C.rouse_wheel(C.int(dx), C.int(dy)) }

var macModFlags = map[string]uint64{
	"ShiftLeft": 0x20000, "ShiftRight": 0x20000, "ControlLeft": 0x40000, "ControlRight": 0x40000,
	"AltLeft": 0x80000, "AltRight": 0x80000, "MetaLeft": 0x100000, "MetaRight": 0x100000,
}

func (m *mac) Key(code string, down bool) {
	k, ok := Keys[code]
	if !ok || k.MacVK < 0 {
		return
	}
	m.mu.Lock()
	if f, ok := macModFlags[code]; ok {
		if down {
			m.mods |= f
		} else {
			m.mods &^= f
		}
	}
	mods := m.mods
	m.mu.Unlock()
	C.rouse_key(C.int(k.MacVK), C.int(boolInt(down)), C.ulonglong(mods))
}

func (m *mac) Text(s string) {
	for _, u := range utf16.Encode([]rune(s)) {
		C.rouse_unichar(C.ushort(u))
	}
}

func (m *mac) CtrlAltDel() {}

func (m *mac) GetClipboard() (string, error) {
	out, err := exec.Command("pbpaste").Output()
	return string(out), err
}

func (m *mac) SetClipboard(s string) error {
	c := exec.Command("pbcopy")
	c.Stdin = strings.NewReader(s)
	return c.Run()
}

func (m *mac) Close() {}

func hideCmd(*exec.Cmd) {}
