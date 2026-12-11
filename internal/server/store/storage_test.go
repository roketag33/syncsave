package store_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/store"
)

// E08-REQ-06, E08-REQ-08: one storage per Player; an update replaces the
// credential, keeps connected_at and refreshes updated_at, both by the
// Service clock (INV-16). Another Player sees none of it (AD-14).
func TestStorageConnectionUpsertKeepsConnectedAt(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	t0 := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	clock := newTestClock(st, t0)
	pc := enroll(t, st, "", "PC")
	other := enroll(t, st, "", "Other")

	if _, err := st.StorageConnection(ctx, pc.PlayerID); !errors.Is(err, store.ErrStorageNotConnected) {
		t.Fatalf("before any connection: err = %v, want ErrStorageNotConnected", err)
	}

	first, err := st.PutStorageConnection(ctx, store.StorageConnection{
		PlayerID: pc.PlayerID, Kind: protocol.StorageKindWebDAV,
		URL: "https://cloud.example/remote.php/dav/files/alice/", Username: "alice",
		PasswordSealed: []byte{1, 2, 3},
	})
	if err != nil {
		t.Fatalf("first PutStorageConnection: %v", err)
	}
	if first.PlayerID != pc.PlayerID || first.Kind != protocol.StorageKindWebDAV || first.URL != "https://cloud.example/remote.php/dav/files/alice/" ||
		first.Username != "alice" || !bytes.Equal(first.PasswordSealed, []byte{1, 2, 3}) {
		t.Errorf("first connection = %+v", first)
	}
	if !first.ConnectedAt.Equal(t0) || !first.UpdatedAt.Equal(t0) || first.ConnectedAt.Location() != time.UTC {
		t.Errorf("first dates = %v, %v; want %v in UTC", first.ConnectedAt, first.UpdatedAt, t0)
	}

	t1 := clock.Add(time.Hour)
	second, err := st.PutStorageConnection(ctx, store.StorageConnection{
		PlayerID: pc.PlayerID, Kind: protocol.StorageKindWebDAV,
		URL: "https://other.example/dav/", Username: "bob",
		PasswordSealed: []byte{4, 5, 6, 7},
	})
	if err != nil {
		t.Fatalf("second PutStorageConnection: %v", err)
	}
	if second.URL != "https://other.example/dav/" || second.Username != "bob" || !bytes.Equal(second.PasswordSealed, []byte{4, 5, 6, 7}) {
		t.Errorf("second connection = %+v", second)
	}
	if !second.ConnectedAt.Equal(t0) {
		t.Errorf("connected_at = %v after an update, want the first connection %v", second.ConnectedAt, t0)
	}
	if !second.UpdatedAt.Equal(t1) {
		t.Errorf("updated_at = %v, want %v", second.UpdatedAt, t1)
	}

	got, err := st.StorageConnection(ctx, pc.PlayerID)
	if err != nil {
		t.Fatalf("StorageConnection: %v", err)
	}
	if got.PlayerID != second.PlayerID || got.Kind != second.Kind || got.URL != second.URL || got.Username != second.Username ||
		!bytes.Equal(got.PasswordSealed, second.PasswordSealed) || !got.ConnectedAt.Equal(t0) || !got.UpdatedAt.Equal(t1) {
		t.Errorf("read back = %+v, want %+v", got, second)
	}
	if n := count(t, pool, `SELECT count(*) FROM storage_connections`); n != 1 {
		t.Errorf("%d storage rows, want 1", n)
	}

	if _, err := st.StorageConnection(ctx, other.PlayerID); !errors.Is(err, store.ErrStorageNotConnected) {
		t.Errorf("another Player: err = %v, want ErrStorageNotConnected", err)
	}
	if _, err := st.PutStorageConnection(ctx, store.StorageConnection{
		PlayerID: "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b", Kind: protocol.StorageKindWebDAV,
		URL: "https://cloud.example/", Username: "x", PasswordSealed: []byte{1},
	}); !errors.Is(err, store.ErrPlayerNotFound) {
		t.Errorf("unknown Player: err = %v, want ErrPlayerNotFound", err)
	}
}

