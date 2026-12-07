//go:build windows

package state

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// fileAllAccess is FILE_ALL_ACCESS: every right on a file or a folder.
const fileAllAccess = windows.STANDARD_RIGHTS_REQUIRED | windows.SYNCHRONIZE | 0x1FF

// Protect keeps the state folder for its owner only (AD-03): it holds the
// device token. A folder under the profile of the user (profileDir, case
// ignored) already is; elsewhere, Protect creates the folder if needed and
// sets a protected DACL with a single entry: full access for the current
// user, inherited by everything inside. The entry is applied to what the
// folder already holds as well.
func Protect(dir, profileDir string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if profileDir != "" && under(abs, profileDir) {
		return nil
	}
	if err := os.MkdirAll(abs, 0o700); err != nil {
		return fmt.Errorf("create state folder: %w", err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return fmt.Errorf("current user: %w", err)
	}
	acl, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{
		AccessPermissions: fileAllAccess,
		AccessMode:        windows.SET_ACCESS,
		Inheritance:       windows.SUB_CONTAINERS_AND_OBJECTS_INHERIT,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_USER,
			TrusteeValue: windows.TrusteeValueFromSID(user.User.Sid),
		},
	}}, nil)
	if err != nil {
		return fmt.Errorf("build the access list: %w", err)
	}
	err = windows.SetNamedSecurityInfo(abs, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, acl, nil)
	if err != nil {
		return fmt.Errorf("protect the state folder: %w", err)
	}
	return nil
}

// under reports whether path is profile or inside it, case ignored.
func under(path, profile string) bool {
	p, err := filepath.Abs(profile)
	if err != nil {
		return false
	}
	a := strings.ToLower(filepath.Clean(path))
	b := strings.ToLower(filepath.Clean(p))
	if a == b {
		return true
	}
	return strings.HasPrefix(a, strings.TrimSuffix(b, `\`)+`\`)
}
