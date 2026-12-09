//go:build windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// E04-REQ-28: on Windows, where mode 0600 means nothing, the private key
// carries a protected DACL, read back here, with one entry that allows the
// current user, its owner, and nobody else.
func TestKeygenRestrictsTheKeyToTheCurrentUserOnWindows(t *testing.T) {
	out := filepath.Join(keyDir(t), "k.pem")
	keygenAt(t, out)

	sd, err := windows.GetNamedSecurityInfo(out, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	control, _, err := sd.Control()
	if err != nil {
		t.Fatal(err)
	}
	if control&windows.SE_DACL_PROTECTED == 0 {
		t.Error("the DACL is not protected: the key inherits the entries of its folder")
	}
	me, err := currentUserSID()
	if err != nil {
		t.Fatal(err)
	}
	owner, _, err := sd.Owner()
	if err != nil {
		t.Fatal(err)
	}
	if owner.String() != me {
		t.Errorf("owner %s, want the current user %s", owner, me)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if dacl == nil {
		t.Fatal("no DACL: every account has access to the key")
	}
	if dacl.AceCount != 1 {
		t.Fatalf("%d entries in the DACL (%s), want one for the current user", dacl.AceCount, sd)
	}
	var ace *windows.ACCESS_ALLOWED_ACE
	if err := windows.GetAce(dacl, 0, &ace); err != nil {
		t.Fatal(err)
	}
	if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
		t.Errorf("entry of type %d, want an allowed entry", ace.Header.AceType)
	}
	if sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart)); sid.String() != me {
		t.Errorf("the entry allows %s, want the current user %s only", sid, me)
	}
	if ace.Mask&windows.FILE_READ_DATA == 0 {
		t.Errorf("the entry of the current user does not allow reading (mask %#x)", ace.Mask)
	}
	// The owner still reads the key it just made, and signs with it.
	if _, err := os.ReadFile(out); err != nil {
		t.Errorf("the current user cannot read the key: %v", err)
	}
	if _, err := readPrivateKey(out); err != nil {
		t.Errorf("the key does not read back: %v", err)
	}
}

// When the access list cannot be built, keygen fails and writes nothing:
// the key never stays readable by other accounts.
func TestKeygenWritesNothingWithoutTheAccessList(t *testing.T) {
	old := keySecurity
	keySecurity = func() (*windows.SECURITY_DESCRIPTOR, error) { return nil, errors.New("no descriptor") }
	t.Cleanup(func() { keySecurity = old })

	out := filepath.Join(keyDir(t), "k.pem")
	r := runTool("keygen", "--out", out)
	if r.code != 1 || !strings.Contains(r.stderr, "nothing was written") {
		t.Errorf("code %d, stderr %q; want 1 and nothing written", r.code, r.stderr)
	}
	if _, err := os.Lstat(out); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a file is left at the key path: %v", err)
	}
	if strings.Contains(r.stdout, "public_key") {
		t.Errorf("a public key was printed for a key not written:\n%s", r.stdout)
	}
}
