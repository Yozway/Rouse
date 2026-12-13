package desktop

import (
	"encoding/json"
	"io"
	"testing"
	"time"
)

// chanConn is an in-memory Conn pair.
type chanConn struct {
	in   chan []byte
	out  chan []byte
	bin  chan bool
	done chan struct{}
}

type pkt struct {
	bin  bool
	data []byte
}

type pipeEnd struct {
	r    chan pkt
	w    chan pkt
	done chan struct{}
}

func (p *pipeEnd) ReadMessage() (bool, []byte, error) {
	select {
	case m := <-p.r:
		return m.bin, m.data, nil
	case <-p.done:
		return false, nil, io.EOF
	}
}
func (p *pipeEnd) WriteMessage(b bool, d []byte) error {
	select {
	case p.w <- pkt{b, d}:
		return nil
	case <-p.done:
		return io.EOF
	}
}
func (p *pipeEnd) Close() error { return nil }

func TestJPEGSession(t *testing.T) {
	fake := NewFake()
	Open = func() (Backend, error) { return fake, nil }
	a2b, b2a := make(chan pkt, 1000), make(chan pkt, 1000)
	done := make(chan struct{})
	agent := &pipeEnd{r: b2a, w: a2b, done: done}
	browser := &pipeEnd{r: a2b, w: b2a, done: done}
	go Serve(agent, Options{})
	start, _ := json.Marshal(map[string]any{"t": "start", "quality": "smooth", "codec": "jpeg"})
	browser.WriteMessage(false, start)
	gotHello, gotTile, gotEnd := false, false, false
	deadline := time.After(5 * time.Second)
	for !(gotHello && gotTile && gotEnd) {
		select {
		case m := <-a2b:
			if !m.bin {
				var v map[string]any
				json.Unmarshal(m.data, &v)
				if v["t"] == "hello" {
					gotHello = true
					if v["codec"] != "jpeg" {
						t.Fatal("codec", v)
					}
				}
				continue
			}
			switch m.data[0] {
			case MsgTile:
				gotTile = true
			case MsgFrameEnd:
				gotEnd = true
				ack, _ := json.Marshal(map[string]any{"t": "ack", "seq": 1})
				browser.WriteMessage(false, ack)
			}
		case <-deadline:
			t.Fatalf("hello=%v tile=%v end=%v", gotHello, gotTile, gotEnd)
		}
	}
	mm, _ := json.Marshal(map[string]any{"t": "mm", "x": 0.5, "y": 0.5})
	browser.WriteMessage(false, mm)
	kd, _ := json.Marshal(map[string]any{"t": "kd", "code": "KeyA"})
	browser.WriteMessage(false, kd)
	time.Sleep(200 * time.Millisecond)
	fake.mu.Lock()
	x, keys := fake.x, len(fake.Keys)
	fake.mu.Unlock()
	if x != 639 || keys != 1 {
		t.Fatalf("input not applied: x=%d keys=%d", x, keys)
	}
	close(done)
}

func TestFindAUD(t *testing.T) {
	b := []byte{0, 0, 0, 1, 9, 0xf0, 0, 0, 0, 1, 0x65, 1, 2, 0, 0, 0, 1, 9, 0xf0}
	if i := findAUD(b, 4); i != 13 {
		t.Fatal(i)
	}
	if !hasIDR(b[:13]) {
		t.Fatal("idr")
	}
}
