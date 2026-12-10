package e2e

// Verify of story 8.3 on the side of the Daemon, with the real Service and
// a WebDAV test server: the export reads the Heads in the storage of the
// Player, goes on past a Head it cannot read, and runs without the Service
// from the last Heads the Device knows; a restoration of a Version whose
// archive is missing from the storage is refused and changes nothing.
// Synthetic save folders only; simulated monotonic clocks.

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// changeB changes game B in Eden on A and synchronises A; it returns the
// Version of game B now in the folder of A.
func (e *storageEnv) changeB(t *testing.T, text string) string {
	t.Helper()
	dir := synthtest.SwitchSave(t, e.a.appdata, "eden", synthtest.ProfileA, synthtest.TitleB, map[string]string{"save.bin": text})
	if _, err := e.a.ops.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	id, _ := content(t, dir)
	return id
}

// exported indexes the Saves an export wrote by TitleID.
func exported(res daemon.ExportResult) map[string]daemon.ExportedSave {
	out := map[string]daemon.ExportedSave{}
	for _, s := range res.Saves {
		out[s.Key.TitleID] = s
	}
	return out
}

// stateFile is the content of state.json of a device.
func stateFile(t *testing.T, d *device) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(d.stateDir, state.FileName))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// checkExported checks that an export wrote Version id of the Save of
// title, verified.
func checkExported(t *testing.T, res daemon.ExportResult, title, id string) {
	t.Helper()
	s, ok := exported(res)[title]
	switch {
	case !ok:
		t.Errorf("%s not exported: %+v", title, res)
	case s.VersionID != id:
		t.Errorf("%s exported at %s, want %s", title, s.VersionID, id)
	default:
		if got, _ := content(t, s.Folder); got != id {
			t.Errorf("the folder of %s holds %s, want %s", title, got, id)
		}
	}
}

// E08-REQ-33 to E08-REQ-35, INV-9, INV-15, INV-16: both Heads of the account
// are kept in the storage of the Player. With the Service, the export of B
// reads them there. One archive removed from the storage, the export of A
// writes the other Save and names the missing one (storage_blob_missing),
// without error. The Service stopped, B, which keeps the credential, exports
// the last Heads it knows (game A, which it follows, and game B, known from
// the changes feed only), read from the storage, and says it ran offline;
// a missing archive is named there too. No export writes into state.json.
func TestE2EStorageExportPartialAndOffline(t *testing.T) {
	ctx := context.Background()
	e := newStorageEnv(t)
	e.connectA(t)
	_, versionA := e.changeA(t, "progress of game A, kept by the player")
	versionB := e.changeB(t, "progress of game B, kept by the player")
	for _, id := range []string{versionA, versionB} {
		if loc := e.location(t, id); loc != protocol.BlobLocationPlayer {
			t.Fatalf("%s kept in %q, want the storage of the player", id, loc)
		}
	}

	// B synchronises: it takes the credential and learns the Heads of every
	// Save of the account from the changes feed, game B included, which it
	// does not follow (INV-16: Heads given by the Service only).
	if _, err := e.b.ops.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if st, err := e.b.ops.StorageStatus(ctx); err != nil || st.State != daemon.StorageConnected {
		t.Fatalf("storage of B: %+v, %v", st, err)
	}
	stB := mustState(t, e.b)
	for title, want := range map[string]string{synthtest.TitleA: versionA, synthtest.TitleB: versionB} {
		if got, ok := stB.KnownHeadOf(switchKey(title)); !ok || got != want {
			t.Errorf("known Head of %s on B: %q, %v; want %s", title, got, ok, want)
		}
	}

	// E08-REQ-33: with the Service.
	before := stateFile(t, e.b)
	res, err := e.b.ops.Export(ctx, filepath.Join(t.TempDir(), "online"))
	if err != nil {
		t.Fatalf("export of B: %v", err)
	}
	if res.Offline || len(res.Missing) != 0 || res.Missing == nil || len(res.Saves) != 2 {
		t.Errorf("export of B with the Service: %+v", res)
	}
	checkExported(t, res, synthtest.TitleA, versionA)
	checkExported(t, res, synthtest.TitleB, versionB)

	// E08-REQ-35: the archive of game B removed from the storage.
	keyB := e.key(t, versionB)
	rawB := e.wd.Files()[keyB]
	e.wd.Remove(keyB)
	out := filepath.Join(t.TempDir(), "partial")
	res, err = e.a.ops.Export(ctx, out)
	if err != nil {
		t.Fatalf("partial export of A: %v", err)
	}
	checkExported(t, res, synthtest.TitleA, versionA)
	if len(res.Saves) != 1 || len(res.Missing) != 1 {
		t.Fatalf("partial export: %+v", res)
	}
	m := res.Missing[0]
	if m.Key != switchKey(synthtest.TitleB) || m.VersionID != versionB || m.Code != daemon.CodeStorageBlobMissing || m.Message == "" {
		t.Errorf("missing Save: %+v", m)
	}
	if _, err := os.Stat(filepath.Join(out, "switch", "switch-save-fs", synthtest.TitleB+"--account")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder of the missing Save exists: %v", err)
	}

	// E08-REQ-34: the archive back, the Service stopped.
	e.wd.Place(keyB, rawB)
	e.svc.stop()
	res, err = e.b.ops.Export(ctx, filepath.Join(t.TempDir(), "offline"))
	if err != nil {
		t.Fatalf("export of B without the Service: %v", err)
	}
	if !res.Offline || len(res.Missing) != 0 || len(res.Saves) != 2 {
		t.Errorf("export of B without the Service: %+v", res)
	}
	checkExported(t, res, synthtest.TitleA, versionA)
	checkExported(t, res, synthtest.TitleB, versionB)

	// Without the Service, a missing archive is named as well.
	keyA := e.key(t, versionA)
	e.wd.Remove(keyA)
	res, err = e.b.ops.Export(ctx, filepath.Join(t.TempDir(), "offline-partial"))
	if err != nil {
		t.Fatalf("partial export of B without the Service: %v", err)
	}
	if !res.Offline || len(res.Saves) != 1 || len(res.Missing) != 1 ||
		res.Missing[0].Key != switchKey(synthtest.TitleA) || res.Missing[0].Code != daemon.CodeStorageBlobMissing {
		t.Errorf("partial export of B without the Service: %+v", res)
	}
	checkExported(t, res, synthtest.TitleB, versionB)
	if after := stateFile(t, e.b); !bytes.Equal(before, after) {
		t.Error("an export changed state.json of B")
	}
	e.checkNoSecret(t, e.wd.Password)
}

