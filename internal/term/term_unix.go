//go:build !windows

package term

import (
	"errors"
	"os"
	"os/exec"
	"os/user"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"github.com/creack/pty"
)

func hide(*exec.Cmd) {}

func shells() []string {
	if runtime.GOOS == "android" {
		return []string{"sh"}
	}
	var out []string
	for _, s := range []string{"bash", "zsh", "fish", "sh"} {
		if _, err := exec.LookPath(s); err == nil {
			out = append(out, s)
		}
	}
	return out
}

type unixSession struct {
	f   *os.File
	cmd *exec.Cmd
}

func (s *unixSession) Read(p []byte) (int, error)  { return s.f.Read(p) }
func (s *unixSession) Write(p []byte) (int, error) { return s.f.Write(p) }
func (s *unixSession) Resize(c, r int) error {
	return pty.Setsize(s.f, &pty.Winsize{Cols: uint16(c), Rows: uint16(r)})
}
func (s *unixSession) Close() error {
	if s.cmd.Process != nil {
		_ = s.cmd.Process.Signal(syscall.SIGHUP)
	}
	return s.f.Close()
}
func (s *unixSession) Wait() int {
	err := s.cmd.Wait()
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode()
	}
	return 0
}

func loginShell(u *user.User) string {
	if b, err := os.ReadFile("/etc/passwd"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			f := strings.Split(l, ":")
			if len(f) >= 7 && f[0] == u.Username && f[6] != "" && !strings.HasSuffix(f[6], "nologin") && !strings.HasSuffix(f[6], "false") {
				return f[6]
			}
		}
	}
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("dscl", ".", "-read", "/Users/"+u.Username, "UserShell").Output(); err == nil {
			if p := strings.Fields(string(out)); len(p) == 2 {
				return p[1]
			}
		}
		return "/bin/zsh"
	}
	if sh := os.Getenv("SHELL"); sh != "" {
		return sh
	}
	return "/bin/sh"
}

func start(shell string, cols, rows int, runAs string) (Session, error) {
	if runtime.GOOS == "android" {
		cmd := exec.Command("/system/bin/sh", "-l")
		cmd.Env = append(os.Environ(), "TERM=xterm-256color")
		f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
		if err != nil {
			return nil, err
		}
		return &unixSession{f: f, cmd: cmd}, nil
	}
	var u *user.User
	var err error
	if runAs != "" && os.Geteuid() == 0 {
		u, err = user.Lookup(runAs)
		if err != nil {
			return nil, errors.New("The terminal user " + runAs + " doesn't exist on this device.")
		}
	} else {
		u, err = user.Current()
		if err != nil {
			return nil, err
		}
	}
	bin := loginShell(u)
	if shell != "" {
		if p, err := exec.LookPath(shell); err == nil {
			bin = p
		}
	}
	cmd := exec.Command(bin, "-l")
	cmd.Dir = u.HomeDir
	cmd.Env = []string{
		"TERM=xterm-256color", "COLORTERM=truecolor", "HOME=" + u.HomeDir, "USER=" + u.Username, "LOGNAME=" + u.Username,
		"SHELL=" + bin, "LANG=" + envOr("LANG", "C.UTF-8"), "PATH=" + envOr("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/opt/homebrew/bin"),
	}
	if os.Geteuid() == 0 && u.Uid != "0" {
		uid, _ := strconv.Atoi(u.Uid)
		gid, _ := strconv.Atoi(u.Gid)
		groups := []uint32{}
		if gids, err := u.GroupIds(); err == nil {
			for _, g := range gids {
				if n, err := strconv.Atoi(g); err == nil {
					groups = append(groups, uint32(n))
				}
			}
		}
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid), Groups: groups}, Setsid: true, Setctty: true}
		cmd.Env = append(cmd.Env, "XDG_RUNTIME_DIR=/run/user/"+u.Uid)
	}
	f, err := pty.StartWithAttrs(cmd, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)}, cmd.SysProcAttr)
	if err != nil {
		return nil, err
	}
	return &unixSession{f: f, cmd: cmd}, nil
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
