//go:build (darwin && !cgo) || android || (!linux && !windows && !darwin)

package desktop

import "os/exec"

func availablePlatform() (bool, string) {
	if OpenEncoded != nil {
		return true, ""
	}
	return false, "Remote desktop isn't included in this build."
}

func openPlatform() (Backend, error) { return nil, ErrUnavailable }

func hideCmd(*exec.Cmd) {}

