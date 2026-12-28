//go:build windows

package files

import (
	"errors"
	"io/fs"
	"strings"

	"golang.org/x/sys/windows"
)

const volumeNameDOS = 0x0 // VOLUME_NAME_DOS: a "C:\..." style path

// resolveLinks returns the real path of an existing file or folder. Since
// Go 1.23 filepath.EvalSymlinks no longer follows junctions (mount points),
// which any user can create without special rights; asking Windows for the
// final path of an open handle follows symlinks and junctions alike.
func resolveLinks(p string) (string, error) {
	name, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return "", err
	}
	h, err := windows.CreateFile(name, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
			return "", fs.ErrNotExist
		}
		return "", err
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 512)
	for {
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), volumeNameDOS)
		if err != nil {
			return "", err
		}
		if int(n) < len(buf) {
			buf = buf[:n]
			break
		}
		buf = make([]uint16, n+1)
	}
	s := windows.UTF16ToString(buf)
	switch {
	case strings.HasPrefix(s, `\\?\UNC\`):
		s = `\\` + s[len(`\\?\UNC\`):]
	case strings.HasPrefix(s, `\\?\`):
		s = s[len(`\\?\`):]
	}
	return s, nil
}

// ownLike does nothing: new folders inherit the person's access rights.
func ownLike(p, ref string) {}
