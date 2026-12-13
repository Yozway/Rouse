//go:build !windows

package files

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

func isHidden(dir, name string, _ fs.FileInfo) bool { return len(name) > 0 && name[0] == '.' }

// trash moves to the user's trash when it's on the same filesystem,
// otherwise deletes.
func trash(p string) error {
	home, _ := os.UserHomeDir()
	var dir string
	switch runtime.GOOS {
	case "darwin":
		dir = filepath.Join(home, ".Trash")
	case "linux":
		dir = filepath.Join(home, ".local", "share", "Trash", "files")
	}
	if dir != "" && home != "" {
		if err := os.MkdirAll(dir, 0o700); err == nil {
			dst := filepath.Join(dir, filepath.Base(p))
			if _, err := os.Lstat(dst); err == nil {
				dst += "." + time.Now().Format("20060102-150405")
			}
			if err := os.Rename(p, dst); err == nil {
				if runtime.GOOS == "linux" {
					info := filepath.Join(filepath.Dir(dir), "info", filepath.Base(dst)+".trashinfo")
					_ = os.MkdirAll(filepath.Dir(info), 0o700)
					_ = os.WriteFile(info, []byte("[Trash Info]\nPath="+p+"\nDeletionDate="+time.Now().Format("2006-01-02T15:04:05")+"\n"), 0o600)
				}
				return nil
			}
		}
	}
	return os.RemoveAll(p)
}
