package daemon_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/protocol"
)

const wiiUTitle = "101C9400"

var wiiUKey = protocol.SaveKey{System: "wiiu", TitleID: wiiUTitle, FormatFamily: "wiiu-savedata", Slot: "save"}

// cemuSave writes the save of a Wii U game in a portable Cemu whose executable
// is in dir, and returns its file.
func cemuSave(t *testing.T, dir, progress string) string {
	t.Helper()
	p := filepath.Join(dir, "portable", "mlc01", "usr", "save", "00050000", "101c9400", "user", "80000001", "save.dat")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(progress), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// A portable emulator, in a folder nobody could guess, is found the first time
// the player starts it: its save leaves when it closes, without a question.
func TestAPortableEmulatorIsFoundOnceItRuns(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	f.enroll(svc)
	dir := filepath.Join(t.TempDir(), "Any place", "Cemu")
	cemuSave(t, dir, "one")
	f.sync()
	if _, ok := svc.Head(wiiUKey); ok {
		t.Fatal("found before it ever ran")
	}
	f.procs.folders = map[string]string{"cemu.exe": dir}
	f.tick()
	f.procs.set("cemu.exe")
	f.tick()
	cemuSave(t, dir, "two")
	f.procs.set()
	f.tick()
	if b := f.binding("cemu", wiiUTitle); b.BaseVersionID == nil {
		t.Fatalf("not sent when the emulator closed: %+v", b)
	}
	if _, ok := svc.Head(wiiUKey); !ok {
		t.Error("the account has no save of the game")
	}
	// Still found by a Daemon that starts again, the emulator closed.
	f.reopen()
	if it := f.sync()["cemu/"+wiiUTitle]; it.State != daemon.StateUpToDate {
		t.Errorf("after a restart: %+v", it)
	}
}

// INV-3, INV-4: a second copy of the emulator, elsewhere, holds other saves:
// they are no change of the ones of the first copy.
func TestASecondCopyOfAnEmulatorIsAnotherFolder(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	f.enroll(svc)
	run := func(dir string) {
		f.procs.folders = map[string]string{"cemu.exe": dir}
		f.procs.set("cemu.exe")
		f.tick()
		f.procs.set()
		f.tick()
	}
	first, second := filepath.Join(t.TempDir(), "Cemu"), filepath.Join(t.TempDir(), "Cemu old")
	cemuSave(t, first, "a long progress")
	old := cemuSave(t, second, "an old copy")
	f.tick()
	run(first)
	head, ok := svc.Head(wiiUKey)
	if !ok {
		t.Fatal("the first copy was not sent")
	}
	run(second)
	if now, _ := svc.Head(wiiUKey); now != head {
		t.Error("the old copy took the place of the progress of the account")
	}
	if it := f.sync()["cemu/"+wiiUTitle]; it.State != daemon.StateConflict || it.Written || readFile(t, old) != "an old copy" {
		t.Errorf("%+v", it)
	}
}

// The player shows the folder of the emulator: its data are found in it, for
// every Adapter of the program.
func TestLinkFindsTheDataInTheFolderShown(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Join(t.TempDir(), "Emulators", "Cemu")
	cemuSave(t, dir, "one")
	for _, shown := range []string{dir, filepath.Join(dir, "portable"), filepath.Dir(dir)} {
		res, err := f.ops.Link(context.Background(), "cemu", shown)
		if err != nil || len(res.Saves) != 1 || res.Saves[0].Key != wiiUKey {
			t.Errorf("%s: %+v, %v", shown, res, err)
		}
	}
	retro := filepath.Join(t.TempDir(), "RetroArch")
	retroWrite(t, filepath.Join(retro, "saves", "SwanStation", "Quest.srm"), []byte("card"))
	if _, err := f.ops.Link(context.Background(), "retroarch-snes9x", retro); err != nil {
		t.Fatal(err)
	}
	if st := f.state(); st.ManualRoots["retroarch-swanstation"] != retro || st.ManualRoots["eden"] != "" {
		t.Errorf("roots %v", st.ManualRoots)
	}
}
