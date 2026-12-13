//go:build linux && !android

package desktop

import (
	"errors"
	"image"
	"os"
	"os/exec"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/gen2brain/shm"
	"github.com/jezek/xgb"
	xshm "github.com/jezek/xgb/shm"
	"github.com/jezek/xgb/xinerama"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
	"github.com/yozway/rouse/internal/proto"
)

func availablePlatform() (bool, string) {
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") != "" {
		if waylandAvailable() {
			return true, "Wayland (beta): approve the sharing prompt once on this computer."
		}
		return false, "This computer uses Wayland. Install GStreamer's PipeWire plugin (gstreamer1.0-pipewire) to enable screen sharing, or sign in with an X11 (Xorg) session."
	}
	if os.Getenv("DISPLAY") == "" {
		return false, "Nobody is signed in to a desktop on this computer."
	}
	c, err := xgb.NewConn()
	if err != nil {
		return false, "Rouse can't reach this computer's display."
	}
	c.Close()
	return true, ""
}

func openPlatform() (Backend, error) {
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") != "" {
		return openWayland()
	}
	return openX11()
}

type x11 struct {
	mu     sync.Mutex
	c      *xgb.Conn
	root   xproto.Window
	screen *xproto.ScreenInfo
	minKC  xproto.Keycode
	// MIT-SHM
	shmOK  bool
	seg    xshm.Seg
	shmID  int
	shmBuf []byte
	shmCap int
}

func openX11() (Backend, error) {
	c, err := xgb.NewConn()
	if err != nil {
		return nil, ErrUnavailable
	}
	if err := xtest.Init(c); err != nil {
		c.Close()
		return nil, errors.New("This X server doesn't support input control (XTEST).")
	}
	setup := xproto.Setup(c)
	sc := setup.DefaultScreen(c)
	x := &x11{c: c, root: sc.Root, screen: sc, minKC: setup.MinKeycode}
	if xshm.Init(c) == nil {
		x.shmOK = true
	}
	return x, nil
}

func (x *x11) Monitors() ([]proto.Monitor, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	var out []proto.Monitor
	if xinerama.Init(x.c) == nil {
		if r, err := xinerama.QueryScreens(x.c).Reply(); err == nil {
			for i, s := range r.ScreenInfo {
				out = append(out, proto.Monitor{Index: i, Name: "Screen " + itoa(i+1), X: int(s.XOrg), Y: int(s.YOrg), W: int(s.Width), H: int(s.Height), Primary: i == 0})
			}
		}
	}
	if len(out) == 0 {
		out = []proto.Monitor{{Index: 0, Name: "Screen 1", W: int(x.screen.WidthInPixels), H: int(x.screen.HeightInPixels), Primary: true}}
	}
	return out, nil
}

func itoa(i int) string {
	if i < 10 {
		return string(rune('0' + i))
	}
	return itoa(i/10) + string(rune('0'+i%10))
}

func (x *x11) ensureShm(size int) bool {
	if !x.shmOK {
		return false
	}
	if x.shmBuf != nil && x.shmCap >= size {
		return true
	}
	x.freeShm()
	id, err := shm.Get(0 /*IPC_PRIVATE*/, size, 0o600|0o1000 /*IPC_CREAT*/)
	if err != nil {
		x.shmOK = false
		return false
	}
	buf, err := shm.At(id, 0, 0)
	if err != nil {
		shm.Rm(id)
		x.shmOK = false
		return false
	}
	seg, err := xshm.NewSegId(x.c)
	if err != nil || xshm.AttachChecked(x.c, seg, uint32(id), false).Check() != nil {
		shm.Dt(buf)
		shm.Rm(id)
		x.shmOK = false
		return false
	}
	shm.Rm(id) // freed automatically once both sides detach
	x.seg, x.shmID, x.shmBuf, x.shmCap = seg, id, buf, size
	return true
}

func (x *x11) freeShm() {
	if x.shmBuf != nil {
		xshm.Detach(x.c, x.seg)
		shm.Dt(x.shmBuf)
		x.shmBuf = nil
	}
}

