//go:build !darwin

package tailnet

import "os/exec"

func macCommands() []command { return nil }

func runAs(*exec.Cmd, int) {}