// The database refuses a kind other than webdav and empty values.
func TestStorageConnectionChecks(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	pc := enroll(t, st, "", "PC")
	valid := store.StorageConnection{
		PlayerID: pc.PlayerID, Kind: protocol.StorageKindWebDAV,
		URL: "https://cloud.example/", Username: "alice", PasswordSealed: []byte{1},
	}
	for name, change := range map[string]func(*store.StorageConnection){
		"kind":     func(c *store.StorageConnection) { c.Kind = "gdrive" },
		"url":      func(c *store.StorageConnection) { c.URL = "" },
		"username": func(c *store.StorageConnection) { c.Username = "" },
		"password": func(c *store.StorageConnection) { c.PasswordSealed = nil },
	} {
		c := valid
		change(&c)
		if _, err := st.PutStorageConnection(ctx, c); err == nil {
			t.Errorf("%s: expected a refusal", name)
		}
	}
	if _, err := st.StorageConnection(ctx, pc.PlayerID); !errors.Is(err, store.ErrStorageNotConnected) {
		t.Errorf("after refusals: err = %v, want ErrStorageNotConnected", err)
	}
}

// Follow-up review of story 8.1 (H2): once an archive of the Player is kept
// in their storage, another kind, address or user name answers
// ErrStorageChangeUnsupported and changes nothing; the password alone is
// still replaced. A hosted archive, or one of another Player, does not
// count.
func TestStorageConnectionChangeWithPlayerArchives(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	pc := enroll(t, st, "", "PC")
	other := enroll(t, st, "", "Other")
	conn := store.StorageConnection{
		PlayerID: pc.PlayerID, Kind: protocol.StorageKindWebDAV,
		URL: "https://cloud.example/remote.php/dav/files/alice/", Username: "alice", PasswordSealed: []byte{1},
	}
	if _, err := st.PutStorageConnection(ctx, conn); err != nil {
		t.Fatal(err)
	}
	// A hosted archive and an archive of another Player kept in their own
	// storage leave the address free.
	if _, err := st.RecordBlob(ctx, pc.PlayerID, store.BlobRecord{VersionID: vid("hosted"), CompressedBytes: 5, SizeBytes: 9, FileCount: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.RecordBlob(ctx, other.PlayerID, store.BlobRecord{
		VersionID: vid("theirs"), CompressedBytes: 5, SizeBytes: 9, FileCount: 1, Location: protocol.BlobLocationPlayer,
	}); err != nil {
		t.Fatal(err)
	}
	moved := conn
	moved.URL = "https://other.example/dav/"
	if _, err := st.PutStorageConnection(ctx, moved); err != nil {
		t.Fatalf("change without an archive in the storage: %v", err)
	}
	if _, err := st.PutStorageConnection(ctx, conn); err != nil {
		t.Fatal(err)
	}

	if _, err := st.RecordBlob(ctx, pc.PlayerID, store.BlobRecord{
		VersionID: vid("mine"), CompressedBytes: 7, SizeBytes: 11, FileCount: 2, Location: protocol.BlobLocationPlayer,
	}); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*store.StorageConnection){
		"url":      func(c *store.StorageConnection) { c.URL = "https://other.example/dav/" },
		"username": func(c *store.StorageConnection) { c.Username = "bob" },
	} {
		c := conn
		c.PasswordSealed = []byte{9, 9}
		change(&c)
		if _, err := st.PutStorageConnection(ctx, c); !errors.Is(err, store.ErrStorageChangeUnsupported) {
			t.Errorf("%s: err = %v, want ErrStorageChangeUnsupported", name, err)
		}
		got, err := st.StorageConnection(ctx, pc.PlayerID)
		if err != nil || got.URL != conn.URL || got.Username != conn.Username || !bytes.Equal(got.PasswordSealed, []byte{1}) {
			t.Errorf("%s: row after the refusal = %+v, %v; want it unchanged", name, got, err)
		}
	}
	renewed := conn
	renewed.PasswordSealed = []byte{2, 2}
	if got, err := st.PutStorageConnection(ctx, renewed); err != nil || !bytes.Equal(got.PasswordSealed, []byte{2, 2}) {
		t.Errorf("new password: %+v, %v", got, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM storage_connections`); n != 1 {
		t.Errorf("%d storage rows, want 1", n)
	}
}

// E08-REQ-18: RecordBlob writes the location of an archive ("" means the
// Service) and Blob reads it back; the first record keeps its location.
func TestRecordBlobLocation(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	pc := enroll(t, st, "", "PC")
	hosted, mine := vid("hosted"), vid("mine")

	if _, err := st.RecordBlob(ctx, pc.PlayerID, store.BlobRecord{VersionID: hosted, CompressedBytes: 5, SizeBytes: 9, FileCount: 1}); err != nil {
		t.Fatal(err)
	}
	created, err := st.RecordBlob(ctx, pc.PlayerID, store.BlobRecord{
		VersionID: mine, CompressedBytes: 7, SizeBytes: 11, FileCount: 2, Location: protocol.BlobLocationPlayer,
	})
	if err != nil || !created {
		t.Fatalf("record in the storage of the Player: %v, %v", created, err)
	}
	for id, want := range map[string]string{hosted: protocol.BlobLocationService, mine: protocol.BlobLocationPlayer} {
		b, err := st.Blob(ctx, pc.PlayerID, id)
		if err != nil {
			t.Fatalf("Blob %s: %v", id, err)
		}
		if b.Location != want {
			t.Errorf("location of %s = %q, want %q", id, b.Location, want)
		}
	}
	b, err := st.Blob(ctx, pc.PlayerID, mine)
	if err != nil || b.CompressedBytes != 7 || b.SizeBytes != 11 || b.FileCount != 2 {
		t.Errorf("blob in the storage of the Player = %+v, %v", b, err)
	}

	created, err = st.RecordBlob(ctx, pc.PlayerID, store.BlobRecord{
		VersionID: hosted, CompressedBytes: 5, SizeBytes: 9, FileCount: 1, Location: protocol.BlobLocationPlayer,
	})
	if err != nil || created {
		t.Fatalf("second record: %v, %v", created, err)
	}
	if b, err := st.Blob(ctx, pc.PlayerID, hosted); err != nil || b.Location != protocol.BlobLocationService {
		t.Errorf("the first record lost its location: %+v, %v", b, err)
	}

	if _, err := st.RecordBlob(ctx, pc.PlayerID, store.BlobRecord{VersionID: vid("elsewhere"), CompressedBytes: 1, FileCount: 1, Location: "elsewhere"}); err == nil {
		t.Error("an unknown location must be refused")
	}
}

// Follow-up review of story 8.4, INV-8: an archive that names the storage
// it was written to is recorded only while the Player keeps that storage;
// another address, another user name or no storage at all answers
// ErrStorageChanged and records nothing. An archive that names no storage
// (an older Daemon) is recorded as before.
func TestRecordBlobChecksStorage(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	pc := enroll(t, st, "", "PC")
	const kept = "https://cloud.example/remote.php/dav/files/alice/"
	record := func(id, url, username string) (bool, error) {
		return st.RecordBlob(ctx, pc.PlayerID, store.BlobRecord{
			VersionID: id, CompressedBytes: 5, SizeBytes: 9, FileCount: 1, Location: protocol.BlobLocationPlayer,
			StorageURL: url, StorageUsername: username,
		})
	}
	rows := func(id string) int {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM blobs WHERE version_id = $1`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	if _, err := record(vid("no storage"), kept, "alice"); !errors.Is(err, store.ErrStorageChanged) {
		t.Errorf("without a storage: err = %v, want ErrStorageChanged", err)
	}
	if _, err := st.PutStorageConnection(ctx, store.StorageConnection{
		PlayerID: pc.PlayerID, Kind: protocol.StorageKindWebDAV, URL: kept, Username: "alice", PasswordSealed: []byte{1},
	}); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string][2]string{
		"another address":   {"https://other.example/dav/", "alice"},
		"another user name": {kept, "bob"},
		"another user only": {"", "bob"},
	} {
		id := vid(name)
		if _, err := record(id, c[0], c[1]); !errors.Is(err, store.ErrStorageChanged) {
			t.Errorf("%s: err = %v, want ErrStorageChanged", name, err)
		}
		if n := rows(id); n != 0 {
			t.Errorf("%s: %d blob rows, want 0", name, n)
		}
	}
	for name, c := range map[string][2]string{
		"the kept storage": {kept, "alice"},
		"its address only": {kept, ""},
		"no storage named": {"", ""},
	} {
		id := vid(name)
		if created, err := record(id, c[0], c[1]); err != nil || !created {
			t.Errorf("%s: %v, %v; want recorded", name, created, err)
		}
	}
	// A storage named on an archive hosted at the Service is not compared.
	if created, err := st.RecordBlob(ctx, pc.PlayerID, store.BlobRecord{
		VersionID: vid("hosted"), CompressedBytes: 5, SizeBytes: 9, FileCount: 1, StorageURL: "https://other.example/dav/",
	}); err != nil || !created {
		t.Errorf("hosted archive: %v, %v", created, err)
	}
}

// Follow-up review of story 8.4, INV-8: a change of storage that holds the
// row of the storage makes a concurrent record of an archive wait, then
// refuse it with ErrStorageChanged: the archive is never declared in the
// storage just replaced.
func TestRecordBlobWaitsForAChangeOfStorage(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	pc := enroll(t, st, "", "PC")
	const kept = "https://cloud.example/remote.php/dav/files/alice/"
	if _, err := st.PutStorageConnection(ctx, store.StorageConnection{
		PlayerID: pc.PlayerID, Kind: protocol.StorageKindWebDAV, URL: kept, Username: "alice", PasswordSealed: []byte{1},
	}); err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `UPDATE storage_connections SET url = 'https://moved.example/dav/' WHERE player_id = $1`, pc.PlayerID); err != nil {
		t.Fatal(err)
	}
	id := vid("raced")
	done := make(chan error, 1)
	go func() {
		_, err := st.RecordBlob(ctx, pc.PlayerID, store.BlobRecord{
			VersionID: id, CompressedBytes: 5, SizeBytes: 9, FileCount: 1, Location: protocol.BlobLocationPlayer,
			StorageURL: kept, StorageUsername: "alice",
		})
		done <- err
	}()
	// The record waits for the lock of the row (no real wait: the state
	// of the database says so).
	for waiting := false; !waiting; {
		select {
		case err := <-done:
			t.Fatalf("the record did not wait for the change of storage: %v", err)
		default:
		}
		if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE NOT granted)`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, store.ErrStorageChanged) {
		t.Errorf("record after the change: err = %v, want ErrStorageChanged", err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM blobs WHERE version_id = $1`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("%d blob rows, want 0", n)
	}
}

