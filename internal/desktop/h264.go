package desktop

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

// Hardware H.264 is done by an ffmpeg binary when one is installed (or
// shipped next to rouse). ffmpeg runs as a separate program, so Rouse's MIT
// licence is unaffected. Encoders are tried best-first; the first one that
// works on this machine is used. Without ffmpeg, Rouse uses JPEG tiles.

var (
	h264Once    sync.Once
	ffmpegPath  string
	encoderName string
	encoderArgs []string
)

func findFFmpeg() string {
	exe, _ := os.Executable()
	name := "ffmpeg"
	if runtime.GOOS == "windows" {
		name = "ffmpeg.exe"
	}
	for _, p := range []string{filepath.Join(filepath.Dir(exe), name), filepath.Join(filepath.Dir(exe), "ffmpeg", "bin", name)} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	for _, p := range []string{"/opt/homebrew/bin/ffmpeg", "/usr/local/bin/ffmpeg"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func candidates() [][]string {
	common := []string{"-bf", "0", "-g", "120"}
	var c [][]string
	switch runtime.GOOS {
	case "windows":
		c = append(c,
			append([]string{"h264_nvenc", "-preset", "p1", "-tune", "ull", "-zerolatency", "1", "-rc", "cbr"}, common...),
			append([]string{"h264_qsv", "-preset", "veryfast", "-low_power", "0", "-async_depth", "1"}, common...),
			append([]string{"h264_amf", "-usage", "ultralowlatency", "-quality", "speed"}, common...),
			append([]string{"h264_mf", "-scenario", "display_remoting", "-hw_encoding", "1"}, common...))
	case "darwin":
		c = append(c, append([]string{"h264_videotoolbox", "-realtime", "1", "-prio_speed", "1"}, common...))
	case "linux":
		c = append(c,
			append([]string{"h264_nvenc", "-preset", "p1", "-tune", "ull", "-zerolatency", "1"}, common...),
			append([]string{"h264_vaapi"}, common...),
			append([]string{"h264_v4l2m2m"}, common...))
	}
	// Software fallback (only if libx264/openh264 is present in that ffmpeg).
	c = append(c, append([]string{"libopenh264", "-allow_skip_frames", "1"}, common...))
	c = append(c, append([]string{"libx264", "-preset", "ultrafast", "-tune", "zerolatency"}, common...))
	return c
}

func probe() {
	ffmpegPath = findFFmpeg()
	if ffmpegPath == "" {
		return
	}
	for _, cand := range candidates() {
		args := []string{"-hide_banner", "-loglevel", "error"}
		if cand[0] == "h264_vaapi" {
			args = append(args, "-vaapi_device", "/dev/dri/renderD128")
		}
		args = append(args, "-f", "lavfi", "-i", "color=c=black:s=256x144:r=10", "-frames:v", "3")
		if cand[0] == "h264_vaapi" {
			args = append(args, "-vf", "format=nv12,hwupload")
		} else {
			args = append(args, "-pix_fmt", "yuv420p")
		}
		args = append(args, "-c:v")
		args = append(args, cand...)
		args = append(args, "-f", "null", "-")
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		cmd := exec.CommandContext(ctx, ffmpegPath, args...)
		hideCmd(cmd)
		err := cmd.Run()
		cancel()
		if err == nil {
			encoderName = cand[0]
			encoderArgs = cand
			return
		}
	}
}

// H264Available reports whether a working H.264 encoder was found.
func H264Available() bool {
	h264Once.Do(probe)
	return encoderName != ""
}

// EncoderName is the active encoder ("" = JPEG only).
func EncoderName() string {
	h264Once.Do(probe)
	return encoderName
}

// streamH264 pipes raw frames into ffmpeg and forwards access units.
func (s *session) streamH264(b Backend) error {
	for {
		mon := s.monitors[s.mon.Load()]
		img, err := b.Capture(mon)
		if err != nil {
			return errFallback
		}
		p := s.preset()
		if p.Scale > 1 || (s.maxW > 0 && img.Bounds().Dx() > s.maxW) {
			img = downscale(img, p.Scale, s.maxW)
		}
		w, h := img.Bounds().Dx()&^1, img.Bounds().Dy()&^1
		err = s.runEncoder(b, w, h, p)
		if err == errKeyframe {
			continue // restart encoder to produce a keyframe
		}
		return err
	}
}

const errKeyframe = sentinel("keyframe")

func (s *session) runEncoder(b Backend, w, h int, p preset) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	args := []string{"-hide_banner", "-loglevel", "error"}
	if encoderName == "h264_vaapi" {
		args = append(args, "-vaapi_device", "/dev/dri/renderD128")
	}
	args = append(args, "-f", "rawvideo", "-pix_fmt", "rgba", "-s", fmt.Sprintf("%dx%d", w, h), "-r", fmt.Sprint(p.FPS), "-i", "-")
	if encoderName == "h264_vaapi" {
		args = append(args, "-vf", "format=nv12,hwupload")
	} else {
		args = append(args, "-pix_fmt", "yuv420p")
	}
	args = append(args, "-c:v")
	args = append(args, encoderArgs...)
	args = append(args, "-b:v", fmt.Sprintf("%dk", p.Kbps), "-maxrate", fmt.Sprintf("%dk", p.Kbps*3/2), "-bufsize", fmt.Sprintf("%dk", p.Kbps/2),
		"-bsf:v", "h264_metadata=aud=insert", "-flush_packets", "1", "-f", "h264", "-")
	cmd := exec.CommandContext(ctx, ffmpegPath, args...)
	hideCmd(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return errFallback
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return errFallback
	}
	if err := cmd.Start(); err != nil {
		return errFallback
	}
	defer cmd.Wait()
	defer stdin.Close()

	got := make(chan error, 1)
	go func() { got <- s.readAUs(stdout) }()

	frame := make([]byte, w*h*4)
	var lastHash uint64
	lastSent := time.Time{}
	sentAny := false
	tick := time.NewTicker(time.Second / time.Duration(p.FPS))
	defer tick.Stop()
	for {
		select {
		case <-s.done:
			return errClosed
		case <-s.restart:
			return errRestart
		case err := <-got:
			if !sentAny {
				return errFallback
			}
			if err == nil {
				err = errClosed
			}
			return err
		case <-tick.C:
		}
		if s.refresh.Swap(false) && sentAny {
			return errKeyframe
		}
		if s.seq.Load()-s.acked.Load() >= 4 {
			continue // browser is behind; skip this frame
		}
		img, err := b.Capture(s.monitors[s.mon.Load()])
		if err != nil {
			continue
		}
		if p.Scale > 1 || (s.maxW > 0 && img.Bounds().Dx() > s.maxW) {
			img = downscale(img, p.Scale, s.maxW)
		}
		if img.Bounds().Dx()&^1 != w || img.Bounds().Dy()&^1 != h {
			return errKeyframe // resolution changed
		}
		copyFrame(frame, img, w, h)
		hv := hashBytes(frame)
		// Send unchanged frames only once a second (keeps the decoder fed).
		if hv == lastHash && time.Since(lastSent) < time.Second {
			continue
		}
		lastHash, lastSent = hv, time.Now()
		if _, err := stdin.Write(frame); err != nil {
			return errFallback
		}
		sentAny = true
	}
}

func copyFrame(dst []byte, img *image.RGBA, w, h int) {
	for y := 0; y < h; y++ {
		o := img.PixOffset(img.Bounds().Min.X, img.Bounds().Min.Y+y)
		copy(dst[y*w*4:(y+1)*w*4], img.Pix[o:o+w*4])
	}
}

func hashBytes(b []byte) uint64 {
	var h maphashT
	return h.sum(b)
}

// readAUs splits the Annex-B stream on access unit delimiters (NAL type 9).
func (s *session) readAUs(r io.Reader) error {
	br := bufio.NewReaderSize(r, 1<<20)
	var cur bytes.Buffer
	buf := make([]byte, 64<<10)
	emit := func(au []byte) {
		if len(au) == 0 {
			return
		}
		key := hasIDR(au)
		seq := s.seq.Add(1)
		out := make([]byte, 6+len(au))
		out[0] = MsgH264
		if key {
			out[1] = 1
		}
		binary.BigEndian.PutUint32(out[2:], seq)
		copy(out[6:], au)
		_ = s.send(true, out)
		s.stats.frames.Add(1)
	}
	for {
		n, err := br.Read(buf)
		if n > 0 {
			cur.Write(buf[:n])
			for {
				data := cur.Bytes()
				// find the second AUD (first is at the start of the current AU)
				i := findAUD(data, 4)
				if i < 0 {
					break
				}
				au := make([]byte, i)
				copy(au, data[:i])
				emit(au)
				cur.Next(i)
			}
		}
		if err != nil {
			emit(cur.Bytes())
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

// findAUD returns the index of a start code followed by an AUD NAL, at or after from.
func findAUD(b []byte, from int) int {
	for i := from; i+4 < len(b); i++ {
		if b[i] == 0 && b[i+1] == 0 {
			if b[i+2] == 1 && b[i+3]&0x1f == 9 {
				if i > 0 && b[i-1] == 0 {
					return i - 1
				}
				return i
			}
		}
	}
	return -1
}

func hasIDR(au []byte) bool {
	for i := 0; i+3 < len(au); i++ {
		if au[i] == 0 && au[i+1] == 0 && au[i+2] == 1 {
			t := au[i+3] & 0x1f
			if t == 5 || t == 7 {
				return true
			}
		}
	}
	return false
}
