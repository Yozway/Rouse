package agent

import (
	"testing"
	"time"
)

func TestNewerVersion(t *testing.T) {
	cases := []struct {
		tag, cur string
		want     bool
	}{
		{"v0.10.8", "v0.10.7", true},
		{"v0.10.8", "0.10.7", true},
		{"v0.11.0", "v0.10.9", true},
		{"v1.0.0", "v0.99.99", true},
		{"v0.10.7", "v0.10.7", false},
		{"v0.10.6", "v0.10.7", false},
		{"v0.10.8", "dev", false},
		{"v0.10.8", "v0.10.7-dirty", false},
		{"garbage", "v0.10.7", false},
	}
	for _, c := range cases {
		if got := newerVersion(c.tag, c.cur); got != c.want {
			t.Errorf("newerVersion(%q, %q) = %v", c.tag, c.cur, got)
		}
	}
}

func TestUpdateWindow(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 12, 19, h, 30, 0, 0, time.Local) }
	for h, want := range map[int]bool{1: false, 2: true, 4: true, 5: false, 14: false} {
		if inUpdateWindow(at(h)) != want {
			t.Errorf("hour %d: want %v", h, want)
		}
	}
}
