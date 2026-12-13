//go:build windows

package term

import (
	"strings"
	"testing"
	"time"
)

func TestConPTY(t *testing.T) {
	s, err := Start("powershell", 80, 24, "")
	if err != nil {
		t.Skip(err)
	}
	defer s.Close()
	s.Write([]byte("Write-Output (\"rouse-\" + 6*7)\r"))
	got := make(chan string, 1)
	go func() {
		buf := make([]byte, 4096)
		var all strings.Builder
		for !strings.Contains(all.String(), "rouse-42") {
			n, err := s.Read(buf)
			all.Write(buf[:n])
			if err != nil {
				break
			}
		}
		got <- all.String()
	}()
	select {
	case out := <-got:
		if !strings.Contains(out, "rouse-42") {
			t.Fatalf("no output: %q", out)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("PowerShell never answered (input not reaching the pseudo console?)")
	}
}
