//go:build !windows

package main

import (
	"net"
	"os"
	"path/filepath"
)

var lockLn net.Listener

// singleInstance keeps one helper per user (abstract/unix socket lock).
func singleInstance() bool {
	dir, err := os.UserCacheDir()
	if err != nil {
		return true
	}
	p := filepath.Join(dir, "rouse", "helper.lock")
	if c, err := net.Dial("unix", p); err == nil {
		c.Close()
		return false
	}
	_ = os.Remove(p)
	l, err := net.Listen("unix", p)
	if err != nil {
		return true
	}
	lockLn = l
	return true
}
