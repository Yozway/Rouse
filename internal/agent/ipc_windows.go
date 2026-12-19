//go:build windows

package agent

import (
	"net"
	"time"

	"github.com/Microsoft/go-winio"
)

const (
	helperPipe = `\\.\pipe\rouse-helper`
	// screenPipe is for the screen helper the service starts as SYSTEM in
	// the console session. Only SYSTEM may connect, so a user's program can't
	// pose as it and receive remote-control sessions.
	screenPipe = `\\.\pipe\rouse-screen`
)

func listenScreenHelper() (net.Listener, error) {
	return winio.ListenPipe(screenPipe, &winio.PipeConfig{SecurityDescriptor: "D:P(A;;GA;;;SY)", InputBufferSize: 1 << 20, OutputBufferSize: 1 << 20})
}

// DialScreenHelper connects the screen helper to the service.
func DialScreenHelper() (net.Conn, error) {
	t := 3 * time.Second
	return winio.DialPipe(screenPipe, &t)
}

func listenHelper() (net.Listener, error) {
	// SYSTEM: full access; signed-in users: read/write (to connect).
	return winio.ListenPipe(helperPipe, &winio.PipeConfig{SecurityDescriptor: "D:P(A;;GA;;;SY)(A;;GRGW;;;IU)", MessageMode: false, InputBufferSize: 1 << 20, OutputBufferSize: 1 << 20})
}

func dialHelper() (net.Conn, error) {
	t := 3 * time.Second
	return winio.DialPipe(helperPipe, &t)
}
