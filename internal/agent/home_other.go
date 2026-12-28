//go:build !windows

package agent

import (
	"os"
	"runtime"
)

// pasteHome is the home folder of the person using this device.
func (a *Agent) pasteHome() (string, error) {
	if runtime.GOOS == "android" {
		return "/storage/emulated/0", nil
	}
	a.mu.Lock()
	u := a.Cfg.TermUser
	a.mu.Unlock()
	if h := userHome(u); h != "" {
		return h, nil
	}
	return os.UserHomeDir()
}
