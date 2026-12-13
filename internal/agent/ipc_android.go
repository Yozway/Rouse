//go:build android

package agent

import (
	"errors"
	"net"
)

func listenHelper() (net.Listener, error) { return nil, errors.New("no helper on Android") }
func dialHelper() (net.Conn, error)       { return nil, errors.New("no helper on Android") }
