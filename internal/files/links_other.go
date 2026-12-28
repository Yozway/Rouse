//go:build !windows

package files

import (
	"os"
	"path/filepath"
	"syscall"
)

func resolveLinks(p string) (string, error) { return filepath.EvalSymlinks(p) }

// ownLike gives p the owner of ref. The agent often runs as root, and the
// person must be able to clean up folders made in their home.
func ownLike(p, ref string) {
	if st, err := os.Stat(ref); err == nil {
		if o, ok := st.Sys().(*syscall.Stat_t); ok {
			_ = os.Lchown(p, int(o.Uid), int(o.Gid))
		}
	}
}
