//go:build windows

package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Follow-up (2) of the 2.1 review, AD-03: a state folder outside the
// Windows profile gets a protected DACL that only the current user is in,
// inherited by what it holds; a folder under the profile is left alone.
func TestProtectSetsOwnerOnlyACL(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "state")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The profile is another folder: dir is outside it.
	if err := Protect(dir, filepath.Join(base, "profile")); err != nil {
		t.Fatalf("Protect: %v", err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	checkOwnerOnly(t, dir, user.User.Sid, true)
	checkOwnerOnly(t, filepath.Join(dir, FileName), user.User.Sid, false)

	// A new file inherits the entry.
	if err := os.WriteFile(filepath.Join(dir, "new.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	checkOwnerOnly(t, filepath.Join(dir, "new.json"), user.User.Sid, false)

	// Under the profile (case ignored): nothing changes.
	profile := filepath.Join(base, "Profile")
	inside := filepath.Join(strings.ToLower(profile), "AppData", "SyncSave")
	if err := os.MkdirAll(inside, 0o700); err != nil {
		t.Fatal(err)
	}
	before := daclString(t, inside)
	if err := Protect(inside, profile); err != nil {
		t.Fatal(err)
	}
	if after := daclString(t, inside); after != before {
		t.Errorf("DACL under the profile changed:\n%s\n%s", before, after)
	}
}

func daclString(t *testing.T, path string) string {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	return sd.String()
}

func checkOwnerOnly(t *testing.T, path string, sid *windows.SID, folder bool) {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	if folder {
		control, _, err := sd.Control()
		if err != nil {
			t.Fatal(err)
		}
		if control&windows.SE_DACL_PROTECTED == 0 {
			t.Errorf("%s: DACL not protected (%s)", path, sd.String())
		}
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil {
		t.Fatalf("%s: DACL: %v", path, err)
	}
	if acl.AceCount == 0 {
		t.Fatalf("%s: empty DACL", path)
	}
	var mask windows.ACCESS_MASK
	for i := uint16(0); i < acl.AceCount; i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, uint32(i), &ace); err != nil {
			t.Fatal(err)
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			t.Errorf("%s: entry %d of type %d (%s)", path, i, ace.Header.AceType, sd.String())
			continue
		}
		aceSID := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if !aceSID.Equals(sid) {
			t.Errorf("%s: entry %d for %s, not the current user (%s)", path, i, aceSID.String(), sd.String())
		}
		if folder && ace.Header.AceFlags&(windows.OBJECT_INHERIT_ACE|windows.CONTAINER_INHERIT_ACE) !=
			windows.OBJECT_INHERIT_ACE|windows.CONTAINER_INHERIT_ACE {
			t.Errorf("%s: entry %d is not inherited by files and folders (%s)", path, i, sd.String())
		}
		mask |= ace.Mask
	}
	if mask&fileAllAccess != fileAllAccess && mask&windows.GENERIC_ALL == 0 {
		t.Errorf("%s: access %#x, want full access (%s)", path, mask, sd.String())
	}
}
