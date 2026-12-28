//go:build windows

package desktop

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procDragQueryFile = windows.NewLazySystemDLL("shell32.dll").NewProc("DragQueryFileW")

// Uses the real clipboard and reads it back the way other programs do.
func TestWindowsClipboard(t *testing.T) {
	w := &win{}
	before, _ := w.ClipboardState()
	if err := w.SetClipboard("one\ntwo ✓"); err != nil {
		t.Fatal(err)
	}
	if s, err := w.GetClipboard(); err != nil || s != "one\r\ntwo ✓" {
		t.Fatalf("%q %v", s, err)
	}
	after, empty := w.ClipboardState()
	if after == before || empty {
		t.Fatal("change not seen", before, after, empty)
	}

	pic := filepath.Join(t.TempDir(), "ảnh 1.png")
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	img.Set(0, 1, color.NRGBA{255, 0, 0, 255}) // bottom left
	f, err := os.Create(pic)
	if err != nil {
		t.Fatal(err)
	}
	png.Encode(f, img)
	f.Close()
	if err := w.SetClipboardFiles([]string{pic}); err != nil {
		t.Fatal(err)
	}
	if s, _ := w.GetClipboard(); s != "" {
		t.Fatalf("old text still there: %q", s)
	}
	err = withClipboard(func() error {
		h, _, _ := procGetClipboardData.Call(cfHDrop)
		if n, _, _ := procDragQueryFile.Call(h, 0xFFFFFFFF, 0, 0); n != 1 {
			t.Errorf("%d files on the clipboard", n)
		}
		var buf [1024]uint16
		procDragQueryFile.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if got := windows.UTF16ToString(buf[:]); got != pic {
			t.Errorf("got %q, want %q", got, pic)
		}
		if h, _, _ := procGetClipboardData.Call(cfDIB); h == 0 {
			t.Error("no picture on the clipboard")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	dib := pictureDIB(pic)
	if len(dib) != 40+3*2*4 || dib[40] != 0 || dib[41] != 0 || dib[42] != 255 || dib[44] != 255 {
		t.Fatalf("bitmap %v", dib)
	}
	if pictureDIB(os.Args[0]) != nil {
		t.Error("a program was read as a picture")
	}
}
