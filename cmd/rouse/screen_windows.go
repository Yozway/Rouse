//go:build windows

package main

import (
	"log"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"github.com/yozway/rouse/internal/agent"
	"github.com/yozway/rouse/internal/config"
	"github.com/yozway/rouse/internal/desktop"
	"golang.org/x/sys/windows"
)

// The screen helper is this program started by the service as SYSTEM inside
// the console session (where the monitor is). Unlike the session helper,
// which runs as the signed-in person, it can see and control the Windows
// sign-in and lock screens, so you can unlock a PC that woke from sleep.
// It only serves remote desktop; prompts and the tray stay with the person's
// own session helper. It can only talk to the service (SYSTEM-only pipe), and
// it dies with the service (kill-on-close job).

func startScreenHelper(a *agent.Agent) {
	go func() {
		if err := a.ServeScreenHelpers(); err != nil {
			log.Printf("screen helper pipe: %v", err)
		}
	}()
	go superviseScreenHelper()
}

func superviseScreenHelper() {
	job, err := killOnCloseJob()
	if err != nil {
		log.Printf("screen helper: %v", err)
		return
	}
	var cur windows.Handle
	curSess := ^uint32(0)
	var started time.Time
	for {
		sess := windows.WTSGetActiveConsoleSessionId()
		alive := cur != 0
		if alive {
			if ev, _ := windows.WaitForSingleObject(cur, 0); ev != uint32(windows.WAIT_TIMEOUT) {
				alive = false
			}
		}
		if sess != ^uint32(0) && sess != 0 && (sess != curSess || !alive) {
			if !alive && cur != 0 && time.Since(started) < 10*time.Second {
				time.Sleep(30 * time.Second) // it keeps crashing; don't spin
			}
			if cur != 0 {
				_ = windows.TerminateProcess(cur, 0)
				_ = windows.CloseHandle(cur)
				cur = 0
			}
			if h, err := spawnScreenHelper(sess); err != nil {
				log.Printf("screen helper: start in session %d: %v", sess, err)
			} else {
				_ = windows.AssignProcessToJobObject(job, h)
				cur, curSess, started = h, sess, time.Now()
			}
		}
		time.Sleep(3 * time.Second)
	}
}

func killOnCloseJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

// spawnScreenHelper starts `rouse screen-helper` as SYSTEM in session sess.
func spawnScreenHelper(sess uint32) (windows.Handle, error) {
	var tok windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ALL_ACCESS, &tok); err != nil {
		return 0, err
	}
	defer tok.Close()
	var dup windows.Token
	if err := windows.DuplicateTokenEx(tok, windows.MAXIMUM_ALLOWED, nil, windows.SecurityImpersonation, windows.TokenPrimary, &dup); err != nil {
		return 0, err
	}
	defer dup.Close()
	if err := windows.SetTokenInformation(dup, windows.TokenSessionId, (*byte)(unsafe.Pointer(&sess)), 4); err != nil {
		return 0, err
	}
	exe, err := os.Executable()
	if err != nil {
		return 0, err
	}
	cl, _ := windows.UTF16PtrFromString(windows.EscapeArg(exe) + " screen-helper")
	desk, _ := windows.UTF16PtrFromString(`winsta0\default`)
	si := windows.StartupInfo{Desktop: desk, Flags: windows.STARTF_USESHOWWINDOW, ShowWindow: windows.SW_HIDE}
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	if err := windows.CreateProcessAsUser(dup, nil, cl, nil, nil, false, windows.CREATE_NO_WINDOW|windows.CREATE_UNICODE_ENVIRONMENT, nil, nil, &si, &pi); err != nil {
		return 0, err
	}
	windows.CloseHandle(pi.Thread)
	return pi.Process, nil
}

// runScreenHelper is the `rouse screen-helper` command (started by the service).
func runScreenHelper() {
	if !runningAsSystem() {
		return // only the service may start it
	}
	if f, err := os.OpenFile(filepath.Join(config.DataDir(), "screen-helper.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600); err == nil {
		log.SetOutput(f)
	}
	desktop.EnableDPIAwarenessIfWindows()
	hc := &agent.HelperClient{Dial: agent.DialScreenHelper, UI: &agent.LocalUI{}}
	hc.Run()
}
