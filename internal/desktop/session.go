package desktop

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"hash/maphash"
	"image"
	"image/draw"
	"image/jpeg"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yozway/rouse/internal/proto"
)

// Binary message types (agent → browser).
const (
	MsgTile     = 1 // [1][u16 x][u16 y][u16 w][u16 h][jpeg]
	MsgFrameEnd = 2 // [2][u32 seq]
	MsgH264     = 3 // [3][u8 key][u32 seq][annex-b access unit]
)

// Quality presets: JPEG quality, fps cap, scale divisor.
type preset struct {
	Q     int
	FPS   int
	Scale int
	Kbps  int
}

var presets = map[string]preset{
	"auto":   {70, 24, 1, 6000},
	"sharp":  {85, 15, 1, 10000},
	"smooth": {55, 30, 1, 5000},
	"saver":  {40, 10, 2, 1200},
}

// Options for one session.
type Options struct {
	ReadOnly bool
	OnEvent  func(kind string) // "input" etc. (optional)
}

// in is a browser → agent message.
type in struct {
	T       string  `json:"t"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	X2      float64 `json:"x2"`
	Y2      float64 `json:"y2"`
	MS      int     `json:"ms"`
	B       int     `json:"b"`
	DX      float64 `json:"dx"`
	DY      float64 `json:"dy"`
	Code    string  `json:"code"`
	S       string  `json:"s"`
	Text    string  `json:"text"`
	Seq     uint32  `json:"seq"`
	Mon     int     `json:"mon"`
	Quality string  `json:"quality"`
	Codec   string  `json:"codec"`
	MaxW    int     `json:"maxW"`
	A       string  `json:"a"`
}

type session struct {
	c        Conn
	opt      Options
	wmu      sync.Mutex
	mon      atomic.Int32
	quality  atomic.Value // string
	codec    string
	maxW     int
	acked    atomic.Uint32
	seq      atomic.Uint32
	refresh  atomic.Bool
	restart  chan struct{}
	done     chan struct{}
	monitors []proto.Monitor
	pressed  map[string]bool
	buttons  map[int]bool
	stats    struct{ frames, bytes atomic.Int64 }
}

func (s *session) send(bin bool, b []byte) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	s.stats.bytes.Add(int64(len(b)))
	return s.c.WriteMessage(bin, b)
}

func (s *session) sendJSON(v any) error {
	b, _ := json.Marshal(v)
	return s.send(false, b)
}

// Serve runs a desktop session on c until it closes. It reads the first
// "start" message to choose monitor, quality and codec.
func Serve(c Conn, opt Options) error {
	defer c.Close()
	s := &session{c: c, opt: opt, restart: make(chan struct{}, 1), done: make(chan struct{}), pressed: map[string]bool{}, buttons: map[int]bool{}}
	s.quality.Store("auto")
	// Wait for start.
	var st in
	for {
		_, data, err := c.ReadMessage()
		if err != nil {
			return err
		}
		if json.Unmarshal(data, &st) == nil && st.T == "start" {
			break
		}
	}
	if _, ok := presets[st.Quality]; ok {
		s.quality.Store(st.Quality)
	}
	s.mon.Store(int32(st.Mon))
	s.codec = st.Codec
	s.maxW = st.MaxW

	if OpenEncoded != nil {
		return s.serveEncoded()
	}
	b, err := Open()
	if err != nil {
		s.sendJSON(map[string]string{"t": "error", "message": err.Error()})
		return err
	}
	defer b.Close()
	mons, err := b.Monitors()
	if err != nil || len(mons) == 0 {
		s.sendJSON(map[string]string{"t": "error", "message": "Rouse couldn't find a screen to share. Is someone signed in on this device?"})
		return ErrUnavailable
	}
	s.monitors = mons
	if int(s.mon.Load()) >= len(mons) {
		s.mon.Store(0)
	}
	useH264 := s.codec == "h264" && H264Available()
	codec := "jpeg"
	if useH264 {
		codec = "h264"
	}
	m := mons[s.mon.Load()]
	s.sendJSON(map[string]any{"t": "hello", "monitors": mons, "mon": s.mon.Load(), "w": m.W, "h": m.H, "codec": codec, "readOnly": opt.ReadOnly, "encoder": EncoderName()})

	go s.clipboardWatch(b)
	go s.statsLoop()
	go func() {
		defer close(s.done)
		s.readLoop(b, b)
	}()
	for {
		var err error
		if useH264 {
			err = s.streamH264(b)
			if err == errFallback {
				useH264 = false
				s.sendJSON(map[string]any{"t": "codec", "codec": "jpeg"})
				continue
			}
		} else {
			err = s.streamJPEG(b)
		}
		if err != errRestart {
			s.releaseAll(b)
			return err
		}
		m := s.monitors[s.mon.Load()]
		s.sendJSON(map[string]any{"t": "hello", "monitors": s.monitors, "mon": s.mon.Load(), "w": m.W, "h": m.H, "codec": map[bool]string{true: "h264", false: "jpeg"}[useH264], "readOnly": opt.ReadOnly, "encoder": EncoderName()})
	}
}

type sentinel string

func (e sentinel) Error() string { return string(e) }

const (
	errRestart  = sentinel("restart")
	errFallback = sentinel("fallback")
	errClosed   = sentinel("closed")
)

func (s *session) preset() preset { return presets[s.quality.Load().(string)] }

// releaseAll lifts every key and button still held (connection dropped mid-press).
func (s *session) releaseAll(inp Input) {
	for k := range s.pressed {
		inp.Key(k, false)
	}
	for b := range s.buttons {
		inp.MouseButton(b, false)
	}
}

func (s *session) readLoop(inp Input, clip Clipboard) {
	for {
		_, data, err := s.c.ReadMessage()
		if err != nil {
			return
		}
		var m in
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		if s.handleCommon(m) {
			continue
		}
		if s.opt.ReadOnly {
			continue
		}
		mon := s.monitors[s.mon.Load()]
		switch m.T {
		case "mm":
			inp.MouseMove(mon.X+int(clamp01(m.X)*float64(mon.W-1)), mon.Y+int(clamp01(m.Y)*float64(mon.H-1)))
		case "md", "mu":
			if m.B >= 0 && m.B <= 4 {
				inp.MouseButton(m.B, m.T == "md")
				if m.T == "md" {
					s.buttons[m.B] = true
				} else {
					delete(s.buttons, m.B)
				}
			}
		case "wh":
			inp.Wheel(int(m.DX), int(m.DY))
		case "kd", "ku":
			if _, ok := Keys[m.Code]; ok {
				inp.Key(m.Code, m.T == "kd")
				if m.T == "kd" {
					s.pressed[m.Code] = true
				} else {
					delete(s.pressed, m.Code)
				}
			}
		case "text":
			if len(m.S) < 4096 {
				inp.Text(m.S)
			}
		case "cad":
			inp.CtrlAltDel()
		case "clip":
			if len(m.Text) < 1<<20 {
				_ = clip.SetClipboard(m.Text)
				lastClip.Store(m.Text)
			}
		}
	}
}

// handleCommon processes messages that don't inject input.
func (s *session) handleCommon(m in) bool {
	switch m.T {
	case "ack":
		s.acked.Store(m.Seq)
	case "refresh":
		s.refresh.Store(true)
	case "quality":
		if _, ok := presets[m.Quality]; ok {
			s.quality.Store(m.Quality)
			s.kick()
		}
	case "mon":
		if m.Mon >= 0 && m.Mon < len(s.monitors) && int32(m.Mon) != s.mon.Load() {
			s.mon.Store(int32(m.Mon))
			s.kick()
		}
	default:
		return false
	}
	return true
}

func (s *session) kick() {
	select {
	case s.restart <- struct{}{}:
	default:
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

var lastClip atomic.Value

func (s *session) clipboardWatch(clip Clipboard) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-t.C:
			txt, err := clip.GetClipboard()
			if err != nil || txt == "" || len(txt) > 1<<20 {
				continue
			}
			if prev, _ := lastClip.Load().(string); prev == txt {
				continue
			}
			lastClip.Store(txt)
			s.sendJSON(map[string]string{"t": "clip", "text": txt})
		}
	}
}

func (s *session) statsLoop() {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-t.C:
			f := s.stats.frames.Swap(0)
			b := s.stats.bytes.Swap(0)
			s.sendJSON(map[string]any{"t": "stats", "fps": float64(f) / 2, "kbps": float64(b) * 8 / 2000})
		}
	}
}

// waitTurn blocks while too many frames are unacknowledged (flow control:
// the browser acks each frame after drawing it, so a slow link lowers fps
// instead of building a queue).
func (s *session) waitTurn(maxInflight uint32) error {
	deadline := time.Now().Add(5 * time.Second)
	for s.seq.Load()-s.acked.Load() >= maxInflight {
		select {
		case <-s.done:
			return errClosed
		case <-s.restart:
			return errRestart
		case <-time.After(5 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			s.acked.Store(s.seq.Load()) // browser stalled; resync with a keyframe
			s.refresh.Store(true)
		}
	}
	return nil
}

const tile = 64

var seed = maphash.MakeSeed()

// streamJPEG sends changed regions as JPEG rectangles.
func (s *session) streamJPEG(b Backend) error {
	var hashes []uint64
	var lastW, lastH int
	lastFull := time.Time{}
	var buf bytes.Buffer
	for {
		p := s.preset()
		frameStart := time.Now()
		if err := s.waitTurn(2); err != nil {
			return err
		}
		select {
		case <-s.done:
			return errClosed
		case <-s.restart:
			return errRestart
		default:
		}
		mon := s.monitors[s.mon.Load()]
		img, err := b.Capture(mon)
		if err != nil {
			time.Sleep(200 * time.Millisecond)
			continue
		}
		if p.Scale > 1 || (s.maxW > 0 && img.Bounds().Dx() > s.maxW) {
			img = downscale(img, p.Scale, s.maxW)
		}
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		tw, th := (w+tile-1)/tile, (h+tile-1)/tile
		full := s.refresh.Swap(false) || w != lastW || h != lastH || time.Since(lastFull) > 5*time.Second
		if full {
			hashes = make([]uint64, tw*th)
			lastFull = time.Now()
			if w != lastW || h != lastH {
				s.sendJSON(map[string]any{"t": "size", "w": w, "h": h})
			}
			lastW, lastH = w, h
		}
		sent := false
		for ty := 0; ty < th; ty++ {
			runStart := -1
			flush := func(end int) {
				if runStart < 0 {
					return
				}
				r := image.Rect(runStart*tile, ty*tile, min(end*tile, w), min((ty+1)*tile, h))
				buf.Reset()
				buf.Write([]byte{MsgTile, 0, 0, 0, 0, 0, 0, 0, 0})
				binary.BigEndian.PutUint16(buf.Bytes()[1:], uint16(r.Min.X))
				binary.BigEndian.PutUint16(buf.Bytes()[3:], uint16(r.Min.Y))
				binary.BigEndian.PutUint16(buf.Bytes()[5:], uint16(r.Dx()))
				binary.BigEndian.PutUint16(buf.Bytes()[7:], uint16(r.Dy()))
				if err := jpeg.Encode(&buf, img.SubImage(r), &jpeg.Options{Quality: p.Q}); err == nil {
					out := make([]byte, buf.Len())
					copy(out, buf.Bytes())
					_ = s.send(true, out)
					sent = true
				}
				runStart = -1
			}
			for tx := 0; tx < tw; tx++ {
				r := image.Rect(tx*tile, ty*tile, min((tx+1)*tile, w), min((ty+1)*tile, h))
				hv := hashRect(img, r)
				i := ty*tw + tx
				if full || hashes[i] != hv {
					hashes[i] = hv
					if runStart < 0 {
						runStart = tx
					}
				} else {
					flush(tx)
				}
			}
			flush(tw)
		}
		if sent {
			seq := s.seq.Add(1)
			var fe [5]byte
			fe[0] = MsgFrameEnd
			binary.BigEndian.PutUint32(fe[1:], seq)
			if err := s.send(true, fe[:]); err != nil {
				return err
			}
			s.stats.frames.Add(1)
		}
		if el := time.Since(frameStart); el < time.Second/time.Duration(p.FPS) {
			select {
			case <-time.After(time.Second/time.Duration(p.FPS) - el):
			case <-s.done:
				return errClosed
			case <-s.restart:
				return errRestart
			}
		}
	}
}

func hashRect(img *image.RGBA, r image.Rectangle) uint64 {
	var h maphash.Hash
	h.SetSeed(seed)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		off := img.PixOffset(r.Min.X, y)
		h.Write(img.Pix[off : off+r.Dx()*4])
	}
	return h.Sum64()
}

// downscale by an integer factor (box filter), or to fit maxW.
func downscale(src *image.RGBA, factor, maxW int) *image.RGBA {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	if maxW > 0 && sw/factor > maxW {
		factor = (sw + maxW - 1) / maxW
	}
	if factor <= 1 {
		return src
	}
	dw, dh := sw/factor, sh/factor
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	n := uint32(factor * factor)
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			var r, g, b uint32
			for yy := 0; yy < factor; yy++ {
				o := src.PixOffset(src.Bounds().Min.X+x*factor, src.Bounds().Min.Y+y*factor+yy)
				for xx := 0; xx < factor; xx++ {
					r += uint32(src.Pix[o])
					g += uint32(src.Pix[o+1])
					b += uint32(src.Pix[o+2])
					o += 4
				}
			}
			d := dst.PixOffset(x, y)
			dst.Pix[d], dst.Pix[d+1], dst.Pix[d+2], dst.Pix[d+3] = uint8(r/n), uint8(g/n), uint8(b/n), 255
		}
	}
	return dst
}

// toRGBA converts any image to *image.RGBA starting at 0,0.
func toRGBA(img image.Image) *image.RGBA {
	if r, ok := img.(*image.RGBA); ok && r.Bounds().Min == (image.Point{}) {
		return r
	}
	b := img.Bounds()
	r := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(r, r.Bounds(), img, b.Min, draw.Src)
	return r
}

func logf(f string, a ...any) { log.Printf("desktop: "+f, a...) }
