package e2e

// Verify of story 6.1 with the real Service: a PC creates the account and
// sends the progress of a RetroArch game; a muOS console, simulated under a
// temporary rootfs and whose clock says 1970, joins the account by a
// pairing code the PC approves, then the hook of muOS prepares the alias
// retroarch before the game and finishes it after: the console resumes the
// game of the PC, and the PC gets the progress of the console. Synthetic
// ROMs and saves only.

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/protocol"
)

// E06-REQ-07 to E06-REQ-11, E06-REQ-20, E06-REQ-24 to E06-REQ-26, INV-16: the console is
// recognised as muOS, joins the account, resumes the game of the PC
// through the alias retroarch, and its progress reaches the PC.
func TestE2EMuOSConsoleResumesTheGameOfThePC(t *testing.T) {
	ctx := context.Background()
	svc := startService(t)

	// The PC: {APPDATA}/RetroArch, saves sorted by core.
	appA := t.TempDir()
	romsA := filepath.Join(appA, "Roms")
	writeTestFile(t, filepath.Join(romsA, "snes", "Invented Game (USA).sfc"), e2eROM)
	rootA := filepath.Join(appA, "RetroArch")
	writeTestFile(t, filepath.Join(rootA, "retroarch.cfg"), []byte("rgui_browser_directory = \""+romsA+"\"\n"))
	fileA := filepath.Join(rootA, "saves", "Snes9x", "Invented Game (USA).srm")
	writeTestFile(t, fileA, []byte("start"))
	opsA, _, _ := newDaemonClock(t, appA)
	if _, err := opsA.CreateAccount(ctx, daemon.AccountRequest{ServerURL: svc.url, DeviceName: "PC"}); err != nil {
		t.Fatal(err)
	}

	// The console: muOS on the internal card, its clock in 1970.
	rootfs := t.TempDir()
	writeTestFile(t, filepath.Join(rootfs, "opt", "muos", "version"), []byte("invented"))
	writeTestFile(t, filepath.Join(rootfs, "mnt", "mmc", "ROMS", "SFC", "jeu.sfc"), e2eROM)
	fileB := filepath.Join(rootfs, "mnt", "mmc", "MUOS", "save", "file", "Snes9x", "jeu.srm")
	writeTestFile(t, fileB, []byte("start"))
	dirB := filepath.Join(t.TempDir(), "SyncSave")
	clockB := &fakeClock{}
	opsB, err := daemon.New(daemon.Config{
		StateDir:  dirB,
		GOOS:      "linux",
		Getenv:    func(k string) string { return map[string]string{"SYNCSAVE_ROOTFS": rootfs}[k] },
		Clock:     clockB,
		Processes: func() (map[string]bool, error) { return map[string]bool{}, nil },
		WallClock: func() time.Time { return time.Unix(0, 0) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if scan, err := opsB.Scan(ctx); err != nil || scan.Firmware != "muos" {
		t.Fatalf("scan of the console: firmware %q, %v", scan.Firmware, err)
	}
	if st, err := opsB.Status(ctx); err != nil || st.Enrolled {
		t.Fatalf("status before the link: %+v, %v", st, err)
	}

	waiting, err := opsB.StartJoin(ctx, daemon.AccountRequest{ServerURL: svc.url, DeviceType: protocol.DeviceTypeHandheld})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := opsA.Pair(ctx, waiting.PairingCode); err != nil {
		t.Fatalf("approval on the PC: %v", err)
	}
	clockB.advance(30 * time.Second)
	if linked, err := opsB.JoinStatus(ctx); err != nil || linked.State != daemon.JoinLinked {
		t.Fatalf("link of the console: %+v, %v", linked, err)
	}
	if st, err := opsB.Status(ctx); err != nil || !st.Enrolled {
		t.Fatalf("status after the link: %+v, %v", st, err)
	}

	hash := romhash.Sum(romhash.RuleSNES, e2eROM)
	k := "retroarch-snes9x/" + hash
	if it := syncItem(t, opsA, k); it.State != daemon.StateUpToDate {
		t.Fatalf("first sync of the PC: %+v", it)
	}
	if it := syncItem(t, opsB, k); it.State != daemon.StateUpToDate {
		t.Fatalf("first sync of the console: %+v", it)
	}

	// The PC plays and synchronises; the hook of muOS prepares the game.
	writeTestFile(t, fileA, []byte("progress from the PC"))
	fromPC := oneFileVersion(t, []byte("progress from the PC"))
	if it := syncItem(t, opsA, k); it.VersionID != fromPC {
		t.Fatalf("the PC did not send its progress: %+v", it)
	}
	prep, err := opsB.Prepare(ctx, "retroarch")
	if err != nil {
		t.Fatal(err)
	}
	if it := byKey(prep)[k]; !it.Written || it.VersionID != fromPC {
		t.Fatalf("prepare retroarch on the console: %+v", it)
	}
	if got, err := os.ReadFile(fileB); err != nil || string(got) != "progress from the PC" {
		t.Errorf("jeu.srm of the console = %q, %v", got, err)
	}

	// The console plays; the hook finishes the game; the PC gets it.
	writeTestFile(t, fileB, []byte("progress from the console"))
	fromConsole := oneFileVersion(t, []byte("progress from the console"))
	fin, err := opsB.Finish(ctx, "retroarch")
	if err != nil {
		t.Fatal(err)
	}
	if it := byKey(fin)[k]; it.VersionID != fromConsole || it.Head != fromConsole {
		t.Fatalf("finish retroarch on the console: %+v", it)
	}
	if it := syncItem(t, opsA, k); !it.Written || it.VersionID != fromConsole {
		t.Fatalf("the PC did not write the progress of the console: %+v", it)
	}
	if got, err := os.ReadFile(fileA); err != nil || string(got) != "progress from the console" {
		t.Errorf("save file of the PC = %q, %v", got, err)
	}

	// E06-REQ-26: the console keeps the time of the Service, never its own
	// 1970 clock.
	st, err := state.Load(dirB)
	if err != nil {
		t.Fatal(err)
	}
	if st.LastServiceTime == "" || st.LastServiceTime < "2020" {
		t.Errorf("last time of the Service on the console %q", st.LastServiceTime)
	}
}
