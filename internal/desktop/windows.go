//go:build windows

package desktop

import (
	"errors"
	"fmt"
	"image"
	"os/exec"
	"runtime"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"github.com/kbinani/screenshot"
	"github.com/yozway/rouse/internal/proto"
	"golang.org/x/sys/windows"
)

var (
	user32                = windows.NewLazySystemDLL("user32.dll")
	kernel32              = windows.NewLazySystemDLL("kernel32.dll")
	sas                   = windows.NewLazySystemDLL("sas.dll")
	procSendInput         = user32.NewProc("SendInput")
	procGetSystemMetrics  = user32.NewProc("GetSystemMetrics")
	procSetDpiCtx         = user32.NewProc("SetProcessDpiAwarenessContext")
	procOpenClipboard     = user32.NewProc("OpenClipboard")
	procCloseClipboard    = user32.NewProc("CloseClipboard")
	procEmptyClipboard    = user32.NewProc("EmptyClipboard")
	procGetClipboardData  = user32.NewProc("GetClipboardData")
	procSetClipboardData  = user32.NewProc("SetClipboardData")
	procGlobalAlloc       = kernel32.NewProc("GlobalAlloc")
	procGlobalLock        = kernel32.NewProc("GlobalLock")
	procGlobalUnlock      = kernel32.NewProc("GlobalUnlock")
	procSendSAS           = sas.NewProc("SendSAS")
	procOpenInputDesktop  = user32.NewProc("OpenInputDesktop")
	procSetThreadDesktop  = user32.NewProc("SetThreadDesktop")
	procGetUserObjectInfo = user32.NewProc("GetUserObjectInformationW")
	procCloseDesktop      = user32.NewProc("CloseDesktop")
)

// SendSAS is called by the service.
func SendSAS() error {
	if err := procSendSAS.Find(); err != nil {
		return err
	}
	procSendSAS.Call(0)
	return nil
}

// EnableDPIAwareness makes coordinates physical pixels. Call once at start.
func EnableDPIAwareness() {
	if procSetDpiCtx.Find() == nil {
		procSetDpiCtx.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = -4
	}
}

func availablePlatform() (bool, string) {
	if screenshot.NumActiveDisplays() == 0 {
		return false, "Nobody is signed in on this PC."
	}
	return true, ""
}

type win struct{}

func openPlatform() (Backend, error) {
	EnableDPIAwareness()
	if screenshot.NumActiveDisplays() == 0 {
		return nil, ErrUnavailable
	}
	return &win{}, nil
}

func (w *win) Monitors() ([]proto.Monitor, error) {
	n := screenshot.NumActiveDisplays()
	out := make([]proto.Monitor, 0, n)
	for i := 0; i < n; i++ {
		b := screenshot.GetDisplayBounds(i)
		out = append(out, proto.Monitor{Index: i, Name: fmt.Sprintf("Screen %d", i+1), X: b.Min.X, Y: b.Min.Y, W: b.Dx(), H: b.Dy(), Primary: b.Min.X == 0 && b.Min.Y == 0})
	}
	if len(out) > 1 {
		// Every screen in one picture (the capture and mouse both use desktop coordinates).
		u := image.Rect(out[0].X, out[0].Y, out[0].X+out[0].W, out[0].Y+out[0].H)
		for _, m := range out[1:] {
			u = u.Union(image.Rect(m.X, m.Y, m.X+m.W, m.Y+m.H))
		}
		out = append(out, proto.Monitor{Index: len(out), Name: "All screens", X: u.Min.X, Y: u.Min.Y, W: u.Dx(), H: u.Dy()})
	}
	return out, nil
}

// attachInputDesktop switches this thread to the desktop receiving input
// (the normal desktop, or the sign-in / lock / UAC screen). Called before
// every capture and input, so the open handle is reused while the desktop
// stays the same: a handle a thread uses can't be closed.
var (
	deskMu   sync.Mutex
	deskName string
	deskH    uintptr
)

func attachInputDesktop() {
	h, _, _ := procOpenInputDesktop.Call(0, 0, 0x10000000 /*GENERIC_ALL*/)
	if h == 0 {
		return
	}
	var buf [64]uint16
	var n uint32
	procGetUserObjectInfo.Call(h, 2 /*UOI_NAME*/, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*2), uintptr(unsafe.Pointer(&n)))
	name := windows.UTF16ToString(buf[:])
	deskMu.Lock()
	defer deskMu.Unlock()
	if name != "" && name == deskName && deskH != 0 {
		procCloseDesktop.Call(h)
		procSetThreadDesktop.Call(deskH)
		return
	}
	procSetThreadDesktop.Call(h)
	deskName, deskH = name, h // the old handle may still be in use by other threads; keep it
}

func (w *win) Capture(m proto.Monitor) (*image.RGBA, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// Follow whichever desktop is showing: the normal one, or the sign-in /
	// lock / UAC screen (only the SYSTEM screen helper is allowed to open those).
	attachInputDesktop()
	return screenshot.CaptureRect(image.Rect(m.X, m.Y, m.X+m.W, m.Y+m.H))
}

