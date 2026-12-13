//go:build windows

package files

import (
	"io/fs"
	"os"
	"syscall"
	"unsafe"
)

func isHidden(dir, name string, info fs.FileInfo) bool {
	if a, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
		return a.FileAttributes&syscall.FILE_ATTRIBUTE_HIDDEN != 0
	}
	return false
}

var (
	shell32          = syscall.NewLazyDLL("shell32.dll")
	shFileOperationW = shell32.NewProc("SHFileOperationW")
)

type shFileOpStruct struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

// trash sends to the Recycle Bin (FO_DELETE + FOF_ALLOWUNDO), else deletes.
func trash(p string) error {
	from, err := syscall.UTF16FromString(p)
	if err == nil {
		from = append(from, 0)                                                             // double-NUL terminated
		op := shFileOpStruct{wFunc: 3, pFrom: &from[0], fFlags: 0x40 | 0x10 | 0x400 | 0x4} // ALLOWUNDO|NOCONFIRMATION|NOERRORUI|SILENT
		r, _, _ := shFileOperationW.Call(uintptr(unsafe.Pointer(&op)))
		if r == 0 {
			return nil
		}
	}
	return os.RemoveAll(p)
}
