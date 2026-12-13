package mobile

import "syscall"

// Only Android uses this package; this keeps `go vet ./...` working on Windows.
func setBroadcast(fd uintptr) error {
	return syscall.SetsockoptInt(syscall.Handle(fd), syscall.SOL_SOCKET, syscall.SO_BROADCAST, 1)
}