// E08-REQ-18, E08-REQ-25: the history and the Versions of a Conflict tell
// where each archive is kept; a hosted Version stays "service" once the
// next ones go to the storage of the Player. Commit is unchanged: two
// commits on the same base open a Conflict (INV-4).
func TestVersionsReportBlobLocation(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	pc := enroll(t, st, "", "PC")
	deck := enroll(t, st, pc.PlayerID, "Deck")
	hosted, fromPC, fromDeck := vid("hosted"), vid("from pc"), vid("from deck")

	base := mustPush(t, st, pc, testKey, hosted, nil)
	for _, id := range []string{fromPC, fromDeck} {
		if _, err := st.RecordBlob(ctx, pc.PlayerID, store.BlobRecord{
			VersionID: id, CompressedBytes: 10, SizeBytes: 100, FileCount: 1, Location: protocol.BlobLocationPlayer,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.Commit(ctx, store.CommitInput{PlayerID: pc.PlayerID, DeviceID: pc.ID, Key: testKey, VersionID: fromPC, BaseVersionID: &hosted}); err != nil {
		t.Fatalf("commit from the PC: %v", err)
	}
	_, err := st.Commit(ctx, store.CommitInput{PlayerID: deck.PlayerID, DeviceID: deck.ID, Key: testKey, VersionID: fromDeck, BaseVersionID: &hosted})
	var hc *store.HeadChangedError
	if !errors.As(err, &hc) {
		t.Fatalf("commit from the Deck on the same base: err = %v, want *HeadChangedError", err)
	}

	history, err := st.History(ctx, pc.PlayerID, base.SaveID)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	want := map[string]string{hosted: protocol.BlobLocationService, fromPC: protocol.BlobLocationPlayer, fromDeck: protocol.BlobLocationPlayer}
	if len(history.Versions) != len(want) {
		t.Fatalf("history = %+v, want %d Versions", history.Versions, len(want))
	}
	for _, v := range history.Versions {
		if v.BlobLocation != want[v.VersionID] {
			t.Errorf("history: location of %s = %q, want %q", v.VersionID, v.BlobLocation, want[v.VersionID])
		}
	}

	saves, err := st.Saves(ctx, pc.PlayerID)
	if err != nil {
		t.Fatal(err)
	}
	if len(saves) != 1 || len(saves[0].OpenConflicts) != 1 || len(saves[0].OpenConflicts[0].Versions) != 2 {
		t.Fatalf("saves = %+v, want one open Conflict of two Versions", saves)
	}
	for _, v := range saves[0].OpenConflicts[0].Versions {
		if v.BlobLocation != protocol.BlobLocationPlayer {
			t.Errorf("conflict: location of %s = %q, want player", v.VersionID, v.BlobLocation)
		}
	}
	changes, err := st.Changes(ctx, pc.PlayerID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes.Saves) != 1 || len(changes.Saves[0].OpenConflicts) != 1 {
		t.Fatalf("changes = %+v", changes)
	}
	for _, v := range changes.Saves[0].OpenConflicts[0].Versions {
		if v.BlobLocation != protocol.BlobLocationPlayer {
			t.Errorf("changes: location of %s = %q, want player", v.VersionID, v.BlobLocation)
		}
	}

	// A Conflict between a hosted Version and one in the storage of the
	// Player reports each side's own location.
	other := protocol.SaveKey{System: testKey.System, TitleID: testKey.TitleID, FormatFamily: testKey.FormatFamily, Slot: "other"}
	h1, h2, p1 := vid("other hosted 1"), vid("other hosted 2"), vid("other player")
	mustPush(t, st, pc, other, h1, nil)
	mustPush(t, st, pc, other, h2, &h1)
	if _, err := st.RecordBlob(ctx, pc.PlayerID, store.BlobRecord{
		VersionID: p1, CompressedBytes: 10, SizeBytes: 100, FileCount: 1, Location: protocol.BlobLocationPlayer,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Commit(ctx, store.CommitInput{PlayerID: pc.PlayerID, DeviceID: deck.ID, Key: other, VersionID: p1, BaseVersionID: &h1}); !errors.As(err, &hc) {
		t.Fatalf("stale commit: err = %v, want *HeadChangedError", err)
	}
	saves, err = st.Saves(ctx, pc.PlayerID)
	if err != nil {
		t.Fatal(err)
	}
	mixed := map[string]string{h2: protocol.BlobLocationService, p1: protocol.BlobLocationPlayer}
	found := 0
	for _, s := range saves {
		if s.Key != other {
			continue
		}
		for _, c := range s.OpenConflicts {
			for _, v := range c.Versions {
				found++
				if v.BlobLocation != mixed[v.VersionID] {
					t.Errorf("mixed conflict: location of %s = %q, want %q", v.VersionID, v.BlobLocation, mixed[v.VersionID])
				}
			}
		}
	}
	if found != 2 {
		t.Errorf("mixed conflict: %d Versions, want 2", found)
	}
}

// E08-REQ-18, story 8.3 boundary: the sweep never selects an archive kept
// in the storage of the Player, however long it has been unreferenced; it
// still sweeps the hosted ones.
func TestSweepBlobsSkipsPlayerStorage(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	t0 := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	clock := newTestClock(st, t0)
	pc := enroll(t, st, "", "PC")
	hosted, mine := vid("hosted marked"), vid("player marked")
	recordBlob(t, st, pc.PlayerID, hosted)
	if _, err := st.RecordBlob(ctx, pc.PlayerID, store.BlobRecord{
		VersionID: mine, CompressedBytes: 10, SizeBytes: 100, FileCount: 1, Location: protocol.BlobLocationPlayer,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE blobs SET unreferenced_since = $1 WHERE player_id = $2`, t0, pc.PlayerID); err != nil {
		t.Fatal(err)
	}

	clock.Add(25 * time.Hour)
	swept, err := st.SweepBlobs(ctx, 24*time.Hour)
	if err != nil {
		t.Fatalf("SweepBlobs: %v", err)
	}
	if len(swept) != 1 || swept[0] != (store.SweptBlob{PlayerID: pc.PlayerID, VersionID: hosted}) {
		t.Fatalf("swept %+v, want only the hosted archive %s", swept, hosted)
	}
	if n := count(t, pool, `SELECT count(*) FROM blobs WHERE version_id = $1`, mine); n != 1 {
		t.Error("the record of an archive in the storage of the Player was deleted")
	}

	clock.Add(365 * 24 * time.Hour)
	swept, err = st.SweepBlobs(ctx, 24*time.Hour)
	if err != nil {
		t.Fatalf("SweepBlobs: %v", err)
	}
	if len(swept) != 0 {
		t.Errorf("a year later: swept %+v; an archive of the Player is never swept", swept)
	}
}

// Story 8.4: MarkStorageError marks the storage of the Player in error by
// the Service clock, only while the row still holds the sealed credential
// that was refused; a second mark keeps the first date; StorageConnection
// reads the error back; a new credential clears it. An unknown code is an
// error and marks nothing.
func TestMarkStorageError(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	t0 := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	clock := newTestClock(st, t0)
	pc := enroll(t, st, "", "PC")
	other := enroll(t, st, "", "Other")
	conn := store.StorageConnection{
		PlayerID: pc.PlayerID, Kind: protocol.StorageKindWebDAV,
		URL: "https://cloud.example/remote.php/dav/files/alice/", Username: "alice", PasswordSealed: []byte{1, 2, 3},
	}
	first, err := st.PutStorageConnection(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	if first.ErrorCode != "" || first.ErrorAt != nil {
		t.Errorf("a new connection is in error: %q, %v", first.ErrorCode, first.ErrorAt)
	}

	// A Player without a storage marks nothing.
	if marked, err := st.MarkStorageError(ctx, other.PlayerID, store.StorageErrorAuthFailed, []byte{1, 2, 3}); err != nil || marked {
		t.Errorf("Player without a storage: marked = %v, %v; want false", marked, err)
	}
	// A stale sealed value marks nothing.
	if marked, err := st.MarkStorageError(ctx, pc.PlayerID, store.StorageErrorAuthFailed, []byte{9, 9}); err != nil || marked {
		t.Errorf("stale credential: marked = %v, %v; want false", marked, err)
	}
	if got, err := st.StorageConnection(ctx, pc.PlayerID); err != nil || got.ErrorCode != "" || got.ErrorAt != nil {
		t.Errorf("after a stale refusal: %+v, %v; want no error", got, err)
	}
	// An unknown code is an error.
	if marked, err := st.MarkStorageError(ctx, pc.PlayerID, "storage_unreachable", []byte{1, 2, 3}); err == nil || marked {
		t.Errorf("unknown code: marked = %v, %v; want an error", marked, err)
	}
	if got, err := st.StorageConnection(ctx, pc.PlayerID); err != nil || got.ErrorCode != "" || got.ErrorAt != nil {
		t.Errorf("after an unknown code: %+v, %v; want no error", got, err)
	}

	t1 := clock.Add(time.Hour)
	if marked, err := st.MarkStorageError(ctx, pc.PlayerID, store.StorageErrorAuthFailed, []byte{1, 2, 3}); err != nil || !marked {
		t.Fatalf("matching credential: marked = %v, %v; want true", marked, err)
	}
	got, err := st.StorageConnection(ctx, pc.PlayerID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ErrorCode != store.StorageErrorAuthFailed || got.ErrorAt == nil || !got.ErrorAt.Equal(t1) || got.ErrorAt.Location() != time.UTC {
		t.Errorf("after the refusal: code %q at %v; want %q at %v in UTC", got.ErrorCode, got.ErrorAt, store.StorageErrorAuthFailed, t1)
	}
	if !got.UpdatedAt.Equal(t0) || !bytes.Equal(got.PasswordSealed, []byte{1, 2, 3}) {
		t.Errorf("the mark changed the credential: %+v", got)
	}

	clock.Add(time.Hour)
	if marked, err := st.MarkStorageError(ctx, pc.PlayerID, store.StorageErrorAuthFailed, []byte{1, 2, 3}); err != nil || !marked {
		t.Fatalf("second mark: marked = %v, %v; want true", marked, err)
	}
	if got, err := st.StorageConnection(ctx, pc.PlayerID); err != nil || got.ErrorCode != store.StorageErrorAuthFailed ||
		got.ErrorAt == nil || !got.ErrorAt.Equal(t1) {
		t.Errorf("after a second mark: %+v, %v; want the first date %v kept", got, err, t1)
	}
	if _, err := st.StorageConnection(ctx, other.PlayerID); !errors.Is(err, store.ErrStorageNotConnected) {
		t.Errorf("another Player: err = %v, want ErrStorageNotConnected", err)
	}

	// A new credential clears the error; the refusal of the old one,
	// reported late, no longer marks the row.
	renewed := conn
	renewed.PasswordSealed = []byte{4, 5, 6}
	put, err := st.PutStorageConnection(ctx, renewed)
	if err != nil {
		t.Fatal(err)
	}
	if put.ErrorCode != "" || put.ErrorAt != nil {
		t.Errorf("PutStorageConnection kept the error: %q, %v", put.ErrorCode, put.ErrorAt)
	}
	if marked, err := st.MarkStorageError(ctx, pc.PlayerID, store.StorageErrorAuthFailed, []byte{1, 2, 3}); err != nil || marked {
		t.Errorf("refusal of the old credential: marked = %v, %v; want false", marked, err)
	}
	if got, err := st.StorageConnection(ctx, pc.PlayerID); err != nil || got.ErrorCode != "" || got.ErrorAt != nil {
		t.Errorf("after a reconnection: %+v, %v; want no error", got, err)
	}

	// The same credential put again also clears the error.
	if marked, err := st.MarkStorageError(ctx, pc.PlayerID, store.StorageErrorAuthFailed, []byte{4, 5, 6}); err != nil || !marked {
		t.Fatalf("refusal of the new credential: marked = %v, %v", marked, err)
	}
	if put, err := st.PutStorageConnection(ctx, renewed); err != nil || put.ErrorCode != "" || put.ErrorAt != nil {
		t.Errorf("same credential put again: %+v, %v; want no error", put, err)
	}
}

// Story 8.4: StorageArchivesKept is true once an archive of the Player is
// kept in their storage; a hosted archive or an archive of another Player
// does not count.
func TestStorageArchivesKept(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	pc := enroll(t, st, "", "PC")
	other := enroll(t, st, "", "Other")

	if kept, err := st.StorageArchivesKept(ctx, pc.PlayerID); err != nil || kept {
		t.Fatalf("no archive: kept = %v, %v; want false", kept, err)
	}
	if _, err := st.RecordBlob(ctx, pc.PlayerID, store.BlobRecord{VersionID: vid("hosted"), CompressedBytes: 5, SizeBytes: 9, FileCount: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.RecordBlob(ctx, other.PlayerID, store.BlobRecord{
		VersionID: vid("theirs"), CompressedBytes: 5, SizeBytes: 9, FileCount: 1, Location: protocol.BlobLocationPlayer,
	}); err != nil {
		t.Fatal(err)
	}
	if kept, err := st.StorageArchivesKept(ctx, pc.PlayerID); err != nil || kept {
		t.Fatalf("hosted archive only: kept = %v, %v; want false", kept, err)
	}
	if _, err := st.RecordBlob(ctx, pc.PlayerID, store.BlobRecord{
		VersionID: vid("mine"), CompressedBytes: 7, SizeBytes: 11, FileCount: 2, Location: protocol.BlobLocationPlayer,
	}); err != nil {
		t.Fatal(err)
	}
	if kept, err := st.StorageArchivesKept(ctx, pc.PlayerID); err != nil || !kept {
		t.Errorf("archive in the storage of the Player: kept = %v, %v; want true", kept, err)
	}
	if kept, err := st.StorageArchivesKept(ctx, other.PlayerID); err != nil || !kept {
		t.Errorf("the other Player: kept = %v, %v; want true", kept, err)
	}
}
