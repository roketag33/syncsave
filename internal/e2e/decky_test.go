package e2e

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/steamtest"
)

// Story 5.1: the Steam Deck in game mode, against the real Service. The
// plugin links the shortcut, prepares and finishes under the name it got
// (dolphin-emu), and asks a sync when the Deck wakes up. Synthetic saves
// and a synthetic Steam tree only.

const deckSave = "dolphin-gc/GALE01"

// deckDevice is a Linux device whose HOME holds the Flatpak Dolphin with a
// GameCube save, enrolled with token and synchronised once.
func deckDevice(t *testing.T, svc *service, token string, gci []byte) (*daemon.Ops, string) {
	t.Helper()
	home := t.TempDir()
	save := filepath.Join(home, ".var", "app", "org.DolphinEmu.dolphin-emu", "data", "dolphin-emu",
		"GC", "USA", "Card A", "01-GALE-synthetic.gci")
	discTree(t, filepath.Dir(save), map[string][]byte{filepath.Base(save): gci})
	steamtest.WriteShortcuts(t, home, "123", steamtest.DolphinFlatpak)
	ops := discDaemon(t, svc, "linux", map[string]string{"HOME": home}, token)
	if _, err := ops.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	return ops, save
}

// deckName links the Dolphin shortcut as the plugin does.
func deckName(t *testing.T, ops *daemon.Ops) string {
	t.Helper()
	res, err := ops.ResolveShortcut(context.Background(), steamtest.GameID(steamtest.DolphinFlatpak))
	if err != nil || !res.Linked || res.Name != "dolphin-emu" {
		t.Fatalf("shortcut: %+v %v", res, err)
	}
	return res.Name
}

// E05-REQ-18, E05-REQ-19, INV-3, INV-4: the gate finds a Conflict (the PC
// sent a Version while the Deck holds an unsent one); the plugin lets the
// game start, and the finish after it leaves the Conflict open, the save
// of the Deck untouched.
func TestE2EDeckConflictAtTheGateStaysOpen(t *testing.T) {
	svc := startService(t)
	ctx := context.Background()
	tokenPC, player := svc.enroll(t, "", "PC")
	tokenDeck, _ := svc.enroll(t, player, "Deck")
	first := []byte("gci of an invented game")
	pc, pcSave := deckDevice(t, svc, tokenPC, first)
	if it := discSync(t, pc)[deckSave]; it.State != daemon.StateUpToDate {
		t.Fatalf("first sync of the PC: %+v", it)
	}
	deck, save := deckDevice(t, svc, tokenDeck, first)
	if it := discSync(t, deck)[deckSave]; it.State != daemon.StateUpToDate {
		t.Fatalf("first sync of the Deck: %+v", it)
	}

	discTree(t, filepath.Dir(pcSave), map[string][]byte{filepath.Base(pcSave): []byte("progress of the PC")})
	if it := discSync(t, pc)[deckSave]; it.State != daemon.StateUpToDate || it.Action != daemon.ActionUpload {
		t.Fatalf("sync of the PC: %+v", it)
	}
	discTree(t, filepath.Dir(save), map[string][]byte{filepath.Base(save): []byte("progress of the Deck, unsent")})

	name := deckName(t, deck)
	res, err := deck.Prepare(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	if it := byKey(res)[deckSave]; it.State != daemon.StateConflict {
		t.Fatalf("gate: %+v, want conflict", it)
	}
	if b, _ := os.ReadFile(save); !bytes.Equal(b, []byte("progress of the Deck, unsent")) {
		t.Fatalf("the gate replaced the save of the Deck: %q", b)
	}

	discTree(t, filepath.Dir(save), map[string][]byte{filepath.Base(save): []byte("progress of the Deck, after the game")})
	res, err = deck.Finish(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	if it := byKey(res)[deckSave]; it.State != daemon.StateConflict {
		t.Errorf("finish: %+v, want the Conflict still open", it)
	}
	if b, _ := os.ReadFile(save); !bytes.Equal(b, []byte("progress of the Deck, after the game")) {
		t.Errorf("the finish replaced the save of the Deck: %q", b)
	}
	cs, err := deck.Conflicts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cs.Conflicts) != 1 {
		t.Errorf("conflicts %+v, want one open", cs.Conflicts)
	}
}

// E05-REQ-25, E05-REQ-26, E05-REQ-29: the game ends without network; the
// finish keeps the Version waiting; once the Service is back, the sync the
// plugin asks at the wake-up sends it and makes it the Head.
func TestE2EDeckOfflineFinishThenWakeUpSync(t *testing.T) {
	svc := startService(t)
	ctx := context.Background()
	token, player := svc.enroll(t, "", "Deck")
	deck, save := deckDevice(t, svc, token, []byte("gci of an invented game"))
	if it := discSync(t, deck)[deckSave]; it.State != daemon.StateUpToDate {
		t.Fatalf("first sync: %+v", it)
	}
	name := deckName(t, deck)
	if _, err := deck.Prepare(ctx, name); err != nil {
		t.Fatal(err)
	}

	svc.stop()
	discTree(t, filepath.Dir(save), map[string][]byte{filepath.Base(save): []byte("progress made offline")})
	res, err := deck.Finish(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	it := byKey(res)[deckSave]
	if it.State != daemon.StateUploadPending || it.VersionID == "" {
		t.Fatalf("finish offline: %+v", it)
	}
	if svc.blobExists(t, player, it.VersionID) {
		t.Fatal("the archive reached the stopped Service")
	}

	svc.restart(t)
	if got := discSync(t, deck)[deckSave]; got.State != daemon.StateUpToDate || got.Head != it.VersionID {
		t.Errorf("sync at the wake-up: %+v, want %s as the Head", got, it.VersionID)
	}
	if !svc.blobExists(t, player, it.VersionID) {
		t.Error("the Version did not reach the Service")
	}
}
