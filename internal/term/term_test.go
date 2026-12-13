//go:build linux

package term

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestExec(t *testing.T) {
	out, code, err := Exec(context.Background(), "sh", "echo hi; exit 3", 5*time.Second)
	if err != nil || code != 3 || strings.TrimSpace(out) != "hi" {
		t.Fatal(out, code, err)
	}
}

func TestPTY(t *testing.T) {
	s, err := Start("sh", 80, 24, "")
	if err != nil {
		t.Skip(err)
	}
	defer s.Close()
	s.Write([]byte("echo rouse-$((40+2))\nexit\n"))
	buf := make([]byte, 4096)
	var all strings.Builder
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && !strings.Contains(all.String(), "rouse-42") {
		n, err := s.Read(buf)
		all.Write(buf[:n])
		if err != nil {
			break
		}
	}
	if !strings.Contains(all.String(), "rouse-42") {
		t.Fatal(all.String())
	}
}
