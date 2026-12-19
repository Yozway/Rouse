//go:build android

package agent

import (
	"errors"
	"net"
)

func listenHelper() (net.Listener, error) { return nil, errors.New("no helper on Android") }
func dialHelper() (net.Conn, error)       { return nil, errors.New("no helper on Android") }

func listenScreenHelper() (net.Listener, error) { return nil, errors.New("not needed on this system") }

// DialScreenHelper is Windows-only.
func DialScreenHelper() (net.Conn, error) { return nil, errors.New("not needed on this system") }
