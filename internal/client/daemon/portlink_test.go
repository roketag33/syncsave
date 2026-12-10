package daemon_test

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
)

// Follow-up review of story 3.4: writes through the linked save folder of a
// port (EmuDeck). Synthetic saves only.

// portLinkOrSkip makes link a symbolic link to target (kind "symlink"), or a
// junction under Windows (kind "junction"); it skips the test when the
// system refuses it.
func portLinkOrSkip(t *testing.T, kind, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	switch kind {
	case "junction":
		if runtime.GOOS != "windows" {
			t.Skip("junctions are a Windows feature")
		}
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Skipf("junctions unavailable: %v: %s", err, out)
		}
	default:
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("symbolic links unavailable: %v", err)
		}
	}
}

// isLinkPath reports whether p is still a symbolic link or a junction (a
// junction is ModeIrregular since Go 1.23, and os.Readlink reads it).
func isLinkPath(p string) bool {
	fi, err := os.Lstat(p)
	if err != nil {
		return false
	}
	if fi.Mode()&fs.ModeSymlink != 0 {
		return true
	}
	_, err = os.Readlink(p)
	return fi.Mode()&fs.ModeIrregular != 0 && err == nil
}

// INV-3: the second Device whose save folder of Ship of Harkinian is a
// relative link, a chain of links or a junction gets the Version in the
// target: the link stays, the target holds the save files and keeps the
// file it had outside the scope, nothing is left next to it.
func TestPortSaveWrittenThroughEachKindOfLink(t *testing.T) {
	cases := []struct {
		name string
		link func(t *testing.T, target, link string)
	}{
		{"relative link", func(t *testing.T, target, link string) {
			if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
				t.Fatal(err)
			}
			rel, err := filepath.Rel(filepath.Dir(link), target)
			if err != nil {
				t.Skipf("no relative path from the link to the target: %v", err)
			}
			portLinkOrSkip(t, "symlink", rel, link)
		}},
		{"chain of links", func(t *testing.T, target, link string) {
			middle := filepath.Join(filepath.Dir(target), "soh-link")
			portLinkOrSkip(t, "symlink", target, middle)
			portLinkOrSkip(t, "symlink", middle, link)
		}},
		{"junction", func(t *testing.T, target, link string) { portLinkOrSkip(t, "junction", target, link) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc := servicetest.New(t)
			a, b := newPortFixture(t), newPortFixture(t)
			saves := map[string][]byte{"file1.sav": []byte("progress of slot 1"), "global.sav": []byte("global flags")}
			for rel, content := range saves {
				discWrite(t, a.sohRoot(), map[string][]byte{"Save/" + rel: content})
			}
			discWrite(t, b.sohRoot(), map[string][]byte{"oot.otr": []byte("assets of the second Device")})
			// The target lies next to the Documents of the second Device, as
			// Emulation/saves does next to the home folder.
			target := filepath.Join(b.vars["USERPROFILE"], "Emulation", "saves", "soh")
			discWrite(t, target, map[string][]byte{"stray.otr": []byte("an archive dropped in the saves")})
			link := filepath.Join(b.sohRoot(), "Save")
			c.link(t, target, link)
			a.enroll(svc)
			b.enrollToken(svc, servicetest.Token2)
			a.scan()
			b.scan()

			sohID := treeVersion(t, saves)
			if it := a.sync()[sohItem]; !sent(it) || it.VersionID != sohID {
				t.Fatalf("first Device: %+v, want %s", it, sohID)
			}
			if it := b.sync()[sohItem]; !it.Written || it.VersionID != sohID || it.State != daemon.StateUpToDate {
				t.Fatalf("second Device: %+v", it)
			}
			if !isLinkPath(link) {
				t.Fatal("the save folder is no longer a link")
			}
			for rel, content := range saves {
				if got := discRead(t, filepath.Join(target, rel)); !bytes.Equal(got, content) {
					t.Errorf("%s in the target = %q", rel, got)
				}
			}
			if got := discRead(t, filepath.Join(target, "stray.otr")); string(got) != "an archive dropped in the saves" {
				t.Errorf("the file outside the scope changed: %q", got)
			}
			if got := discRead(t, filepath.Join(b.sohRoot(), "oot.otr")); string(got) != "assets of the second Device" {
				t.Errorf("an asset of the second Device changed: %q", got)
			}
			noLeftovers(t, target)
			noLeftovers(t, link)
		})
	}
}

// INV-1 to INV-3: on the second Device, the save folder of Ship of
// Harkinian links to the root of the port itself: it gives no Save, so the
// Version of the first Device is never written there; the root, its assets
// and the link stay as they are.
func TestPortUnsafeLinkIsNeverWritten(t *testing.T) {
	svc := servicetest.New(t)
	a, b := newPortFixture(t), newPortFixture(t)
	discWrite(t, a.sohRoot(), map[string][]byte{"Save/file1.sav": []byte("progress of slot 1")})
	assets := map[string][]byte{"oot.otr": []byte("assets of the second Device"), "file1.sav": []byte("a file of the root")}
	discWrite(t, b.sohRoot(), assets)
	link := filepath.Join(b.sohRoot(), "Save")
	portLinkOrSkip(t, "symlink", b.sohRoot(), link)
	a.enroll(svc)
	b.enrollToken(svc, servicetest.Token2)
	a.scan()
	b.scan()
	if it := a.sync()[sohItem]; !sent(it) {
		t.Fatalf("first Device: %+v", it)
	}
	if it, ok := b.sync()[sohItem]; ok && it.Written {
		t.Fatalf("second Device wrote through the link: %+v", it)
	}
	if !isLinkPath(link) {
		t.Fatal("the save folder is no longer a link")
	}
	for rel, content := range assets {
		if got := discRead(t, filepath.Join(b.sohRoot(), rel)); !bytes.Equal(got, content) {
			t.Errorf("%s of the root changed: %q", rel, got)
		}
	}
	entries, err := os.ReadDir(filepath.Dir(b.sohRoot()))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("next to the root: %v", entries)
	}
}
