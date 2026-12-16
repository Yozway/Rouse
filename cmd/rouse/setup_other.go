//go:build !windows

package main

import "errors"

// Setup files are Windows-only; other systems use the install scripts.
func maybeSetup() bool { return false }

func cmdSetup() error {
	return errors.New("setup files are for Windows; use the install command from Add device")
}
