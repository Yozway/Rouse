package files

import (
	"errors"
	"os"
	"path/filepath"
	"time"
)

// pasteDir makes a new, empty folder for files pasted into remote control:
// Downloads/Rouse/<date and time>. A folder per paste keeps the original file
// names. Empty folders left by earlier pastes (the files get moved out when
// they are pasted into a folder) are removed.
func (s *Sandbox) pasteDir() (string, error) {
	if s.Home == nil {
		return "", errors.New("Pasting files isn't available on this device.")
	}
	home, err := s.Home()
	if err != nil {
		return "", err
	}
	downloads := filepath.Join(home, "Downloads")
	if _, err := os.Stat(downloads); err != nil {
		if _, err := os.Stat(filepath.Join(home, "Download")); err == nil { // Android
			downloads = filepath.Join(home, "Download")
		}
	}
	base, err := s.Resolve(filepath.Join(downloads, "Rouse"))
	if err != nil {
		return "", err
	}
	for _, d := range []string{downloads, base} {
		if err := os.Mkdir(d, 0o755); err == nil {
			ownLike(d, home)
		} else if !errors.Is(err, os.ErrExist) {
			return "", friendly(err)
		}
	}
	if es, err := os.ReadDir(base); err == nil {
		for _, e := range es {
			if i, err := e.Info(); err == nil && e.IsDir() && time.Since(i.ModTime()) > time.Hour {
				_ = os.Remove(filepath.Join(base, e.Name())) // fails unless empty
			}
		}
	}
	dir := filepath.Join(base, time.Now().Format("2006-01-02 15-04-05"))
	err = os.Mkdir(dir, 0o755)
	if errors.Is(err, os.ErrExist) {
		dir = uniqueName(dir)
		err = os.Mkdir(dir, 0o755)
	}
	if err != nil {
		return "", friendly(err)
	}
	ownLike(dir, home)
	return dir, nil
}
