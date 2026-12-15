//go:build !windows

package secure

import "os"

// RestrictDir makes dir private to the account running Rouse.
func RestrictDir(dir string) error { return os.Chmod(dir, 0o700) }
