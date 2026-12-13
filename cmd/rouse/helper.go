package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/yozway/rouse/internal/agent"
	"github.com/yozway/rouse/internal/desktop"
)

// runHelper is the per-user session helper: tray icon + screen/input access.
func runHelper() {
	if dir, err := os.UserCacheDir(); err == nil {
		_ = os.MkdirAll(filepath.Join(dir, "rouse"), 0o700)
		if f, err := os.OpenFile(filepath.Join(dir, "rouse", "helper.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600); err == nil {
			log.SetOutput(f)
		}
	}
	if runtime.GOOS == "windows" {
		desktop.EnableDPIAwarenessIfWindows()
	}
	if !singleInstance() {
		log.Printf("another session helper is already running")
		return
	}
	hc := &agent.HelperClient{UI: &agent.LocalUI{}}
	runTray(hc) // blocks; starts hc.Run in the background
}

func fmtSince(ms int64) string {
	d := time.Since(time.UnixMilli(ms)).Round(time.Minute)
	if d < time.Minute {
		return "just now"
	}
	return fmt.Sprintf("%d min", int(d.Minutes()))
}
