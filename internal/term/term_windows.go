//go:build windows

package term

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func hide(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

func shells() []string {
	out := []string{"powershell", "cmd"}
	if _, err := exec.LookPath("pwsh.exe"); err == nil {
		out = append([]string{"pwsh"}, out...)
	}
	return out
}

type conpty struct {
	hpc     windows.Handle
	in, out *os.File // our ends
	proc    windows.Handle
	thread  windows.Handle
}

func (c *conpty) Read(p []byte) (int, error)  { return c.out.Read(p) }
func (c *conpty) Write(p []byte) (int, error) { return c.in.Write(p) }
func (c *conpty) Resize(cols, rows int) error {
	return windows.ResizePseudoConsole(c.hpc, windows.Coord{X: int16(cols), Y: int16(rows)})
}
func (c *conpty) Close() error {
	_ = windows.TerminateProcess(c.proc, 0)
	windows.ClosePseudoConsole(c.hpc)
	c.in.Close()
	c.out.Close()
	return nil
}
func (c *conpty) Wait() int {
	_, _ = windows.WaitForSingleObject(c.proc, windows.INFINITE)
	var code uint32
	_ = windows.GetExitCodeProcess(c.proc, &code)
	windows.CloseHandle(c.proc)
	windows.CloseHandle(c.thread)
	return int(code)
}

func isSystem() bool {
	tok := windows.GetCurrentProcessToken()
	u, err := tok.GetTokenUser()
	if err != nil {
		return false
	}
	return u.User.Sid.IsWellKnown(windows.WinLocalSystemSid)
}

func start(shell string, cols, rows int, _ string) (Session, error) {
	var cmdline string
	switch shell {
	case "cmd":
		cmdline = `cmd.exe`
	case "pwsh":
		cmdline = `pwsh.exe -NoLogo`
	default:
		cmdline = `powershell.exe -NoLogo`
	}
	var ptyIn, ourIn, ourOut, ptyOut windows.Handle
	if err := windows.CreatePipe(&ptyIn, &ourIn, nil, 0); err != nil {
		return nil, err
	}
	if err := windows.CreatePipe(&ourOut, &ptyOut, nil, 0); err != nil {
		return nil, err
	}
	var hpc windows.Handle
	if err := windows.CreatePseudoConsole(windows.Coord{X: int16(cols), Y: int16(rows)}, ptyIn, ptyOut, 0, &hpc); err != nil {
		return nil, errors.New("This version of Windows doesn't support terminals (needs Windows 10 1809 or newer).")
	}
	windows.CloseHandle(ptyIn)
	windows.CloseHandle(ptyOut)

	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return nil, err
	}
	defer attrs.Delete()
	if err := attrs.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, *(*unsafe.Pointer)(unsafe.Pointer(&hpc)), unsafe.Sizeof(hpc)); err != nil {
		return nil, err
	}
	si := &windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	si.Cb = uint32(unsafe.Sizeof(*si))
	// Without this, a shell started from a process whose stdio is redirected
	// (a service, CI) reads and writes those handles instead of the pseudo
	// console, so it never sees what's typed.
	si.Flags |= windows.STARTF_USESTDHANDLES
	var pi windows.ProcessInformation
	cl, _ := windows.UTF16PtrFromString(cmdline)
	flags := uint32(windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_UNICODE_ENVIRONMENT)

	if isSystem() {
		// Running as a service: start the shell as the person logged in at the console.
		sid := windows.WTSGetActiveConsoleSessionId()
		var tok windows.Token
		if err := windows.WTSQueryUserToken(sid, &tok); err != nil {
			windows.ClosePseudoConsole(hpc)
			return nil, errors.New("Nobody is signed in on this PC, so there's no user to open a terminal for.")
		}
		defer tok.Close()
		var env *uint16
		_ = windows.CreateEnvironmentBlock(&env, tok, false)
		defer windows.DestroyEnvironmentBlock(env)
		dir, _ := tok.GetUserProfileDirectory()
		dirp, _ := windows.UTF16PtrFromString(dir)
		err = windows.CreateProcessAsUser(tok, nil, cl, nil, nil, false, flags, env, dirp, &si.StartupInfo, &pi)
	} else {
		home, _ := os.UserHomeDir()
		dirp, _ := windows.UTF16PtrFromString(home)
		err = windows.CreateProcess(nil, cl, nil, nil, false, flags, nil, dirp, &si.StartupInfo, &pi)
	}
	if err != nil {
		windows.ClosePseudoConsole(hpc)
		return nil, err
	}
	return &conpty{hpc: hpc, in: os.NewFile(uintptr(ourIn), "in"), out: os.NewFile(uintptr(ourOut), "out"), proc: pi.Process, thread: pi.Thread}, nil
}
