//go:build linux && !android

package desktop

// Wayland support (beta) through xdg-desktop-portal: the RemoteDesktop portal
// gives input control, its ScreenCast half gives a PipeWire stream, which a
// GStreamer process converts into raw frames for us. The person approves the
// prompt once; the restore token lets later sessions start without asking
// (when the desktop's portal supports persistence).

import (
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/yozway/rouse/internal/proto"
)

const (
	portalDest = "org.freedesktop.portal.Desktop"
	portalPath = "/org/freedesktop/portal/desktop"
	rdIface    = "org.freedesktop.portal.RemoteDesktop"
	scIface    = "org.freedesktop.portal.ScreenCast"
)

func waylandAvailable() bool {
	_, err := exec.LookPath("gst-launch-1.0")
	if err != nil {
		return false
	}
	c, err := dbus.ConnectSessionBus()
	if err != nil {
		return false
	}
	defer c.Close()
	var v dbus.Variant
	err = c.Object(portalDest, portalPath).Call("org.freedesktop.DBus.Properties.Get", 0, rdIface, "version").Store(&v)
	return err == nil
}

type wayland struct {
	conn    *dbus.Conn
	session dbus.ObjectPath
	stream  uint32
	w, h    int
	gst     *exec.Cmd
	mu      sync.Mutex
	frame   *image.RGBA
	ready   chan struct{}
	once    sync.Once
	err     error
}

func tokenPath() string {
	d, _ := os.UserConfigDir()
	return filepath.Join(d, "rouse", "wayland-restore-token")
}

var reqN int

func (w *wayland) request(iface, method string, args ...any) (map[string]dbus.Variant, error) {
	reqN++
	tok := fmt.Sprintf("rouse%d_%d", os.Getpid(), reqN)
	// The options map is always the last argument; add handle_token.
	opts := args[len(args)-1].(map[string]dbus.Variant)
	opts["handle_token"] = dbus.MakeVariant(tok)
	sender := strings.ReplaceAll(strings.TrimPrefix(w.conn.Names()[0], ":"), ".", "_")
	reqPath := dbus.ObjectPath("/org/freedesktop/portal/desktop/request/" + sender + "/" + tok)
	sig := make(chan *dbus.Signal, 4)
	w.conn.Signal(sig)
	defer w.conn.RemoveSignal(sig)
	if err := w.conn.AddMatchSignal(dbus.WithMatchObjectPath(reqPath), dbus.WithMatchInterface("org.freedesktop.portal.Request"), dbus.WithMatchMember("Response")); err != nil {
		return nil, err
	}
	call := w.conn.Object(portalDest, portalPath).Call(iface+"."+method, 0, args...)
	if call.Err != nil {
		return nil, call.Err
	}
	timeout := time.After(90 * time.Second)
	for {
		select {
		case s := <-sig:
			if s.Path != reqPath || len(s.Body) < 2 {
				continue
			}
			code, _ := s.Body[0].(uint32)
			res, _ := s.Body[1].(map[string]dbus.Variant)
			if code != 0 {
				return nil, errors.New("The person at the computer didn't allow screen sharing.")
			}
			return res, nil
		case <-timeout:
			return nil, errors.New("Nobody answered the screen sharing prompt on the computer.")
		}
	}
}

func openWayland() (Backend, error) {
	if _, err := exec.LookPath("gst-launch-1.0"); err != nil {
		return nil, errors.New("Install GStreamer (gstreamer1.0-tools and gstreamer1.0-pipewire) on this computer to share a Wayland screen.")
	}
	c, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, ErrUnavailable
	}
	w := &wayland{conn: c, ready: make(chan struct{})}
	fail := func(err error) (Backend, error) { c.Close(); return nil, err }

	res, err := w.request(rdIface, "CreateSession", map[string]dbus.Variant{"session_handle_token": dbus.MakeVariant("rouse")})
	if err != nil {
		return fail(err)
	}
	sh, _ := res["session_handle"].Value().(string)
	w.session = dbus.ObjectPath(sh)

	devOpts := map[string]dbus.Variant{"types": dbus.MakeVariant(uint32(3)), "persist_mode": dbus.MakeVariant(uint32(2))}
	if tok, err := os.ReadFile(tokenPath()); err == nil && len(tok) > 0 {
		devOpts["restore_token"] = dbus.MakeVariant(strings.TrimSpace(string(tok)))
	}
	if _, err := w.request(rdIface, "SelectDevices", w.session, devOpts); err != nil {
		return fail(err)
	}
	if _, err := w.request(scIface, "SelectSources", w.session, map[string]dbus.Variant{
		"types": dbus.MakeVariant(uint32(1)), "multiple": dbus.MakeVariant(false), "cursor_mode": dbus.MakeVariant(uint32(2)),
	}); err != nil {
		return fail(err)
	}
	res, err = w.request(rdIface, "Start", w.session, "", map[string]dbus.Variant{})
	if err != nil {
		return fail(err)
	}
	if t, ok := res["restore_token"].Value().(string); ok && t != "" {
		_ = os.MkdirAll(filepath.Dir(tokenPath()), 0o700)
		_ = os.WriteFile(tokenPath(), []byte(t), 0o600)
	}
	streams, ok := res["streams"].Value().([][]any)
	if !ok || len(streams) == 0 {
		return fail(errors.New("The screen sharing portal didn't return a screen."))
	}
	w.stream, _ = streams[0][0].(uint32)
	if props, ok := streams[0][1].(map[string]dbus.Variant); ok {
		if sz, ok := props["size"].Value().([]any); ok && len(sz) == 2 {
			a, _ := sz[0].(int32)
			b, _ := sz[1].(int32)
			w.w, w.h = int(a), int(b)
		}
	}
	if w.w == 0 {
		w.w, w.h = 1920, 1080
	}
	var fd dbus.UnixFD
	if err := c.Object(portalDest, portalPath).Call(scIface+".OpenPipeWireRemote", 0, w.session, map[string]dbus.Variant{}).Store(&fd); err != nil {
		return fail(err)
	}
	if err := w.startGst(int(fd)); err != nil {
		return fail(err)
	}
	return w, nil
}

