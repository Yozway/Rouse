//go:build windows

package main

import "golang.org/x/sys/windows"

func singleInstance() bool {
	name, _ := windows.UTF16PtrFromString(`Local\RouseSessionHelper`)
	_, err := windows.CreateMutex(nil, false, name)
	return err != windows.ERROR_ALREADY_EXISTS
}
