package agent

import (
	"os"
	"os/user"
	"runtime"

	"github.com/yozway/rouse/internal/files"
)

// defaultFileRoots: on Windows every fixed drive; elsewhere the home of the
// terminal user (or the current user).
func defaultFileRoots(termUser string) []string {
	if runtime.GOOS == "windows" {
		var out []string
		for c := 'C'; c <= 'Z'; c++ {
			p := string(c) + `:\`
			if _, err := os.Stat(p); err == nil {
				out = append(out, p)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	if runtime.GOOS == "android" {
		if _, err := os.Stat("/storage/emulated/0"); err == nil {
			return []string{"/storage/emulated/0"}
		}
	}
	return files.DefaultRoots(userHome(termUser))
}

// userHome is the home folder of the terminal user, or "".
func userHome(termUser string) string {
	if termUser != "" {
		if u, err := user.Lookup(termUser); err == nil {
			return u.HomeDir
		}
	}
	return ""
}
