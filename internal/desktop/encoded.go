package desktop

import (
	"encoding/binary"
	"encoding/json"
	"time"
)

// serveEncoded runs a session against a source that encodes H.264 itself
// (Android MediaProjection + MediaCodec).
func (s *session) serveEncoded() error {
	e, err := OpenEncoded()
	if err != nil {
		s.sendJSON(map[string]string{"t": "error", "message": err.Error()})
		return err
	}
	defer e.Close()
	mons, err := e.Monitors()
	if err != nil || len(mons) == 0 {
		s.sendJSON(map[string]string{"t": "error", "message": "The phone didn't share its screen. Someone needs to tap Start now on the phone."})
		return ErrUnavailable
	}
	s.monitors = mons
	m := mons[0]
	s.mon.Store(0)
	s.sendJSON(map[string]any{"t": "hello", "monitors": mons, "mon": 0, "w": m.W, "h": m.H, "codec": "h264", "readOnly": s.opt.ReadOnly, "encoder": "mediacodec", "touch": true})
	p := s.preset()
	maxW := s.maxW
	if maxW == 0 || maxW > 1280 {
		maxW = 1280
	}
	err = e.StartEncoded(0, maxW, p.Kbps/2, p.FPS, func(au []byte, key bool) {
		if !key && s.seq.Load()-s.acked.Load() >= 6 {
			return // browser behind; drop non-key frames
		}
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
	})
	if err != nil {
		s.sendJSON(map[string]string{"t": "error", "message": err.Error()})
		return err
	}
	defer e.StopEncoded()
	go s.statsLoop()
	go s.clipboardWatch(e)
	defer close(s.done)
	for {
		_, data, err := s.c.ReadMessage()
		if err != nil {
			return nil
		}
		var msg in
		if json.Unmarshal(data, &msg) != nil {
			continue
		}
		if msg.T == "refresh" {
			e.RequestKeyframe()
			continue
		}
		if s.handleCommon(msg) {
			continue
		}
		if s.opt.ReadOnly {
			continue
		}
		px := func(v float64, n int) int { return int(clamp01(v) * float64(n-1)) }
		switch msg.T {
		case "tap":
			e.Tap(px(msg.X, m.W), px(msg.Y, m.H))
		case "long":
			e.LongPress(px(msg.X, m.W), px(msg.Y, m.H))
		case "swipe":
			ms := msg.MS
			if ms <= 0 || ms > 5000 {
				ms = 300
			}
			e.Swipe(px(msg.X, m.W), px(msg.Y, m.H), px(msg.X2, m.W), px(msg.Y2, m.H), ms)
		case "global":
			e.Global(msg.A)
		case "text":
			e.Text(msg.S)
		case "kd":
			e.Key(msg.Code, true)
		case "clip":
			_ = e.SetClipboard(msg.Text)
		}
		_ = time.Now
	}
}