// E08-REQ-32, INV-3, INV-9: the archive of a Version of the history kept in
// the storage of the Player is removed there; restoring it is refused with
// storage_blob_missing, nothing is committed at the Service, its Head stays,
// and the files of the Device are unchanged. Once the archive is back, the
// restoration works.
func TestE2EStorageRestoreMissingArchive(t *testing.T) {
	ctx := context.Background()
	e := newStorageEnv(t)
	e.connectA(t)
	_, first := e.changeA(t, "first progress kept by the player")
	_, second := e.changeA(t, "second progress kept by the player")
	if head := e.serviceHead(t); head != second {
		t.Fatalf("Head %s, want %s", head, second)
	}
	key := e.key(t, first)
	raw := e.wd.Files()[key]
	e.wd.Remove(key)
	edenBefore, lichiiBefore := tree(t, e.a.folderA("eden")), tree(t, e.a.folderA("lichii"))
	commitsBefore := len(e.svc.requests.of(e.a.token, "POST", "/v1/commits"))

	_, err := e.a.ops.Restore(ctx, "eden", synthtest.TitleA, first)
	if codeOf(err) != daemon.CodeStorageBlobMissing {
		t.Fatalf("restore of a Version whose archive is missing: %v, want %s", err, daemon.CodeStorageBlobMissing)
	}
	if n := len(e.svc.requests.of(e.a.token, "POST", "/v1/commits")); n != commitsBefore {
		t.Errorf("%d commits sent by the refused restoration", n-commitsBefore)
	}
	if head := e.serviceHead(t); head != second {
		t.Errorf("Head after the refused restoration: %s, want %s", head, second)
	}
	if after := tree(t, e.a.folderA("eden")); !equalTrees(edenBefore, after) {
		t.Errorf("the Eden folder changed: %v, was %v", after, edenBefore)
	}
	if after := tree(t, e.a.folderA("lichii")); !equalTrees(lichiiBefore, after) {
		t.Errorf("the Lichii folder changed: %v, was %v", after, lichiiBefore)
	}

	e.wd.Place(key, raw)
	res, err := e.a.ops.Restore(ctx, "eden", synthtest.TitleA, first)
	if err != nil || res.Head != first {
		t.Fatalf("restore once the archive is back: %+v, %v", res, err)
	}
	if id, _ := content(t, e.a.folderA("eden")); id != first {
		t.Errorf("the Eden folder holds %s after the restoration, want %s", id, first)
	}
	e.checkNoSecret(t, e.wd.Password)
}

func equalTrees(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}
