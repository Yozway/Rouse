//go:build windows

package power

import (
	"syscall"

	"golang.org/x/sys/windows"
)

func supported() []string { return []string{"sleep", "restart", "shutdown", "lock"} }

var (
	powrprof        = syscall.NewLazyDLL("powrprof.dll")
	setSuspendState = powrprof.NewProc("SetSuspendState")
	user32          = syscall.NewLazyDLL("user32.dll")
	lockWorkStation = user32.NewProc("LockWorkStation")
)

func do(op string) error {
	switch op {
	case "sleep":
		if err := enableShutdownPrivilege(); err != nil {
			return err
		}
		r, _, e := setSuspendState.Call(0, 0, 0)
		if r == 0 {
			return e
		}
		return nil
	case "restart":
		return run("shutdown.exe", "/r", "/t", "0", "/f")
	case "shutdown":
		return run("shutdown.exe", "/s", "/t", "0", "/f")
	case "lock":
		// Works only when running in the user's session (helper/foreground).
		r, _, e := lockWorkStation.Call()
		if r == 0 {
			return e
		}
		return nil
	}
	return nil
}

// LockInSession locks from the session helper.
func LockInSession() error { return do("lock") }

func enableShutdownPrivilege() error {
	var tok windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &tok); err != nil {
		return err
	}
	defer tok.Close()
	var luid windows.LUID
	if err := windows.LookupPrivilegeValue(nil, windows.StringToUTF16Ptr("SeShutdownPrivilege"), &luid); err != nil {
		return err
	}
	tp := windows.Tokenprivileges{PrivilegeCount: 1}
	tp.Privileges[0] = windows.LUIDAndAttributes{Luid: luid, Attributes: windows.SE_PRIVILEGE_ENABLED}
	return windows.AdjustTokenPrivileges(tok, false, &tp, 0, nil, nil)
}
