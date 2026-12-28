package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// plainClip hides the Fake's state and file support, like Linux and macOS.
type plainClip struct{ f *Fake }

func (p plainClip) GetClipboard() (string, error) { return p.f.GetClipboard() }
func (p plainClip) SetClipboard(s string) error   { return p.f.SetClipboard(s) }

func TestClipboardChanges(t *testing.T) {
	for _, tc := range []struct {
		name  string
		clip  func(*Fake) Clipboard
		state bool
	}{
		{"with state", func(f *Fake) Clipboard { return f }, true},
		{"text only", func(f *Fake) Clipboard { return plainClip{f} }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := NewFake()
			c := tc.clip(f)
			st, ok := c.(ClipboardStater)
			if ok != tc.state {
				t.Fatal("state support", ok)
			}
			s := &session{}
			s.setClip(c, "from browser\r\nline 2")
			if m := s.clipChange(c, st); m != nil {
				t.Fatal("own write echoed", m)
			}
			f.SetClipboard("copied there")
			if m := s.clipChange(c, st); m["t"] != "clip" || m["text"] != "copied there" {
				t.Fatal(m)
			}
			if m := s.clipChange(c, st); m != nil {
				t.Fatal("sent twice", m)
			}
			f.SetClipboard("copied there")
			if m := s.clipChange(c, st); (m != nil) != tc.state {
				t.Fatal("copying the same text again", m)
			}
			f.SetClipboardFiles([]string{"/x"})
			if m := s.clipChange(c, st); tc.state && m["t"] != "clipchg" || !tc.state && m != nil {
				t.Fatal("copying files there", m)
			}
			f.SetClipboard("")
			if m := s.clipChange(c, st); m != nil {
				t.Fatal("emptied clipboard reported", m)
			}
		})
	}
}

func TestClipboardSession(t *testing.T) {
	fake := NewFake()
	fake.SetClipboard("old text on the device")
	Open = func() (Backend, error) { return fake, nil }
	a2b, b2a := make(chan pkt, 4000), make(chan pkt, 1000)
	done := make(chan struct{})
	defer close(done)
	browser := &pipeEnd{r: a2b, w: b2a, done: done}
	go Serve(&pipeEnd{r: b2a, w: a2b, done: done}, Options{})
	send := func(m map[string]any) { b, _ := json.Marshal(m); browser.WriteMessage(false, b) }
	// wait returns the next message of type typ; a "clip" before it is an error.
	wait := func(typ string) map[string]any {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for {
			select {
			case m := <-a2b:
				var v map[string]any
				if m.bin || json.Unmarshal(m.data, &v) != nil {
					continue
				}
				if v["t"] == typ {
					return v
				}
				if v["t"] == "clip" {
					t.Fatal("unexpected clipboard text", v)
				}
			case <-deadline:
				t.Fatal("no", typ)
			}
		}
	}
	send(map[string]any{"t": "start", "quality": "saver", "codec": "jpeg"})
	if h := wait("hello"); h["clipFiles"] != true {
		t.Fatal(h)
	}
	file := filepath.Join(t.TempDir(), "a.txt")
	os.WriteFile(file, []byte("x"), 0o600)
	send(map[string]any{"t": "clipfiles", "paths": []string{file}})
	if r := wait("clipfiles"); r["ok"] != true {
		t.Fatal(r)
	}
	for _, bad := range [][]string{nil, {"relative.txt"}, {file + ".gone"}} {
		send(map[string]any{"t": "clipfiles", "paths": bad})
		if r := wait("clipfiles"); r["ok"] != false {
			t.Fatal(bad, r)
		}
	}
	fake.mu.Lock()
	got := fake.Files
	fake.mu.Unlock()
	if len(got) != 1 || got[0] != file {
		t.Fatal(got)
	}
}
