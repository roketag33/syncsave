//go:build windows

package main

import (
	"fmt"
	"io/fs"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// keySecurity returns the security descriptor of a new private key; tests
// replace it to make it fail.
var keySecurity = privateKeySecurity

// createPrivate creates path, which must not exist, for writing. Mode 0600
// means nothing on Windows: the file gets a protected DACL with a single
// entry that grants access to the current user, its owner. Protected, it
// inherits no entry of its folder, so no other account (Users,
// Authenticated Users, an administrator's group) can read the key. The
// descriptor is given to CreateFile: the file never exists with another
// DACL, and when the descriptor cannot be built, nothing is created.
func createPrivate(path string) (*os.File, error) {
	sd, err := keySecurity()
	if err != nil {
		return nil, fmt.Errorf("cannot restrict the key to the current user: %w", err)
	}
	sa := &windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(*sa))
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	h, err := windows.CreateFile(name, windows.GENERIC_WRITE, 0, sa, windows.CREATE_NEW, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}

// privateKeySecurity builds the descriptor of a private key: owned by the
// current user, with a protected DACL ("P") that allows all file access
// ("FA") to that user only.
func privateKeySecurity() (*windows.SECURITY_DESCRIPTOR, error) {
	sid, err := currentUserSID()
	if err != nil {
		return nil, err
	}
	return windows.SecurityDescriptorFromString("O:" + sid + "D:P(A;;FA;;;" + sid + ")")
}

// currentUserSID returns the SID of the user of this process, as a string.
func currentUserSID() (string, error) {
	token, err := windows.OpenCurrentProcessToken()
	if err != nil {
		return "", err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return "", err
	}
	return user.User.Sid.String(), nil
}
