//go:build darwin

package power

func supported() []string { return []string{"sleep", "restart", "shutdown", "lock"} }

func do(op string) error {
	switch op {
	case "sleep":
		return run("pmset", "sleepnow")
	case "restart":
		return run("shutdown", "-r", "now")
	case "shutdown":
		return run("shutdown", "-h", "now")
	case "lock":
		// Fallback when the session helper is not running: sleeping the
		// display locks the Mac when "require password" is on (default).
		return run("pmset", "displaysleepnow")
	}
	return nil
}
