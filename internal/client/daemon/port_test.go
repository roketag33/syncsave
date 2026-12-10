package daemon_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Story 3.4: the PC ports on a Windows device. Ship of Harkinian lives in
// the Documents of USERPROFILE, Zelda64Recomp under LOCALAPPDATA. Synthetic
// saves only: the asset archives and the ROM are invented bytes.

// newPortFixture returns a fixture whose USERPROFILE and LOCALAPPDATA are
// temporary folders.
func newPortFixture(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	f.vars = map[string]string{"USERPROFILE": t.TempDir(), "LOCALAPPDATA": t.TempDir()}
	f.reopen()
	return f
}

func (f *fixture) sohRoot() string {
	return filepath.Join(f.vars["USERPROFILE"], "Documents", "Ship of Harkinian")
}

func (f *fixture) recompRoot() string {
	return filepath.Join(f.vars["LOCALAPPDATA"], "Zelda64Recompiled")
}

var (
	sohKey    = protocol.SaveKey{System: "n64", TitleID: "SOH", FormatFamily: "n64-soh-save", Slot: "save"}
	recompKey = protocol.SaveKey{System: "n64", TitleID: "ZELDA64RECOMP", FormatFamily: "n64-zelda64recomp-save", Slot: "save"}
)

const (
	sohItem    = "ship-of-harkinian/SOH"
	recompItem = "zelda64recomp/ZELDA64RECOMP"
)

// portAssets are the files a port keeps next to its saves: asset archives
// built from the ROM, settings, logs, mods, the executable and the ROM it
// copied. None of them may enter a Version (INV-1, INV-2).
var portAssets = map[string][]byte{
	"oot.otr":              []byte("assets built from the ROM"),
	"soh.otr":              []byte("assets of the port"),
	"shipofharkinian.json": []byte("settings"),
	"imgui.ini":            []byte("window settings"),
	"logs/soh.log":         []byte("log"),
	"mods/custom.otr":      []byte("a mod"),
	"soh.exe":              []byte("the executable"),
	"oot.z64":              []byte("a ROM copied by the player"),
}

// E03-REQ-53 to E03-REQ-55, INV-1, INV-2, INV-3: the save folder of a port
// on two Devices is one Save of the Game of its Adapter, identified with its
// name and never to confirm; its Version holds its save files alone; the
// second Device gets them without its assets, settings or a file dropped in
// its save folder changing.
func TestPortSaveAcrossTwoDaemons(t *testing.T) {
	svc := servicetest.New(t)
	a, b := newPortFixture(t), newPortFixture(t)
	saves := map[string][]byte{"file1.sav": []byte("progress of slot 1"), "global.sav": []byte("global flags")}
	for rel, content := range saves {
		discWrite(t, a.sohRoot(), map[string][]byte{"Save/" + rel: content})
	}
	discWrite(t, a.sohRoot(), portAssets)
	discWrite(t, a.sohRoot(), map[string][]byte{"Save/stray.otr": []byte("an asset archive dropped in the saves")})
	recomp := map[string][]byte{"mm.n64.us.1.0.bin": []byte("majora progress")}
	discWrite(t, a.recompRoot(), map[string][]byte{
		"saves/mm.n64.us.1.0.bin": recomp["mm.n64.us.1.0.bin"],
		"saves/mm.n64.us.1.0.z64": []byte("a ROM dropped in the saves"),
		"mm.n64.us.1.0.z64":       []byte("the ROM the port copied"),
		"config.json":             []byte("settings"),
	})
	// The second Device: the port is installed, its save folder is empty but
	// for an archive dropped there, and its own settings differ.
	bAssets := map[string][]byte{
		"oot.otr":              []byte("assets of the second Device"),
		"shipofharkinian.json": []byte("settings of the second Device"),
		"Save/stray.otr":       []byte("an archive of the second Device"),
	}
	discWrite(t, b.sohRoot(), bAssets)
	a.enroll(svc)
	b.enrollToken(svc, servicetest.Token2)

	for _, f := range []*fixture{a, b} {
		scan := f.scan()
		if len(scan.ProfileChoices) != 0 {
			t.Errorf("profile choices %+v", scan.ProfileChoices)
		}
		found := false
		for _, e := range scan.Emulators {
			if e.Adapter == "ship-of-harkinian" {
				found = true
				if e.Method != "auto" || e.Profile != "device" {
					t.Errorf("ship-of-harkinian: method %q, profile %q", e.Method, e.Profile)
				}
			}
		}
		if !found {
			t.Errorf("ship-of-harkinian not found: %+v", scan.Emulators)
		}
	}

	sohID := treeVersion(t, saves)
	recompID := treeVersion(t, recomp)
	items := a.sync()
	if it := items[sohItem]; !sent(it) || it.VersionID != sohID || it.Key != sohKey {
		t.Fatalf("first Device soh: %+v, want %s", it, sohID)
	}
	if it := items[recompItem]; !sent(it) || it.VersionID != recompID || it.Key != recompKey {
		t.Fatalf("first Device zelda64recomp: %+v, want %s", it, recompID)
	}
	if len(items) != 2 || svc.Puts() != 2 {
		t.Errorf("items %v, %d archives", items, svc.Puts())
	}
	if head, ok := svc.Head(sohKey); !ok || head != sohID {
		t.Errorf("Head of soh %q", head)
	}

	// The Game of each port: the one its Adapter declares, named, identified.
	for _, f := range []*fixture{a, b} {
		g := f.games()["SOH"]
		if g.System != "n64" || g.GameID != "SOH" || g.Level != "internal_id" || g.Status != daemon.GameIdentified || g.Held ||
			g.Name != "The Legend of Zelda: Ocarina of Time (Ship of Harkinian)" || g.Key == nil || *g.Key != sohKey || g.Message != nil {
			t.Errorf("game of Ship of Harkinian: %+v", g)
		}
	}
	if g := a.games()["ZELDA64RECOMP"]; g.Status != daemon.GameIdentified || g.Held || g.Name != "The Legend of Zelda: Majora's Mask (Zelda64Recomp)" {
		t.Errorf("game of Zelda64Recomp: %+v", g)
	}

	// The second Device gets the save files, nothing else.
	if it := b.sync()[sohItem]; !it.Written || it.VersionID != sohID || it.State != daemon.StateUpToDate || it.Key != sohKey {
		t.Fatalf("second Device soh: %+v", it)
	}
	for rel, content := range saves {
		if got := discRead(t, filepath.Join(b.sohRoot(), "Save", rel)); !bytes.Equal(got, content) {
			t.Errorf("%s of the second Device = %q", rel, got)
		}
	}
	for rel, content := range bAssets {
		if got := discRead(t, filepath.Join(b.sohRoot(), filepath.FromSlash(rel))); !bytes.Equal(got, content) {
			t.Errorf("%s of the second Device changed: %q", rel, got)
		}
	}
	noLeftovers(t, filepath.Join(b.sohRoot(), "Save"))

	// The first Device plays: the second gets the progress.
	progress := map[string][]byte{"file1.sav": []byte("progress of slot 1, further"), "global.sav": saves["global.sav"]}
	retroWrite(t, filepath.Join(a.sohRoot(), "Save", "file1.sav"), progress["file1.sav"])
	progressID := treeVersion(t, progress)
	if it := a.sync()[sohItem]; !sent(it) || it.VersionID != progressID {
		t.Fatalf("first Device progress: %+v, want %s", it, progressID)
	}
	if it := b.sync()[sohItem]; !it.Written || it.VersionID != progressID {
		t.Fatalf("second Device progress: %+v", it)
	}
	if got := discRead(t, filepath.Join(b.sohRoot(), "Save", "file1.sav")); !bytes.Equal(got, progress["file1.sav"]) {
		t.Errorf("file1.sav of the second Device = %q", got)
	}
	if got := discRead(t, filepath.Join(a.sohRoot(), "oot.otr")); !bytes.Equal(got, portAssets["oot.otr"]) {
		t.Error("an asset archive of the first Device changed")
	}
}