// INPUT structures (64-bit layout: type + 4 bytes padding + union of 32 bytes).
type mouseInput struct {
	typ       uint32
	_         uint32
	dx, dy    int32
	mouseData uint32
	flags     uint32
	time      uint32
	extra     uintptr
}

type keybdInput struct {
	typ   uint32
	_     uint32
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	extra uintptr
	_     [8]byte
}

const (
	inputMouse    = 0
	inputKeyboard = 1

	mMove       = 0x0001
	mLeftDown   = 0x0002
	mLeftUp     = 0x0004
	mRightDown  = 0x0008
	mRightUp    = 0x0010
	mMiddleDown = 0x0020
	mMiddleUp   = 0x0040
	mXDown      = 0x0080
	mXUp        = 0x0100
	mWheel      = 0x0800
	mHWheel     = 0x1000
	mVirtDesk   = 0x4000
	mAbsolute   = 0x8000

	kExtended = 0x0001
	kUp       = 0x0002
	kUnicode  = 0x0004
	kScancode = 0x0008
)

func sendMouse(in mouseInput) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	in.typ = inputMouse
	attachInputDesktop() // the sign-in screen is a different desktop
	procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

func sendKey(in keybdInput) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	in.typ = inputKeyboard
	attachInputDesktop() // the sign-in screen is a different desktop
	procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

func metric(i int) int32 {
	r, _, _ := procGetSystemMetrics.Call(uintptr(i))
	return int32(r)
}

func (w *win) MouseMove(x, y int) {
	vx, vy, vw, vh := metric(76), metric(77), metric(78), metric(79) // SM_XVIRTUALSCREEN...
	if vw <= 1 || vh <= 1 {
		return
	}
	nx := int32((int64(int32(x)-vx)*65535 + int64(vw-1)/2) / int64(vw-1))
	ny := int32((int64(int32(y)-vy)*65535 + int64(vh-1)/2) / int64(vh-1))
	sendMouse(mouseInput{dx: nx, dy: ny, flags: mMove | mAbsolute | mVirtDesk})
}

func (w *win) MouseButton(b int, down bool) {
	var f, data uint32
	switch b {
	case 0:
		f = map[bool]uint32{true: mLeftDown, false: mLeftUp}[down]
	case 1:
		f = map[bool]uint32{true: mMiddleDown, false: mMiddleUp}[down]
	case 2:
		f = map[bool]uint32{true: mRightDown, false: mRightUp}[down]
	case 3, 4:
		f = map[bool]uint32{true: mXDown, false: mXUp}[down]
		data = uint32(b - 2) // XBUTTON1=1, XBUTTON2=2
	}
	sendMouse(mouseInput{flags: f, mouseData: data})
}

func (w *win) Wheel(dx, dy int) {
	if dy != 0 {
		sendMouse(mouseInput{flags: mWheel, mouseData: uint32(int32(-dy * 120))})
	}
	if dx != 0 {
		sendMouse(mouseInput{flags: mHWheel, mouseData: uint32(int32(dx * 120))})
	}
}

func (w *win) Key(code string, down bool) {
	k, ok := Keys[code]
	if !ok {
		return
	}
	in := keybdInput{flags: kScancode, scan: k.WinSC & 0xFF}
	if k.WinSC&0xFF00 == 0xE000 {
		in.flags |= kExtended
	}
	if !down {
		in.flags |= kUp
	}
	sendKey(in)
}

func (w *win) Text(s string) {
	for _, u := range utf16.Encode([]rune(s)) {
		sendKey(keybdInput{scan: u, flags: kUnicode})
		sendKey(keybdInput{scan: u, flags: kUnicode | kUp})
	}
}

func (w *win) CtrlAltDel() {
	if CADHook != nil {
		CADHook()
		return
	}
	_ = SendSAS()
}

const cfUnicodeText = 13

func (w *win) GetClipboard() (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if r, _, _ := procOpenClipboard.Call(0); r == 0 {
		return "", errors.New("clipboard busy")
	}
	defer procCloseClipboard.Call()
	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return "", nil
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		return "", nil
	}
	defer procGlobalUnlock.Call(h)
	return windows.UTF16PtrToString((*uint16)(unsafe.Add(nil, p))), nil
}

func (w *win) SetClipboard(s string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return err
	}
	if r, _, _ := procOpenClipboard.Call(0); r == 0 {
		return errors.New("clipboard busy")
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()
	size := uintptr(len(u) * 2)
	h, _, _ := procGlobalAlloc.Call(0x0002 /*GMEM_MOVEABLE*/, size)
	if h == 0 {
		return errors.New("out of memory")
	}
	p, _, _ := procGlobalLock.Call(h)
	copy(unsafe.Slice((*uint16)(unsafe.Add(nil, p)), len(u)), u)
	procGlobalUnlock.Call(h)
	procSetClipboardData.Call(cfUnicodeText, h)
	return nil
}

func (w *win) Close() {}

func hideCmd(c *exec.Cmd) {
	// CREATE_NO_WINDOW | BELOW_NORMAL_PRIORITY_CLASS: encoding must never make
	// the PC itself feel slow for the person sitting at it.
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000 | 0x00004000}
}

func enableDPI() { EnableDPIAwareness() }
