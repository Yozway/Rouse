//go:build windows

package secure

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// RestrictDir makes dir (and everything created in it) readable only by
// SYSTEM, Administrators and the account running Rouse. On Windows the
// 0600/0700 modes Go accepts do nothing, and folders under ProgramData
// inherit "Users: read", which would expose the private keys and database.
func RestrictDir(dir string) error {
	tok := windows.GetCurrentProcessToken()
	tu, err := tok.GetTokenUser()
	if err != nil {
		return err
	}
	sddl := fmt.Sprintf("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;%s)", tu.User.Sid.String())
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}
