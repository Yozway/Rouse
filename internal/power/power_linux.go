//go:build linux && !android

package power

func supported() []string { return []string{"sleep", "restart", "shutdown", "lock"} }

func do(op string) error {
	switch op {
	case "sleep":
		return run("systemctl", "suspend")
	case "restart":
		return run("systemctl", "reboot")
	case "shutdown":
		return run("systemctl", "poweroff")
	case "lock":
		return run("loginctl", "lock-sessions")
	}
	return nil
}
