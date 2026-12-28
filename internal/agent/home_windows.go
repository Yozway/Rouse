//go:build windows

package agent

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// pasteHome is the profile folder of the person signed in at this PC.
func (a *Agent) pasteHome() (string, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	if !u.User.Sid.IsWellKnown(windows.WinLocalSystemSid) {
		return os.UserHomeDir()
	}
	// Running as the service: look up who is at the console.
	var tok windows.Token
	if err := windows.WTSQueryUserToken(windows.WTSGetActiveConsoleSessionId(), &tok); err != nil {
		return "", errors.New("Nobody is signed in on this PC, so there's nowhere to put the files.")
	}
	defer tok.Close()
	return tok.GetUserProfileDirectory()
}
