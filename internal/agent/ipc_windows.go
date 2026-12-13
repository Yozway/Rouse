//go:build windows

package agent

import (
	"net"
	"time"

	"github.com/Microsoft/go-winio"
)

const helperPipe = `\\.\pipe\rouse-helper`

func listenHelper() (net.Listener, error) {
	// SYSTEM: full access; signed-in users: read/write (to connect).
	return winio.ListenPipe(helperPipe, &winio.PipeConfig{SecurityDescriptor: "D:P(A;;GA;;;SY)(A;;GRGW;;;IU)", MessageMode: false, InputBufferSize: 1 << 20, OutputBufferSize: 1 << 20})
}

func dialHelper() (net.Conn, error) {
	t := 3 * time.Second
	return winio.DialPipe(helperPipe, &t)
}
