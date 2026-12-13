//go:build !darwin || !cgo

package desktop

// RequestPermissions is only needed on macOS.
func RequestPermissions() {}
