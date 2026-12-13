// Package term runs interactive shells behind a PTY (Unix) or ConPTY
// (Windows), and non-interactive commands for the scripts feature.
package term

import (
	"bytes"
	"context"
	"io"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// Session is one interactive shell.
type Session interface {
	io.ReadWriter
	Resize(cols, rows int) error
	Close() error
	Wait() int // exit code
}

// Shells lists shells offered for this platform, best first.
func Shells() []string { return shells() }

// Start launches shell ("" = default) with the given size.
// runAs is a username on Unix (empty = current), ignored on Windows where
// the shell runs as the logged-in desktop user when Rouse runs as a service.
func Start(shell string, cols, rows int, runAs string) (Session, error) {
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}
	return start(shell, cols, rows, runAs)
}

// limitedBuffer keeps at most max bytes (head), noting truncation.
type limitedBuffer struct {
	bytes.Buffer
	max   int
	trunc bool
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if room := l.max - l.Len(); room > 0 {
		if len(p) > room {
			l.Buffer.Write(p[:room])
			l.trunc = true
		} else {
			l.Buffer.Write(p)
		}
	} else {
		l.trunc = true
	}
	return len(p), nil
}

// Exec runs a script non-interactively and returns combined output
// (truncated at 64 KB) and the exit code.
func Exec(ctx context.Context, shell, script string, timeout time.Duration) (string, int, error) {
	if timeout <= 0 || timeout > 30*time.Minute {
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := scriptCommand(ctx, shell, script)
	out := &limitedBuffer{max: 64 << 10}
	cmd.Stdout, cmd.Stderr = out, out
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
		err = nil
	}
	if ctx.Err() == context.DeadlineExceeded {
		err = ctx.Err()
		code = -1
	}
	s := out.String()
	if out.trunc {
		s += "\n… output truncated at 64 KB"
	}
	return s, code, err
}

func scriptCommand(ctx context.Context, shell, script string) *exec.Cmd {
	if shell == "" || shell == "auto" {
		if runtime.GOOS == "windows" {
			shell = "powershell"
		} else {
			shell = "sh"
		}
	}
	switch strings.ToLower(shell) {
	case "powershell", "pwsh":
		c := exec.CommandContext(ctx, shell, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", "-")
		c.Stdin = strings.NewReader(script)
		hide(c)
		return c
	case "cmd":
		c := exec.CommandContext(ctx, "cmd.exe", "/Q", "/C", script)
		hide(c)
		return c
	default:
		bin := shell
		if runtime.GOOS == "android" {
			bin = "/system/bin/sh"
		}
		c := exec.CommandContext(ctx, bin, "-c", script)
		return c
	}
}