func (w *wayland) startGst(fd int) error {
	f := os.NewFile(uintptr(fd), "pipewire")
	pipeline := fmt.Sprintf("pipewiresrc fd=3 path=%d always-copy=true ! videoconvert ! videoscale ! video/x-raw,format=RGBA,width=%d,height=%d ! fdsink fd=1 sync=false", w.stream, w.w, w.h)
	cmd := exec.Command("gst-launch-1.0", append([]string{"-q"}, strings.Fields(pipeline)...)...)
	cmd.ExtraFiles = []*os.File{f}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	w.gst = cmd
	go func() {
		size := w.w * w.h * 4
		for {
			buf := make([]byte, size)
			if _, err := io.ReadFull(out, buf); err != nil {
				w.err = err
				w.once.Do(func() { close(w.ready) })
				return
			}
			img := &image.RGBA{Pix: buf, Stride: w.w * 4, Rect: image.Rect(0, 0, w.w, w.h)}
			w.mu.Lock()
			w.frame = img
			w.mu.Unlock()
			w.once.Do(func() { close(w.ready) })
		}
	}()
	return nil
}

func (w *wayland) Monitors() ([]proto.Monitor, error) {
	return []proto.Monitor{{Index: 0, Name: "Screen", W: w.w, H: w.h, Primary: true}}, nil
}

func (w *wayland) Capture(proto.Monitor) (*image.RGBA, error) {
	select {
	case <-w.ready:
	case <-time.After(5 * time.Second):
		return nil, errors.New("no frames from the screen yet")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.frame == nil {
		return nil, w.err
	}
	return w.frame, nil
}

func (w *wayland) call(method string, args ...any) {
	all := append([]any{w.session, map[string]dbus.Variant{}}, args...)
	w.conn.Object(portalDest, portalPath).Go(rdIface+"."+method, dbus.FlagNoReplyExpected, nil, all...)
}

func (w *wayland) MouseMove(x, y int) {
	w.call("NotifyPointerMotionAbsolute", w.stream, float64(x), float64(y))
}

var evdevButtons = []int32{0x110, 0x112, 0x111, 0x113, 0x114}

func (w *wayland) MouseButton(b int, down bool) {
	st := uint32(0)
	if down {
		st = 1
	}
	w.call("NotifyPointerButton", evdevButtons[b], st)
}

func (w *wayland) Wheel(dx, dy int) {
	if dy != 0 {
		w.call("NotifyPointerAxisDiscrete", uint32(0), int32(dy))
	}
	if dx != 0 {
		w.call("NotifyPointerAxisDiscrete", uint32(1), int32(dx))
	}
}

func (w *wayland) Key(code string, down bool) {
	k, ok := Keys[code]
	if !ok {
		return
	}
	st := uint32(0)
	if down {
		st = 1
	}
	w.call("NotifyKeyboardKeycode", int32(k.Evdev), st)
}

func (w *wayland) Text(s string) {
	for _, r := range s {
		code, shift, ok := CharKey(r)
		if !ok {
			continue
		}
		if shift {
			w.Key("ShiftLeft", true)
		}
		w.Key(code, true)
		w.Key(code, false)
		if shift {
			w.Key("ShiftLeft", false)
		}
	}
}

func (w *wayland) CtrlAltDel() {}

func (w *wayland) GetClipboard() (string, error) { return linuxClipGet() }
func (w *wayland) SetClipboard(s string) error   { return linuxClipSet(s) }

func (w *wayland) Close() {
	if w.gst != nil && w.gst.Process != nil {
		w.gst.Process.Kill()
		w.gst.Wait()
	}
	w.conn.Object(portalDest, w.session).Call("org.freedesktop.portal.Session.Close", 0)
	w.conn.Close()
}