// INV-3, INV-4: a port save changed on a Device and not sent is never
// replaced: both Versions are kept in a Conflict.
func TestPortNoOverwriteOfALocalChange(t *testing.T) {
	svc := servicetest.New(t)
	a, b := newPortFixture(t), newPortFixture(t)
	for _, f := range []*fixture{a, b} {
		discWrite(t, f.sohRoot(), map[string][]byte{"Save/file1.sav": []byte("start")})
	}
	a.enroll(svc)
	b.enrollToken(svc, servicetest.Token2)
	a.scan()
	b.scan()
	if it := a.sync()[sohItem]; !sent(it) {
		t.Fatalf("first Device: %+v", it)
	}
	if it := b.sync()[sohItem]; it.State != daemon.StateUpToDate || it.Written {
		t.Fatalf("second Device: %+v", it)
	}
	retroWrite(t, filepath.Join(a.sohRoot(), "Save", "file1.sav"), []byte("first Device"))
	if it := a.sync()[sohItem]; !sent(it) {
		t.Fatalf("first Device change: %+v", it)
	}
	local := []byte("second Device, not sent")
	retroWrite(t, filepath.Join(b.sohRoot(), "Save", "file1.sav"), local)
	if it := b.sync()[sohItem]; it.Written || it.State != daemon.StateConflict {
		t.Errorf("second Device: %+v, want a conflict without a write", it)
	}
	if got := discRead(t, filepath.Join(b.sohRoot(), "Save", "file1.sav")); !bytes.Equal(got, local) {
		t.Error("the local change of the port save was replaced")
	}
	if cs := svc.Conflicts(sohKey); len(cs) != 1 {
		t.Errorf("Service conflicts %+v", cs)
	}
}

// A port save folder linked elsewhere (EmuDeck style) receives the Version
// of the other Device through its target: the link stays a link, the target
// holds the save files, the assets next to the link are untouched.
func TestPortSaveWrittenThroughALink(t *testing.T) {
	svc := servicetest.New(t)
	a, b := newPortFixture(t), newPortFixture(t)
	saves := map[string][]byte{"file1.sav": []byte("progress of slot 1"), "global.sav": []byte("global flags")}
	for rel, content := range saves {
		discWrite(t, a.sohRoot(), map[string][]byte{"Save/" + rel: content})
	}
	bAssets := map[string][]byte{
		"oot.otr":              []byte("assets of the second Device"),
		"shipofharkinian.json": []byte("settings of the second Device"),
	}
	discWrite(t, b.sohRoot(), bAssets)
	target := filepath.Join(t.TempDir(), "Emulation", "saves", "soh")
	discWrite(t, target, map[string][]byte{"stray.otr": []byte("an archive dropped in the saves")})
	link := filepath.Join(b.sohRoot(), "Save")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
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
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the save folder is no longer a link: %v, %v", fi, err)
	}
	for rel, content := range saves {
		if got := discRead(t, filepath.Join(target, rel)); !bytes.Equal(got, content) {
			t.Errorf("%s in the target = %q", rel, got)
		}
	}
	for rel, content := range bAssets {
		if got := discRead(t, filepath.Join(b.sohRoot(), rel)); !bytes.Equal(got, content) {
			t.Errorf("%s of the second Device changed: %q", rel, got)
		}
	}
	noLeftovers(t, target)
}
