package desktop

import (
	"image"
	"image/color"
	"sync"
	"time"

	"github.com/yozway/rouse/internal/proto"
)

// Fake is a test-pattern desktop for dev mode and tests: a gradient with a
// moving block and a cursor dot that follows injected mouse input.
type Fake struct {
	mu   sync.Mutex
	W, H int
	x, y int
	clip string
	seq  uint32
	// Files last put on the clipboard.
	Files []string
	Keys  []string
}

func NewFake() *Fake { return &Fake{W: 1280, H: 720} }

func (f *Fake) Monitors() ([]proto.Monitor, error) {
	return []proto.Monitor{{Index: 0, Name: "Screen 1", W: f.W, H: f.H, Primary: true}, {Index: 1, Name: "Screen 2", X: f.W, W: f.W, H: f.H}}, nil
}

func (f *Fake) Capture(proto.Monitor) (*image.RGBA, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	img := image.NewRGBA(image.Rect(0, 0, f.W, f.H))
	t := time.Now().UnixMilli() / 40
	for y := 0; y < f.H; y++ {
		for x := 0; x < f.W; x++ {
			o := img.PixOffset(x, y)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = uint8(x*255/f.W), uint8(y*255/f.H), 120, 255
		}
	}
	bx := int(t*8) % (f.W - 120)
	fill(img, image.Rect(bx, 300, bx+120, 420), color.RGBA{255, 138, 76, 255})
	fill(img, image.Rect(f.x-6, f.y-6, f.x+6, f.y+6), color.RGBA{255, 255, 255, 255})
	return img, nil
}

func fill(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	r = r.Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

func (f *Fake) MouseMove(x, y int)      { f.mu.Lock(); f.x, f.y = x, y; f.mu.Unlock() }
func (f *Fake) MouseButton(int, bool)   {}
func (f *Fake) Wheel(int, int)          {}
func (f *Fake) Key(code string, d bool) { f.mu.Lock(); f.Keys = append(f.Keys, code); f.mu.Unlock() }
func (f *Fake) Text(string)             {}
func (f *Fake) CtrlAltDel()             {}
func (f *Fake) GetClipboard() (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.clip, nil
}
func (f *Fake) SetClipboard(s string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clip, f.Files = s, nil
	f.seq++
	return nil
}
func (f *Fake) SetClipboardFiles(paths []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clip, f.Files = "", paths
	f.seq++
	return nil
}
func (f *Fake) ClipboardState() (uint32, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.seq, f.clip == "" && len(f.Files) == 0
}
func (f *Fake) Close() {}
