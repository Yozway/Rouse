//go:build !windows

package tailnet

import "os/exec"

func hide(*exec.Cmd) {}
