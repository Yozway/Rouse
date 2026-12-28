//go:build windows

package desktop

import (
	"encoding/binary"
	"errors"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procOpenClipboard      = user32.NewProc("OpenClipboard")
	procCloseClipboard     = user32.NewProc("CloseClipboard")
	procEmptyClipboard     = user32.NewProc("EmptyClipboard")
	procGetClipboardData   = user32.NewProc("GetClipboardData")
	procSetClipboardData   = user32.NewProc("SetClipboardData")
	procClipboardSeq       = user32.NewProc("GetClipboardSequenceNumber")
	procCountClipFormats   = user32.NewProc("CountClipboardFormats")
	procRegisterClipFormat = user32.NewProc("RegisterClipboardFormatW")
	procGlobalAlloc        = kernel32.NewProc("GlobalAlloc")
	procGlobalFree         = kernel32.NewProc("GlobalFree")
	procGlobalLock         = kernel32.NewProc("GlobalLock")
	procGlobalUnlock       = kernel32.NewProc("GlobalUnlock")
)

const (
	cfDIB         = 8
	cfUnicodeText = 13
	cfHDrop       = 15
)

// withClipboard runs f with the clipboard open. Another program may hold it
// for a moment, so it tries for a quarter of a second.
func withClipboard(f func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for i := 0; ; i++ {
		if r, _, _ := procOpenClipboard.Call(0); r != 0 {
			break
		}
		if i == 10 {
			return errors.New("clipboard busy")
		}
		time.Sleep(25 * time.Millisecond)
	}
	defer procCloseClipboard.Call()
	return f()
}

// putClipboard adds one format to the open clipboard, which then owns the memory.
func putClipboard(format uintptr, b []byte) error {
	h, _, _ := procGlobalAlloc.Call(0x0002 /*GMEM_MOVEABLE*/, uintptr(len(b)))
	if h == 0 {
		return errors.New("out of memory")
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		procGlobalFree.Call(h)
		return errors.New("out of memory")
	}
	copy(unsafe.Slice((*byte)(unsafe.Add(nil, p)), len(b)), b)
	procGlobalUnlock.Call(h)
	if r, _, err := procSetClipboardData.Call(format, h); r == 0 {
		procGlobalFree.Call(h)
		return err
	}
	return nil
}

func utf16Bytes(u []uint16) []byte {
	b := make([]byte, 0, len(u)*2)
	for _, c := range u {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	return b
}

func (w *win) ClipboardState() (uint32, bool) {
	seq, _, _ := procClipboardSeq.Call()
	n, _, _ := procCountClipFormats.Call()
	return uint32(seq), n == 0
}

func (w *win) GetClipboard() (string, error) {
	var s string
	err := withClipboard(func() error {
		h, _, _ := procGetClipboardData.Call(cfUnicodeText)
		if h == 0 {
			return nil
		}
		p, _, _ := procGlobalLock.Call(h)
		if p == 0 {
			return nil
		}
		defer procGlobalUnlock.Call(h)
		s = windows.UTF16PtrToString((*uint16)(unsafe.Add(nil, p)))
		return nil
	})
	return s, err
}

func (w *win) SetClipboard(s string) error {
	// Browsers may hand over bare \n; older Windows programs need \r\n.
	u, err := syscall.UTF16FromString(strings.ReplaceAll(normNL(s), "\n", "\r\n"))
	if err != nil {
		return err
	}
	return withClipboard(func() error {
		procEmptyClipboard.Call()
		return putClipboard(cfUnicodeText, utf16Bytes(u))
	})
}

// SetClipboardFiles puts files on the clipboard as if they had been cut in
// Explorer: pasting into a folder moves them out of the upload folder, so no
// second copy stays behind. A single picture is also offered as an image, for
// programs that paste pictures but not files.
func (w *win) SetClipboardFiles(paths []string) error {
	drop := make([]byte, 20) // DROPFILES
	binary.LittleEndian.PutUint32(drop, 20)
	binary.LittleEndian.PutUint32(drop[16:], 1) // wide characters
	for _, p := range paths {
		u, err := syscall.UTF16FromString(p)
		if err != nil {
			return err
		}
		drop = append(drop, utf16Bytes(u)...)
	}
	drop = append(drop, 0, 0)
	var dib []byte
	if len(paths) == 1 {
		dib = pictureDIB(paths[0])
	}
	name, _ := windows.UTF16PtrFromString("Preferred DropEffect")
	effect, _, _ := procRegisterClipFormat.Call(uintptr(unsafe.Pointer(name)))
	return withClipboard(func() error {
		procEmptyClipboard.Call()
		if err := putClipboard(cfHDrop, drop); err != nil {
			return err
		}
		if effect != 0 {
			_ = putClipboard(effect, []byte{2, 0, 0, 0}) // DROPEFFECT_MOVE
		}
		if dib != nil {
			_ = putClipboard(cfDIB, dib)
		}
		return nil
	})
}

// pictureDIB reads a PNG or JPEG as a device-independent bitmap, or returns
// nil if the file isn't one or is very large.
func pictureDIB(path string) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 20000 || cfg.Height > 20000 || cfg.Width*cfg.Height > 40_000_000 {
		return nil
	}
	if _, err := f.Seek(0, 0); err != nil {
		return nil
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return nil
	}
	// White behind transparent parts: bitmaps on the clipboard have no alpha.
	rgba := image.NewRGBA(image.Rect(0, 0, cfg.Width, cfg.Height))
	draw.Draw(rgba, rgba.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Over)
	const head = 40 // BITMAPINFOHEADER
	out := make([]byte, head+cfg.Width*cfg.Height*4)
	le := binary.LittleEndian
	le.PutUint32(out[0:], head)
	le.PutUint32(out[4:], uint32(cfg.Width))
	le.PutUint32(out[8:], uint32(cfg.Height)) // positive: bottom row first
	le.PutUint16(out[12:], 1)
	le.PutUint16(out[14:], 32)
	le.PutUint32(out[20:], uint32(cfg.Width*cfg.Height*4))
	o := head
	for y := cfg.Height - 1; y >= 0; y-- {
		row := rgba.Pix[y*rgba.Stride:]
		for x := 0; x < cfg.Width; x++ {
			out[o], out[o+1], out[o+2], out[o+3] = row[x*4+2], row[x*4+1], row[x*4], 255
			o += 4
		}
	}
	return out
}
