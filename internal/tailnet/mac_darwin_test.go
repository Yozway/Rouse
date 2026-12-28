package tailnet

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A command that hangs is stopped together with whatever it started.
func TestHungCommandLeavesNothing(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	c := script(t, "#!/bin/sh\nsleep 60 &\necho $! > "+pidFile+"\nwait\n")
	start := time.Now()
	if _, err := c.run(context.Background(), "status"); err != ErrUnavailable {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 8*time.Second {
		t.Fatal("took", d)
	}
	b, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if out, _ := exec.Command("ps", "-o", "stat=", "-p", strings.TrimSpace(string(b))).Output(); len(out) > 0 && !strings.HasPrefix(string(out), "Z") {
		t.Fatal("still running:", string(out))
	}
}
