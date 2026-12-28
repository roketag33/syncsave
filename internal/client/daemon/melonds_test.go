package daemon_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// Synthetic DS ROM and saves of story 3.7.
var (
	ndsROM  = synthtest.NDSROM("invented DS game", 0)
	ndsHash = romhash.Sum(romhash.RuleNDS, ndsROM)
	ndsKey  = protocol.SaveKey{System: "nds", TitleID: ndsHash, FormatFamily: "nds-raw-sram", Slot: "battery"}

	melonItem = "melonds/" + ndsHash
	coreItem  = "retroarch-melondsds/" + ndsHash
)

// melonFile is the save beside the ROM in the melonDS of the fixture.
func (f *fixture) melonFile() string { return filepath.Join(f.appdata, "Jeux DS", "Mon jeu.sav") }

// melon installs melonDS with its ROM; the save stays beside it.
func (f *fixture) melon() {
	f.t.Helper()
	dir := filepath.Dir(f.melonFile())
	retroWrite(f.t, filepath.Join(dir, "Mon jeu.nds"), ndsROM)
	retroWrite(f.t, filepath.Join(f.appdata, "EmuDeck", "Emulators", "melonDS", "melonDS.toml"), synthtest.MelonDS("", dir))
}

func readBytes(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// melonPair enrols two Devices: the first plays in melonDS, the second in
// the core melonDS DS of RetroArch, with the ROM under another name.
func melonPair(t *testing.T) (a, b *fixture, svc *servicetest.Service) {
	t.Helper()
	svc = servicetest.New(t)
	start := synthtest.NDSSave("start")
	a = newFixture(t)
	a.melon()
	retroWrite(t, a.melonFile(), start)
	a.enroll(svc)
	b = newFixture(t)
	b.retroROMs(map[string][]byte{"Game (Europe).nds": synthtest.NDSROM("invented DS game", 4096)})
	b.retroPlay("melonDS DS", "Game (Europe).srm", start)
	b.enrollToken(svc, servicetest.Token2)
	if it := a.sync()[melonItem]; !sent(it) || it.Key != ndsKey {
		t.Fatalf("melonDS: %+v", it)
	}
	if it := b.sync()[coreItem]; it.State != daemon.StateUpToDate || it.Written || it.Key != ndsKey {
		t.Fatalf("RetroArch: %+v", it)
	}
	return a, b, svc
}

// E03-REQ-62, E03-REQ-63: a game goes from melonDS to RetroArch and back,
// byte for byte, each file under its own name; the ROM is never sent.
func TestMelonDSToRetroArchAndBack(t *testing.T) {
	a, b, svc := melonPair(t)
	coreFile := filepath.Join(b.retroDir("melonDS DS"), "Game (Europe).srm")

	first := synthtest.NDSSave("played in melonDS")
	retroWrite(t, a.melonFile(), first)
	if it := a.sync()[melonItem]; !sent(it) || it.VersionID != fileVersion(t, first) {
		t.Fatalf("melonDS: %+v, want save.srm alone", it)
	}
	if it := b.sync()[coreItem]; !it.Written {
		t.Fatalf("RetroArch: %+v, want written", it)
	}
	if !bytes.Equal(readBytes(t, coreFile), first) {
		t.Error("the save of RetroArch is not the one of melonDS, byte for byte")
	}

	second := synthtest.NDSSave("then played in RetroArch")
	retroWrite(t, coreFile, second)
	if it := b.sync()[coreItem]; !sent(it) {
		t.Fatalf("RetroArch: %+v", it)
	}
	// melonDS runs: nothing is written under it (INV-3, AD-07).
	a.procs.set("melonds.exe")
	if it := a.sync()[melonItem]; it.Written || !bytes.Equal(readBytes(t, a.melonFile()), first) {
		t.Fatalf("written while melonDS runs: %+v", it)
	}
	a.procs.set()
	if it := a.sync()[melonItem]; !it.Written {
		t.Fatalf("melonDS: %+v, want written", it)
	}
	if !bytes.Equal(readBytes(t, a.melonFile()), second) {
		t.Error("the save of melonDS is not the one of RetroArch, byte for byte")
	}
	// INV-7: the replaced save is in the vault; INV-2: the ROM is untouched.
	a.vaulted("melonds", ndsHash, fileVersion(t, first))
	if !bytes.Equal(readBytes(t, filepath.Join(filepath.Dir(a.melonFile()), "Mon jeu.nds")), ndsROM) {
		t.Error("the ROM changed")
	}
	noFileLeftovers(t, filepath.Dir(a.melonFile()))
	if svc.Puts() != 3 {
		t.Errorf("%d archives, want 3", svc.Puts())
	}
}

// INV-3, INV-4: played on both sides, both Versions are kept.
func TestMelonDSNoOverwriteConflictKeepsBoth(t *testing.T) {
	a, b, svc := melonPair(t)
	retroWrite(t, a.melonFile(), synthtest.NDSSave("one side"))
	if it := a.sync()[melonItem]; !sent(it) {
		t.Fatalf("melonDS: %+v", it)
	}
	other := synthtest.NDSSave("the other side")
	b.retroPlay("melonDS DS", "Game (Europe).srm", other)
	if it := b.sync()[coreItem]; it.Written || it.State != daemon.StateConflict {
		t.Errorf("RetroArch: %+v, want a conflict without a write", it)
	}
	if !bytes.Equal(b.retroRead("melonDS DS", "Game (Europe).srm"), other) {
		t.Error("the local save was replaced")
	}
	if cs := svc.Conflicts(ndsKey); len(cs) != 1 {
		t.Errorf("Service conflicts %+v", cs)
	}
}

// E03-REQ-64: an empty file (melonDS for Android creates one at the first
// launch) is no progress: it is never sent, and takes the one of the account.
func TestMelonDSEmptyFile(t *testing.T) {
	svc := servicetest.New(t)
	a, b := newFixture(t), newFixture(t)
	a.melon()
	b.melon()
	retroWrite(t, a.melonFile(), synthtest.NDSSave("progress"))
	retroWrite(t, b.melonFile(), nil)
	a.enroll(svc)
	b.enrollToken(svc, servicetest.Token2)
	if it := b.sync()[melonItem]; sent(it) || svc.Puts() != 0 {
		t.Fatalf("an empty file was sent: %+v", it)
	}
	if it := a.sync()[melonItem]; !sent(it) {
		t.Fatalf("first Device: %+v", it)
	}
	if it := b.sync()[melonItem]; !it.Written || !bytes.Equal(readBytes(t, b.melonFile()), synthtest.NDSSave("progress")) {
		t.Fatalf("second Device: %+v, want the progress of the first", it)
	}
	// Emptied by a write in progress: not sent, and the Head stays.
	retroWrite(t, b.melonFile(), nil)
	if it := b.sync()[melonItem]; sent(it) || svc.Puts() != 1 {
		t.Errorf("an emptied file was sent: %+v", it)
	}
}

// E03-REQ-64: a save RetroArch compressed stays on its Device, with its
// reason: melonDS would read the compressed bytes as a save.
func TestMelonDSNeverGetsACompressedSave(t *testing.T) {
	_, b, svc := melonPair(t)
	b.retroPlay("melonDS DS", "Game (Europe).srm", append([]byte("#RZIPv\x01#"), synthtest.NDSSave("x")...))
	if it, ok := b.sync()[coreItem]; ok && sent(it) || svc.Puts() != 1 {
		t.Errorf("a compressed save was sent: %+v", it)
	}
	g := b.games()[ndsHash]
	if !g.Held || g.Message == nil || g.Message.Key != daemon.MessageCompressedSave {
		t.Errorf("game %+v, want held with its reason", g)
	}
	b.retroPlay("melonDS DS", "Game (Europe).srm", synthtest.NDSSave("not compressed any more"))
	if it := b.sync()[coreItem]; !sent(it) {
		t.Errorf("uncompressed again: %+v", it)
	}
}
