package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	maxClipText  = 1 << 20
	maxClipFiles = 500
)

// clipState is what this session last saw or put on the device's clipboard,
// so its own writes aren't reported back to the browser as changes.
type clipState struct {
	mu   sync.Mutex
	text string
	seq  uint32
}

// normNL makes texts that differ only in line endings compare equal.
func normNL(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

func canPasteFiles(b any) bool { _, ok := b.(FileClipboard); return ok }

// setClip puts the browser's text on this device's clipboard.
func (s *session) setClip(clip Clipboard, text string) {
	if len(text) >= maxClipText {
		return
	}
	s.clip.mu.Lock()
	defer s.clip.mu.Unlock()
	if clip.SetClipboard(text) != nil {
		return
	}
	s.clip.text = normNL(text)
	if st, ok := clip.(ClipboardStater); ok {
		s.clip.seq, _ = st.ClipboardState()
	}
}

// setClipFiles puts files that were just uploaded on this device's clipboard
// and tells the browser whether they are ready to paste.
func (s *session) setClipFiles(clip Clipboard, paths []string) {
	err := func() error {
		fc, ok := clip.(FileClipboard)
		if !ok || len(paths) == 0 || len(paths) > maxClipFiles {
			return errors.New("can't paste these files")
		}
		for _, p := range paths {
			if !filepath.IsAbs(p) {
				return errors.New("not a full path")
			}
			if _, err := os.Stat(p); err != nil {
				return err
			}
		}
		s.clip.mu.Lock()
		defer s.clip.mu.Unlock()
		if err := fc.SetClipboardFiles(paths); err != nil {
			return err
		}
		s.clip.text = ""
		if st, ok := clip.(ClipboardStater); ok {
			s.clip.seq, _ = st.ClipboardState()
		}
		return nil
	}()
	if err != nil {
		logf("clipboard files: %v", err)
	}
	s.sendJSON(map[string]any{"t": "clipfiles", "ok": err == nil})
}

// clipboardWatch tells the browser when something is copied on this device:
// "clip" with the text, or "clipchg" when it's something other than text.
// What was on the clipboard before the session is not sent, because it would
// replace what the person just copied on their own computer.
func (s *session) clipboardWatch(clip Clipboard) {
	st, hasState := clip.(ClipboardStater)
	every := time.Second
	if hasState {
		every = 250 * time.Millisecond
	}
	s.clip.mu.Lock()
	if hasState {
		s.clip.seq, _ = st.ClipboardState()
	} else if txt, err := clip.GetClipboard(); err == nil && s.clip.text == "" {
		s.clip.text = normNL(txt)
	}
	s.clip.mu.Unlock()
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-t.C:
			if m := s.clipChange(clip, st); m != nil {
				s.sendJSON(m)
			}
		}
	}
}

// clipChange returns the message for a clipboard change since the last call,
// or nil. st is nil when the backend can't report its state.
func (s *session) clipChange(clip Clipboard, st ClipboardStater) map[string]string {
	s.clip.mu.Lock()
	defer s.clip.mu.Unlock()
	var seq uint32
	if st != nil {
		var empty bool
		if seq, empty = st.ClipboardState(); seq == s.clip.seq {
			return nil
		} else if empty {
			s.clip.seq = seq
			return nil
		}
	}
	txt, err := clip.GetClipboard()
	if err != nil {
		return nil // busy; try again on the next tick
	}
	usable := txt != "" && len(txt) < maxClipText
	if st == nil {
		if !usable || normNL(txt) == s.clip.text {
			return nil
		}
	}
	s.clip.seq = seq
	if !usable {
		s.clip.text = ""
		return map[string]string{"t": "clipchg"}
	}
	s.clip.text = normNL(txt)
	return map[string]string{"t": "clip", "text": txt}
}
