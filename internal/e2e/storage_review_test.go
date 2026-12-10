package e2e

// Follow-up review of story 8.1 with the real Service and WebDAV test
// servers: the export of archives kept in the storage of the Player, the
// address of a storage that keeps archives, reads after a reconnection
// elsewhere, the removal of a Device, an existing file under a key, a
// storage that refuses to write, the licence, a Nextcloud login by another
// name than the user id. Synthetic save folders only; simulated monotonic
// clocks.

import (
	"bytes"
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/blobtargets/webdav"
	"github.com/roketag33/syncsave/internal/client/blobtargets/webdav/webdavtest"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// storeOf opens the WebDAV test server with its current password, as
// anyone with access to the storage would.
func storeOf(t *testing.T, wd *webdavtest.Server) *webdav.Store {
	t.Helper()
	s, err := webdav.New(webdav.Config{URL: wd.URL, Username: wd.User, Password: wd.Password, HTTPClient: wd.Client()})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// validArchive reports whether the storage holds the whole archive of id
// under its key.
func (e *storageEnv) validArchive(t *testing.T, id string) bool {
	t.Helper()
	raw, ok := e.wd.Files()[e.key(t, id)]
	if !ok {
		return false
	}
	_, err := version.VerifyArchive(bytes.NewReader(raw), id, 1<<30)
	return err == nil
}

// H1 (INV-15): the export writes a Head whose archive is kept in the
// storage of the Player (409 blob_in_player_storage), read there and
// verified, from a Device that did not know the storage yet; the export
// saves nothing into the state folder.
func TestE2EStorageExport(t *testing.T) {
	ctx := context.Background()
	e := newStorageEnv(t)
	e.connectA(t)
	_, versionA := e.changeA(t, "progress of game A, exported from the storage")

	out := filepath.Join(t.TempDir(), "export")
	res, err := e.b.ops.Export(ctx, out)
	if err != nil {
		t.Fatalf("export of B: %v", err)
	}
	var folder string
	for _, sv := range res.Saves {
		if sv.Key == switchKey(synthtest.TitleA) {
			if sv.VersionID != versionA {
				t.Errorf("exported Head of game A: %s, want %s", sv.VersionID, versionA)
			}
			folder = sv.Folder
		}
	}
	if folder == "" {
		t.Fatalf("game A not exported: %+v", res.Saves)
	}
	if id, _ := content(t, folder); id != versionA {
		t.Errorf("exported folder holds %s, want %s", id, versionA)
	}
	if s := storageOf(t, e.b); s != nil {
		t.Error("the export saved the storage into state.json of B")
	}
	// The Device that connected the storage exports it as well.
	if _, err := e.a.ops.Export(ctx, filepath.Join(t.TempDir(), "export-a")); err != nil {
		t.Errorf("export of A: %v", err)
	}
	e.checkNoSecret(t, e.wd.Password)
}

// H2: once an archive is kept in the storage of the Player, connecting
// another storage is refused (storage_change_unsupported) and keeps nothing;
// before that, a Device that keeps the former credential finds the
// archive in the new storage by asking the Service again.
func TestE2EStorageChangeOfAddress(t *testing.T) {
	ctx := context.Background()
	e := newStorageEnv(t)
	e.connectA(t)
	// B keeps the credential of the first storage.
	if st, err := e.b.ops.StorageStatus(ctx); err != nil || st.URL != e.wd.URL {
		t.Fatalf("storage of B: %+v, %v", st, err)
	}

	// No archive kept yet: A moves to a second storage.
	wd2 := webdavtest.New(t)
	if st, err := e.a.ops.ConnectStorage(ctx, daemon.StorageRequest{URL: wd2.URL, Username: wd2.User, Password: wd2.Password}); err != nil || st.URL != wd2.URL {
		t.Fatalf("A connects a second storage before any archive: %+v, %v", st, err)
	}
	_, versionA := e.changeA(t, "progress of game A in the second storage")
	if _, ok := wd2.Files()[e.key(t, versionA)]; !ok {
		t.Fatalf("no archive in the second storage: %v", keysOf(wd2.Files()))
	}

	// B reads with the credential of the first storage: not found there,
	// so it asks the Service again and reads the second storage.
	res, err := e.b.ops.Prepare(ctx, "eden")
	if err != nil {
		t.Fatal(err)
	}
	if it := itemA(t, res, "eden"); it.State != daemon.StateUpToDate || !it.Written || it.VersionID != versionA {
		t.Fatalf("prepare of B: %+v, want %s written", it, versionA)
	}
	if s := storageOf(t, e.b); s == nil || s.URL != wd2.URL || s.Password != wd2.Password {
		t.Error("B did not keep the credential of the second storage")
	}

	// An archive is kept now: the first storage is refused, nothing kept.
	_, err = e.a.ops.ConnectStorage(ctx, daemon.StorageRequest{URL: e.wd.URL, Username: e.wd.User, Password: e.wd.Password})
	if codeOf(err) != daemon.CodeStorageChangeUnsupported {
		t.Fatalf("A connects another storage with an archive kept: %v, want storage_change_unsupported", err)
	}
	if s := storageOf(t, e.a); s == nil || s.URL != wd2.URL {
		t.Errorf("state.json of A after the refusal: %+v", s)
	}
	var url string
	if err := e.svc.pool.QueryRow(ctx, `SELECT url FROM storage_connections WHERE player_id::text = $1`, e.player).Scan(&url); err != nil || url != wd2.URL {
		t.Errorf("storage at the Service after the refusal: %s, %v", url, err)
	}
	// A new app password of the same storage is still taken.
	fresh := "renewed-" + wd2.Password
	wd2.SetPassword(fresh)
	if st, err := e.a.ops.ReconnectStorage(ctx, daemon.StorageRequest{Password: fresh}); err != nil || st.State != daemon.StorageConnected {
		t.Errorf("reconnection with a new password: %+v, %v", st, err)
	}
	e.checkNoSecret(t, e.wd.Password, wd2.Password, fresh)
}

// M1 (E08-REQ-23): B only receives. The storage takes a new app password,
// A reconnects with it; B reads with the former one (401), asks the
// Service again and receives the Version without any command.
func TestE2EStorageReaderAfterReconnectElsewhere(t *testing.T) {
	ctx := context.Background()
	e := newStorageEnv(t)
	e.connectA(t)
	if st, err := e.b.ops.StorageStatus(ctx); err != nil || st.State != daemon.StorageConnected {
		t.Fatalf("storage of B: %+v, %v", st, err)
	}
	old := e.wd.Password
	fresh := "renewed-" + old
	e.wd.SetPassword(fresh)
	if _, err := e.a.ops.ReconnectStorage(ctx, daemon.StorageRequest{Password: fresh}); err != nil {
		t.Fatal(err)
	}
	_, versionA := e.changeA(t, "progress of game A after the new app password")

	res, err := e.b.ops.Prepare(ctx, "eden")
	if err != nil {
		t.Fatal(err)
	}
	if it := itemA(t, res, "eden"); it.State != daemon.StateUpToDate || !it.Written || it.VersionID != versionA {
		t.Fatalf("prepare of B: %+v, want %s written", it, versionA)
	}
	if s := storageOf(t, e.b); s == nil || s.Password != fresh || s.Error != "" {
		t.Errorf("B did not take the new app password from the Service: %v", s != nil && s.Password == fresh)
	}
	if st, err := e.b.ops.StorageStatus(ctx); err != nil || st.State != daemon.StorageConnected {
		t.Errorf("storage of B: %+v, %v", st, err)
	}
	e.checkNoSecret(t, old, fresh)
}

// M3: the removal of a Device tells to revoke the app password it holds
// when the Player has a storage of their own, and says nothing otherwise.
func TestE2EStorageRemoveDeviceNotice(t *testing.T) {
	ctx := context.Background()
	e := newStorageEnv(t)
	e.svc.enroll(t, e.player, "Old laptop")
	devices, err := e.a.ops.Devices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var old string
	for _, d := range devices.Devices {
		if d.Name == "Old laptop" {
			old = d.DeviceID
		}
	}
	if old == "" {
		t.Fatalf("no device Old laptop: %+v", devices)
	}
	res, err := e.a.ops.RemoveDevice(ctx, old)
	if err != nil || res.StorageNotice != "" {
		t.Errorf("removal without a storage: %+v, %v; want no notice", res, err)
	}

	e.connectA(t)
	res, err = e.a.ops.RemoveDevice(ctx, mustState(t, e.b).DeviceID)
	if err != nil || res.Device.State != protocol.DeviceStateRemoved || res.StorageNotice != daemon.RemovedDeviceStorageNotice {
		t.Errorf("removal with a storage: %+v, %v; want the notice", res, err)
	}
	if strings.Contains(res.StorageNotice, e.wd.Password) || strings.Contains(res.StorageNotice, e.wd.URL) {
		t.Error("the notice holds the password or the address")
	}
}

// M5 (INV-3): a file under the key of a Version that is not its archive
// is not committed: the Binding fails with storage_blob_invalid, the
// Version stays queued; once the file is gone, the next tick sends it.
func TestE2EStorageExistingInvalidBlob(t *testing.T) {
	ctx := context.Background()
	e := newStorageEnv(t)
	e.connectA(t)
	synthtest.SwitchSave(t, e.a.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "progress of game A behind a planted file"})
	versionA, _ := content(t, e.a.folderA("eden"))
	planted := storeOf(t, e.wd)
	if _, err := planted.Put(ctx, e.key(t, versionA), strings.NewReader("not the archive of this version")); err != nil {
		t.Fatal(err)
	}

	res, err := e.a.ops.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if it := itemA(t, res, "eden"); it.State != daemon.StateFailed || it.Cause != daemon.CauseStorageBlobInvalid {
		t.Fatalf("sync behind a planted file: %+v, want failed (storage_blob_invalid)", it)
	}
	if q := queue(t, e.a); len(q) != 1 || q[0].VersionID != versionA {
		t.Fatalf("queue of A: %+v, want %s", q, versionA)
	}
	if head := e.serviceHead(t); head != e.head {
		t.Errorf("Head at the Service: %s, want %s unchanged", head, e.head)
	}
	var rows int
	if err := e.svc.pool.QueryRow(ctx, `SELECT count(*) FROM blobs WHERE version_id = $1`, versionA).Scan(&rows); err != nil || rows != 0 {
		t.Errorf("%d blob rows for the Version behind a planted file (%v)", rows, err)
	}

	if err := planted.Delete(ctx, e.key(t, versionA)); err != nil {
		t.Fatal(err)
	}
	e.a.clock.advance(30 * time.Second)
	if err := e.a.ops.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if q := queue(t, e.a); len(q) != 0 {
		t.Errorf("queue of A after the tick: %+v", q)
	}
	if head := e.serviceHead(t); head != versionA {
		t.Errorf("Head at the Service after the tick: %s, want %s", head, versionA)
	}
	if !e.validArchive(t, versionA) {
		t.Error("the storage does not hold the archive of the Version after the tick")
	}
}

// L2: a storage that refuses to write by itself (507, quota full) fails
// the Binding with storage_refused; the archive is not sent again at each
// retry of 30 s, only after 15 minutes, and leaves once the storage takes
// writes again.
func TestE2EStorageRefusesWrites(t *testing.T) {
	ctx := context.Background()
	e := newStorageEnv(t)
	e.connectA(t)
	e.wd.RefuseWrites(http.StatusInsufficientStorage)

	it, versionA := e.changeA(t, "progress of game A with a full quota")
	if it.State != daemon.StateFailed || it.Cause != daemon.CauseStorageRefused {
		t.Fatalf("sync with a full quota: %+v, want failed (storage_refused)", it)
	}
	if st, err := e.a.ops.StorageStatus(ctx); err != nil || st.State != daemon.StorageError || st.Code != daemon.CodeStorageRefused {
		t.Errorf("storage of A: %+v, %v", st, err)
	}
	calls := e.wd.Requests("")
	for range 3 {
		e.a.clock.advance(30 * time.Second)
		if err := e.a.ops.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if n := e.wd.Requests(""); n != calls {
		t.Errorf("%d requests to the storage within 15 minutes of its refusal, want none", n-calls)
	}
	e.a.clock.advance(15 * time.Minute)
	if err := e.a.ops.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if e.wd.Requests("") == calls {
		t.Error("the archive was not sent again 15 minutes after the refusal")
	}
	if q := queue(t, e.a); len(q) != 1 || q[0].VersionID != versionA {
		t.Fatalf("queue of A: %+v", q)
	}

	e.wd.RefuseWrites(0)
	e.a.clock.advance(15 * time.Minute)
	if err := e.a.ops.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if q := queue(t, e.a); len(q) != 0 {
		t.Errorf("queue of A once the storage takes writes: %+v", q)
	}
	if head := e.serviceHead(t); head != versionA {
		t.Errorf("Head at the Service: %s, want %s", head, versionA)
	}
	if st, err := e.a.ops.StorageStatus(ctx); err != nil || st.State != daemon.StorageConnected {
		t.Errorf("storage of A after the write: %+v, %v", st, err)
	}
}

// L6, L4 (INV-3, INV-15): the licence refuses new Versions at the Service:
// the first try writes the archive to the storage and the commit is
// refused without recording it; the next tries only ask the commit, and
// write nothing to the storage again. Once the licence allows it, the
// archive already there is checked and committed.
func TestE2EStorageLicenceRefusal(t *testing.T) {
	ctx := context.Background()
	e := newStorageEnv(t)
	e.connectA(t)
	if _, err := e.svc.pool.Exec(ctx, `UPDATE players SET trial_started_at = now() - interval '15 days' WHERE id = $1`, e.player); err != nil {
		t.Fatal(err)
	}
	it, versionA := e.changeA(t, "progress of game A after the trial")
	if it.Cause != protocol.CodeLicenceTrialEnded {
		t.Fatalf("sync after the trial: %+v, want the cause licence_trial_ended", it)
	}
	var rows int
	if err := e.svc.pool.QueryRow(ctx, `SELECT count(*) FROM blobs WHERE version_id = $1`, versionA).Scan(&rows); err != nil || rows != 0 {
		t.Errorf("%d blob rows for a Version the licence refused (%v)", rows, err)
	}
	puts, moves := e.wd.Requests(http.MethodPut), e.wd.Requests("MOVE")
	if _, err := e.a.ops.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if e.wd.Requests(http.MethodPut) != puts || e.wd.Requests("MOVE") != moves {
		t.Error("the archive was written again to the storage while the licence refuses it")
	}
	if q := queue(t, e.a); len(q) != 1 || q[0].VersionID != versionA {
		t.Fatalf("queue of A: %+v", q)
	}

	// The end of the trial is recorded in licence_state: the trial starts
	// again as admin licence set --state trial --restart-trial does.
	if _, err := e.svc.pool.Exec(ctx, `UPDATE players SET licence_state = $2, trial_started_at = now() WHERE id = $1`, e.player, protocol.LicenceTrial); err != nil {
		t.Fatal(err)
	}
	if _, err := e.a.ops.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if q := queue(t, e.a); len(q) != 0 {
		t.Errorf("queue of A once the licence allows it: %+v", q)
	}
	if head := e.serviceHead(t); head != versionA {
		t.Errorf("Head at the Service: %s, want %s", head, versionA)
	}
	if e.location(t, versionA) != protocol.BlobLocationPlayer || !e.validArchive(t, versionA) {
		t.Error("the Version is not recorded in the storage of the Player")
	}
}

// L7, M4: a Nextcloud login started on A, never approved, no longer waits
// once A takes the storage another Device connected (on a refused upload,
// 409 player_storage_connected); the archive A then writes from a file
// opened again is whole.
func TestE2EStorageLoginSupersededByAdoption(t *testing.T) {
	ctx := context.Background()
	e := newStorageEnv(t)
	e.wd.LoginFlow(e.wd.User, e.wd.Password)
	if st, err := e.a.ops.ConnectStorage(ctx, daemon.StorageRequest{Nextcloud: e.wd.Origin}); err != nil || st.State != daemon.StorageWaitingLogin {
		t.Fatalf("start of the login on A: %+v, %v", st, err)
	}
	if _, err := e.b.ops.ConnectStorage(ctx, daemon.StorageRequest{URL: e.wd.URL, Username: e.wd.User, Password: e.wd.Password}); err != nil {
		t.Fatalf("connection from B: %v", err)
	}
	it, versionA := e.changeA(t, "progress of game A, sent after the storage was adopted")
	if it.State != daemon.StateUpToDate || it.Head != versionA {
		t.Fatalf("sync of A: %+v", it)
	}
	if !e.validArchive(t, versionA) {
		t.Error("the archive A wrote after the refused upload is not whole")
	}
	st, err := e.a.ops.StorageStatus(ctx)
	if err != nil || st.State != daemon.StorageConnected || st.URL != e.wd.URL || st.LoginURL != "" {
		t.Errorf("storage of A: %+v, %v; want connected, the login forgotten", st, err)
	}
}

// M2 (E08-REQ-04): a player who logs in to Nextcloud by another name than
// the id of the account gets the WebDAV folder of the id; the archives go
// there.
func TestE2EStorageNextcloudLoginName(t *testing.T) {
	ctx := context.Background()
	e := newStorageEnv(t)
	const loginName = "player@example.org"
	e.wd.AddLoginName(loginName)
	e.wd.LoginFlow(loginName, e.wd.Password)
	if _, err := e.a.ops.ConnectStorage(ctx, daemon.StorageRequest{Nextcloud: e.wd.Origin}); err != nil {
		t.Fatal(err)
	}
	e.wd.ApproveLogin()
	st, err := e.a.ops.StorageStatus(ctx)
	if err != nil || st.State != daemon.StorageConnected || st.URL != e.wd.URL || st.Username != loginName {
		t.Fatalf("approved login: %+v, %v; want the folder %s and the login name", st, err, e.wd.URL)
	}
	_, versionA := e.changeA(t, "progress of game A, by the login name")
	if !e.validArchive(t, versionA) || e.serviceHead(t) != versionA {
		t.Errorf("the Version did not go to the folder of the user id: %v", keysOf(e.wd.Files()))
	}
}