func (x *x11) Capture(m proto.Monitor) (*image.RGBA, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	w, h := m.W, m.H
	size := w * h * 4
	var data []byte
	if x.ensureShm(size) {
		_, err := xshm.GetImage(x.c, xproto.Drawable(x.root), int16(m.X), int16(m.Y), uint16(w), uint16(h), 0xffffffff, xproto.ImageFormatZPixmap, x.seg, 0).Reply()
		if err == nil {
			data = x.shmBuf[:size]
		}
	}
	if data == nil {
		r, err := xproto.GetImage(x.c, xproto.ImageFormatZPixmap, xproto.Drawable(x.root), int16(m.X), int16(m.Y), uint16(w), uint16(h), 0xffffffff).Reply()
		if err != nil {
			return nil, err
		}
		data = r.Data
	}
	if len(data) < size {
		return nil, errors.New("unexpected image format")
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	p := img.Pix
	for i := 0; i < size; i += 4 { // BGRX → RGBA
		p[i], p[i+1], p[i+2], p[i+3] = data[i+2], data[i+1], data[i], 255
	}
	return img, nil
}

func (x *x11) fake(typ byte, detail byte, rx, ry int16) {
	xtest.FakeInput(x.c, typ, detail, 0, x.root, rx, ry, 0)
}

func (x *x11) MouseMove(px, py int) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.fake(xproto.MotionNotify, 0, int16(px), int16(py))
	x.c.Sync()
}

var x11Buttons = []byte{1, 2, 3, 8, 9}

func (x *x11) MouseButton(b int, down bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	t := byte(xproto.ButtonRelease)
	if down {
		t = xproto.ButtonPress
	}
	x.fake(t, x11Buttons[b], 0, 0)
	x.c.Sync()
}

func (x *x11) Wheel(dx, dy int) {
	x.mu.Lock()
	defer x.mu.Unlock()
	click := func(btn byte, n int) {
		for i := 0; i < n && i < 20; i++ {
			x.fake(xproto.ButtonPress, btn, 0, 0)
			x.fake(xproto.ButtonRelease, btn, 0, 0)
		}
	}
	if dy < 0 {
		click(4, -dy)
	} else {
		click(5, dy)
	}
	if dx < 0 {
		click(6, -dx)
	} else {
		click(7, dx)
	}
	x.c.Sync()
}

func (x *x11) Key(code string, down bool) {
	k, ok := Keys[code]
	if !ok {
		return
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	t := byte(xproto.KeyRelease)
	if down {
		t = xproto.KeyPress
	}
	x.fake(t, byte(k.Evdev+8), 0, 0)
	x.c.Sync()
}

func (x *x11) Text(s string) {
	// Prefer xdotool for full Unicode; fall back to US-layout key presses.
	if p, err := exec.LookPath("xdotool"); err == nil && utf8.ValidString(s) {
		_ = exec.Command(p, "type", "--clearmodifiers", "--", s).Run()
		return
	}
	for _, r := range s {
		code, shift, ok := CharKey(r)
		if !ok {
			continue
		}
		if shift {
			x.Key("ShiftLeft", true)
		}
		x.Key(code, true)
		x.Key(code, false)
		if shift {
			x.Key("ShiftLeft", false)
		}
	}
}

func (x *x11) CtrlAltDel() {
	for _, k := range []string{"ControlLeft", "AltLeft", "Delete"} {
		x.Key(k, true)
	}
	for _, k := range []string{"Delete", "AltLeft", "ControlLeft"} {
		x.Key(k, false)
	}
}

func (x *x11) GetClipboard() (string, error) { return linuxClipGet() }
func (x *x11) SetClipboard(s string) error   { return linuxClipSet(s) }

func (x *x11) Close() {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.freeShm()
	x.c.Close()
}

// ---- clipboard via the usual tools ----

func linuxClipGet() (string, error) {
	for _, c := range [][]string{{"wl-paste", "--no-newline"}, {"xclip", "-selection", "clipboard", "-o"}, {"xsel", "--clipboard", "--output"}} {
		if c[0] == "wl-paste" && os.Getenv("WAYLAND_DISPLAY") == "" {
			continue
		}
		if p, err := exec.LookPath(c[0]); err == nil {
			out, err := exec.Command(p, c[1:]...).Output()
			if err != nil {
				return "", err
			}
			return string(out), nil
		}
	}
	return "", errors.New("no clipboard tool")
}

func linuxClipSet(s string) error {
	for _, c := range [][]string{{"wl-copy"}, {"xclip", "-selection", "clipboard"}, {"xsel", "--clipboard", "--input"}} {
		if c[0] == "wl-copy" && os.Getenv("WAYLAND_DISPLAY") == "" {
			continue
		}
		if p, err := exec.LookPath(c[0]); err == nil {
			cmd := exec.Command(p, c[1:]...)
			cmd.Stdin = strings.NewReader(s)
			return cmd.Start() // xclip stays alive to serve the selection
		}
	}
	return errors.New("no clipboard tool")
}

func hideCmd(*exec.Cmd) {}
