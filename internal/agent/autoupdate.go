package agent

import (
	"log"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/yozway/rouse/internal/proto"
)

// Automatic updates: when the device's "Update automatically" switch is on,
// it installs a newer release by itself between 2 and 5 AM local time, only
// while nobody is connected and Rouse isn't paused. Each install shows up in
// Activity. Off by default; Android installs from the APK instead.

const (
	autoUpdateFrom = 2 // local hour, inclusive
	autoUpdateTo   = 5 // local hour, exclusive
)

func (a *Agent) autoUpdateCap() *bool {
	if runtime.GOOS == "android" {
		return nil
	}
	a.mu.Lock()
	on := a.Cfg.AutoUpdate
	a.mu.Unlock()
	return &on
}

func (a *Agent) autoUpdateLoop() {
	if runtime.GOOS == "android" {
		return
	}
	lastTry := ""
	t := time.NewTicker(20 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-a.stop:
			return
		case <-t.C:
		}
		now := time.Now()
		day := now.Format("2006-01-02")
		a.mu.Lock()
		on := a.Cfg.AutoUpdate
		a.mu.Unlock()
		if !on || lastTry == day || !inUpdateWindow(now) || len(a.Sessions()) > 0 || a.Privacy().Paused {
			continue
		}
		lastTry = day // at most one attempt a night
		rel, err := LatestRelease()
		if err != nil {
			log.Printf("auto-update: %v", err)
			continue
		}
		if !newerVersion(rel.Tag, a.Version) {
			continue
		}
		a.send("event", "", proto.Event{Kind: "auto_update", Detail: rel.Tag})
		time.Sleep(2 * time.Second) // let the event reach the dashboard before the restart
		if err := SelfUpdate(a.Version); err != nil {
			a.send("event", "", proto.Event{Kind: "error", Detail: "automatic update to " + rel.Tag + ": " + err.Error()})
		}
	}
}

func inUpdateWindow(t time.Time) bool {
	h := t.Hour()
	return h >= autoUpdateFrom && h < autoUpdateTo
}

// newerVersion reports whether tag (v1.2.3) is a later release than cur.
// Development builds and unreadable versions never auto-update.
func newerVersion(tag, cur string) bool {
	a, ok1 := parseVersion(tag)
	b, ok2 := parseVersion(cur)
	if !ok1 || !ok2 {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

func parseVersion(s string) ([3]int, bool) {
	var v [3]int
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		return v, false // pre-releases and local builds stay manual
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v[i] = n
	}
	return v, true
}
