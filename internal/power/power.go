// Package power performs sleep, restart, shut down and lock.
// Lock needs the user's session, so on Windows and macOS it is delegated
// to the session helper (see agent); LockHook is set by the agent.
package power

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// LockHook runs lock inside the interactive session when set.
var LockHook func() error

// Supported returns the operations this platform supports.
func Supported() []string { return supported() }

// Do performs op: sleep, restart, shutdown, lock.
func Do(op string) error {
	ok := false
	for _, s := range supported() {
		if s == op {
			ok = true
		}
	}
	if !ok {
		return fmt.Errorf("this device can't %s", op)
	}
	if op == "lock" && LockHook != nil {
		if err := LockHook(); err == nil {
			return nil
		}
	}
	return do(op)
}

func run(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return errors.New(msg)
	}
	return nil
}
