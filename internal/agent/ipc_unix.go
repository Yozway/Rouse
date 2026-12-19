//go:build !windows && !android

package agent

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
)

// HelperSocket is where the service listens for session helpers. The
// directory is root-owned, so only the service can create the socket and
// helpers can trust what they connect to.
func HelperSocket() string {
	if runtime.GOOS == "darwin" {
		return "/var/run/rouse/helper.sock"
	}
	return "/run/rouse/helper.sock"
}

func listenHelper() (net.Listener, error) {
	p := HelperSocket()
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	_ = os.Remove(p)
	l, err := net.Listen("unix", p)
	if err != nil {
		return nil, err
	}
	_ = os.Chmod(p, 0o666)
	return l, nil
}

func dialHelper() (net.Conn, error) { return net.Dial("unix", HelperSocket()) }

func listenScreenHelper() (net.Listener, error) { return nil, errors.New("not needed on this system") }

// DialScreenHelper is Windows-only.
func DialScreenHelper() (net.Conn, error) { return nil, errors.New("not needed on this system") }
