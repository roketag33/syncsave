package api_test

// Story 8.3 with the real store (embedded Postgres) and a WebDAV test
// server: the Service deletes from the storage of the Player the archives
// of the Versions it pruned, one day after their rows, and never another
// file. The Service clock is simulated by moving the dates back in SQL.

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/blobtargets/webdav"
	"github.com/roketag33/syncsave/internal/client/blobtargets/webdav/webdavtest"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/blob/fsblob"
	"github.com/roketag33/syncsave/internal/server/store"
)

// playerPruneEnv is a Player whose storage is a WebDAV test server.
type playerPruneEnv struct {
	*env
	wd *webdavtest.Server
	// ps prunes with a guarded client that admits the test server on
	// loopback (tests only).
	ps   api.PlayerStorage
	logs *lockedBuffer
	log  *slog.Logger
	// place writes an archive in another storage than wd; nil means wd.
	place func(key string, data []byte)
}

func newPlayerPruneEnv(t *testing.T) *playerPruneEnv {
	t.Helper()
	sealer := testSealer(t)
	e, _ := newStorageEnv(t, 0, sealer)
	wd := webdavtest.New(t)
	decode[protocol.StorageInfo](t, e.send(http.MethodPut, "/v1/storage", e.token, webdavRequest(wd.URL, wd.User, wd.Password)), http.StatusOK)
	hc := webdav.NewGuardedHTTPClient(webdav.GuardOptions{
		AllowLoopback: true,
		TLSConfig:     wd.Client().Transport.(*http.Transport).TLSClientConfig,
	})
	logs := &lockedBuffer{}
	return &playerPruneEnv{
		env:  e,
		wd:   wd,
		ps:   api.PlayerStorage{Store: e.st, Sealer: sealer, HTTPClient: hc},
		logs: logs,
		log:  slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	}
}

// key is the blob key of Version id of the Player.
func (p *playerPruneEnv) key(id string) string {
	p.t.Helper()
	k, err := version.BlobKey(p.player, id)
	if err != nil {
		p.t.Fatal(err)
	}
	return k
}

// pushPlayer writes the archive of content into the storage of the Player,
// as a Device does, then commits it with token on base; the response is
// returned whatever its status.
func (p *playerPruneEnv) pushPlayer(token, content string, base *string) (string, response) {
	p.t.Helper()
	id, arc := archive(p.t, map[string]string{"save.bin": content})
	if p.place != nil {
		p.place(p.key(id), arc)
	} else {
		p.wd.Place(p.key(id), arc)
	}
	r := p.commit(token, protocol.CommitRequest{Key: testKey, VersionID: id, BaseVersionID: base,
		Blob: &protocol.CommitBlob{CompressedBytes: int64(len(arc)), SizeBytes: int64(len(content)), FileCount: 1}})
	return id, r
}

// chain commits n Versions, each on the previous one, from base.
func (p *playerPruneEnv) chain(prefix string, n int, base *string) []string {
	p.t.Helper()
	ids := make([]string, 0, n)
	for i := range n {
		id, r := p.pushPlayer(p.token, fmt.Sprintf("%s %d", prefix, i), base)
		decode[protocol.CommitResponse](p.t, r, http.StatusOK)
		ids = append(ids, id)
		base = &ids[len(ids)-1]
	}
	return ids
}

// age moves the reception (and Head) time of ids to at, one second apart.
func (p *playerPruneEnv) age(at time.Time, ids ...string) {
	p.t.Helper()
	for i, id := range ids {
		if _, err := p.pool.Exec(context.Background(),
			`UPDATE versions SET received_at = $1, last_head_at = $1 WHERE player_id = $2 AND version_id = $3`,
			at.Add(time.Duration(i)*time.Second), p.player, id); err != nil {
			p.t.Fatal(err)
		}
	}
}

// aDayLater moves every mark of pruning back by one day and one second, as
// if the Service clock had moved on.
func (p *playerPruneEnv) aDayLater() {
	p.t.Helper()
	if _, err := p.pool.Exec(context.Background(),
		`UPDATE blobs SET unreferenced_since = unreferenced_since - interval '24 hours 1 second' WHERE unreferenced_since IS NOT NULL`); err != nil {
		p.t.Fatal(err)
	}
}

// inStorage reports whether the storage holds the archive of id.
func (p *playerPruneEnv) inStorage(id string) bool {
	p.t.Helper()
	_, ok := p.wd.Files()[p.key(id)]
	return ok
}

// records counts the archive records of id.
func (p *playerPruneEnv) records(id string) int {
	p.t.Helper()
	return p.countRows(`SELECT count(*) FROM blobs WHERE player_id = $1 AND version_id = $2`, p.player, id)
}

// noSecret checks the log of the pruner was captured and holds no address,
// user name nor password of the storage.
func (p *playerPruneEnv) noSecret() {
	p.t.Helper()
	text := p.logs.String()
	if !strings.Contains(text, "player storage pruning pass done") {
		p.t.Errorf("no pass of the pruner in the log:\n%s", text)
	}
	for _, s := range []string{p.wd.Password, p.wd.User, p.wd.URL, p.wd.Origin, strings.TrimPrefix(p.wd.Origin, "https://")} {
		if strings.Contains(text, s) {
			p.t.Error("the log of the pruner holds a secret or an address of the storage")
		}
	}
}

// E08-REQ-27, E08-REQ-30, AD-20: 15 Versions kept in the storage of the
// Player, 31 days old. The first pass removes 5 rows and deletes nothing;
// the second, a day and a second later, deletes their 5 archives from the
// WebDAV and their records; the 10 latest stay, the Head among them, and
// so do a file the Service does not know and an archive of another
// Player. The log holds counts and no secret.
func TestPrunePlayerStorageDeletesPrunedArchives(t *testing.T) {
	p := newPlayerPruneEnv(t)
	ctx := context.Background()
	ids := p.chain("progress", 15, nil)
	p.age(time.Now().Add(-31*24*time.Hour), ids...)

	_, otherPlayer, _ := p.enroll("")
	otherKey, err := version.BlobKey(otherPlayer, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	foreign := "syncsave/" + p.player + "/notes.txt"
	p.wd.Place(otherKey, []byte("archive of another player"))
	p.wd.Place(foreign, []byte("a file of the player"))
	p.wd.Place("Documents/holiday.txt", []byte("not syncsave"))

	if err := api.Prune(ctx, p.st, p.blobs, nil); err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if err := api.PrunePlayerStorage(ctx, p.ps, p.log); err != nil {
		t.Fatalf("first pass: %v", err)
	}
	for i, id := range ids {
		wantRows := 1
		if i < 5 {
			wantRows = 0
		}
		if n := p.countRows(`SELECT count(*) FROM versions WHERE version_id = $1`, id); n != wantRows {
			t.Errorf("version %d: %d rows, want %d", i, n, wantRows)
		}
		if !p.inStorage(id) || p.records(id) != 1 {
			t.Errorf("version %d: archive deleted at the first pass (in storage %v, %d records)", i, p.inStorage(id), p.records(id))
		}
	}
	if p.wd.Requests(http.MethodDelete) != 0 {
		t.Errorf("the first pass sent %d DELETE", p.wd.Requests(http.MethodDelete))
	}

	p.aDayLater()
	if err := api.PrunePlayerStorage(ctx, p.ps, p.log); err != nil {
		t.Fatalf("second pass: %v", err)
	}
	for i, id := range ids {
		kept := i >= 5
		if p.inStorage(id) != kept {
			t.Errorf("version %d: in storage %v, want %v", i, p.inStorage(id), kept)
		}
		wantRecords := 0
		if kept {
			wantRecords = 1
		}
		if n := p.records(id); n != wantRecords {
			t.Errorf("version %d: %d records, want %d", i, n, wantRecords)
		}
	}
	head := p.saves(p.token).Saves[0].Head
	if head == nil || *head != ids[14] || !p.inStorage(*head) {
		t.Errorf("Head %v, want %s kept in the storage", head, ids[14])
	}
	files := p.wd.Files()
	for _, k := range []string{otherKey, foreign, "Documents/holiday.txt"} {
		if _, ok := files[k]; !ok {
			t.Errorf("%s was deleted", k)
		}
	}
	if n := p.wd.Requests(http.MethodDelete); n != 5 {
		t.Errorf("%d DELETE sent, want 5", n)
	}
	if text := p.logs.String(); !strings.Contains(text, `"player_archives_deleted":5`) || !strings.Contains(text, `"player_archives_failed":0`) {
		t.Errorf("log of the passes:\n%s", text)
	}

	// A third pass has nothing left to do.
	if err := api.PrunePlayerStorage(ctx, p.ps, p.log); err != nil {
		t.Fatalf("third pass: %v", err)
	}
	if n := p.wd.Requests(http.MethodDelete); n != 5 {
		t.Errorf("%d DELETE after a third pass, want 5", n)
	}
	p.noSecret()
}

// E08-REQ-28, INV-8: the Versions of an open Conflict and Versions of 29
// days beyond the 10 latest keep their archives; only the old Versions
// outside both go.
func TestPrunePlayerStorageKeepsConflictAndRecentVersions(t *testing.T) {
	p := newPlayerPruneEnv(t)
	ctx := context.Background()
	token2, _, _ := p.enroll(p.player)
	old := p.chain("old", 3, nil) // v1, v2, v3 (Head)
	incoming, r := p.pushPlayer(token2, "other device on v2", &old[1])
	problem(t, r, http.StatusConflict, protocol.CodeHeadChanged)
	recent := p.chain("recent", 2, &old[2]) // 29 days old, beyond the 10 latest
	latest := p.chain("latest", 10, &recent[1])

	now := time.Now()
	p.age(now.Add(-40*24*time.Hour), old[0], old[1], old[2], incoming)
	p.age(now.Add(-29*24*time.Hour), recent...)
	p.age(now.Add(-28*24*time.Hour), latest...)

	if err := api.Prune(ctx, p.st, p.blobs, nil); err != nil {
		t.Fatalf("Prune: %v", err)
	}
	p.aDayLater()
	if err := api.PrunePlayerStorage(ctx, p.ps, p.log); err != nil {
		t.Fatalf("pass: %v", err)
	}
	gone := []string{old[0], old[1]}
	all := append(append(append(append([]string{}, old...), incoming), recent...), latest...)
	for _, id := range all {
		want := !slices.Contains(gone, id)
		if p.inStorage(id) != want {
			t.Errorf("%s: in storage %v, want %v", id, p.inStorage(id), want)
		}
	}
	if n := p.countRows(`SELECT count(*) FROM conflicts WHERE status = 'open'`); n != 1 {
		t.Errorf("%d open conflicts, want 1", n)
	}
	p.noSecret()
}

// E08-REQ-29, INV-9: while the storage is down, the pass returns an error
// without panicking, logs storage_unavailable with the Version ids, and
// keeps every record; after the first failure, the other archives of the
// Player wait without a request. Once the storage is back, the next pass
// deletes them.
func TestPrunePlayerStorageRetriesWhenDown(t *testing.T) {
	p := newPlayerPruneEnv(t)
	ctx := context.Background()
	ids := p.chain("progress", 12, nil)
	p.age(time.Now().Add(-31*24*time.Hour), ids...)
	if err := api.Prune(ctx, p.st, p.blobs, nil); err != nil {
		t.Fatalf("Prune: %v", err)
	}
	p.aDayLater()

	p.wd.Down()
	before := p.wd.Requests(http.MethodDelete)
	err := api.PrunePlayerStorage(ctx, p.ps, p.log)
	if err == nil {
		t.Fatal("pass while the storage is down: no error")
	}
	if webdav.Code(err) != webdav.CodeUnavailable {
		t.Errorf("error code %q, want %s", webdav.Code(err), webdav.CodeUnavailable)
	}
	// One deletion was tried (the transport may send it twice on a reused
	// connection); the other archive of the Player waited.
	if n := p.wd.Requests(http.MethodDelete) - before; n < 1 || n > 2 {
		t.Errorf("%d DELETE while down, want one attempt", n)
	}
	for _, id := range ids[:2] {
		if p.records(id) != 1 || !p.inStorage(id) {
			t.Errorf("%s: record or archive gone while the storage was down", id)
		}
	}
	text := p.logs.String()
	if !strings.Contains(text, `"code":"storage_unavailable"`) || !strings.Contains(text, `"player_archives_failed":2`) {
		t.Errorf("log while down:\n%s", text)
	}
	for _, id := range ids[:2] {
		if !strings.Contains(text, id) {
			t.Errorf("the log does not name %s", id)
		}
	}

	p.wd.Up()
	if err := api.PrunePlayerStorage(ctx, p.ps, p.log); err != nil {
		t.Fatalf("pass once the storage is back: %v", err)
	}
	for i, id := range ids {
		kept := i >= 2
		if p.inStorage(id) != kept || (p.records(id) == 1) != kept {
			t.Errorf("version %d after the storage is back: in storage %v, %d records; kept %v", i, p.inStorage(id), p.records(id), kept)
		}
	}
	p.noSecret()
}

// E08-REQ-31: with the default guarded client, the storage of the tests,
// on loopback, is never reached: the records stay and the log says
// storage_address_forbidden.
func TestPrunePlayerStorageRefusesInternalAddress(t *testing.T) {
	p := newPlayerPruneEnv(t)
	ctx := context.Background()
	ids := p.chain("progress", 11, nil)
	p.age(time.Now().Add(-31*24*time.Hour), ids...)
	if err := api.Prune(ctx, p.st, p.blobs, nil); err != nil {
		t.Fatalf("Prune: %v", err)
	}
	p.aDayLater()
	strict := p.ps
	strict.HTTPClient = nil
	before := p.wd.Requests("")
	err := api.PrunePlayerStorage(ctx, strict, p.log)
	if webdav.Code(err) != webdav.CodeAddressForbidden {
		t.Errorf("pass towards loopback: %v, want %s", err, webdav.CodeAddressForbidden)
	}
	if n := p.wd.Requests(""); n != before {
		t.Errorf("the storage on loopback received %d requests", n-before)
	}
	if p.records(ids[0]) != 1 || !p.inStorage(ids[0]) {
		t.Error("the archive or its record went although the storage was refused")
	}
	if !strings.Contains(p.logs.String(), `"code":"storage_address_forbidden"`) {
		t.Errorf("log:\n%s", p.logs.String())
	}
	p.noSecret()
}

// loopbackResolver resolves every name to 127.0.0.1, where the WebDAV
// test server listens.
type loopbackResolver struct{}

func (loopbackResolver) LookupIPAddr(context.Context, string) ([]net.IPAddr, error) {
	return []net.IPAddr{{IP: net.IPv4(127, 0, 0, 1)}}, nil
}

// Follow-up review of story 8.3: the error of a transport may name the
// host of the storage (here a TLS certificate valid for other names than
// the host of its address). Neither the log of the pruner nor the error of
// the pass holds that host; the record and the archive stay.
func TestPrunePlayerStorageHidesHostOfTransportError(t *testing.T) {
	ctx := context.Background()
	sealer := testSealer(t)
	e, _ := newStorageEnv(t, 0, sealer)
	wd := webdavtest.New(t)
	const host = "secret-storage-host.example"
	u, err := url.Parse(wd.URL)
	if err != nil {
		t.Fatal(err)
	}
	storageURL := "https://" + host + ":" + u.Port() + u.Path
	decode[protocol.StorageInfo](t, e.send(http.MethodPut, "/v1/storage", e.token, webdavRequest(storageURL, wd.User, wd.Password)), http.StatusOK)
	hc := webdav.NewGuardedHTTPClient(webdav.GuardOptions{
		Resolver:      loopbackResolver{},
		AllowLoopback: true,
		TLSConfig:     wd.Client().Transport.(*http.Transport).TLSClientConfig,
	})
	logs := &lockedBuffer{}
	p := &playerPruneEnv{
		env:  e,
		wd:   wd,
		ps:   api.PlayerStorage{Store: e.st, Sealer: sealer, HTTPClient: hc},
		logs: logs,
		log:  slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	}
	ids := p.chain("progress", 11, nil)
	p.age(time.Now().Add(-31*24*time.Hour), ids...)
	if err := api.Prune(ctx, p.st, p.blobs, nil); err != nil {
		t.Fatalf("Prune: %v", err)
	}
	p.aDayLater()

	err = api.PrunePlayerStorage(ctx, p.ps, p.log)
	if err == nil {
		t.Fatal("pass towards a storage whose certificate names another host: no error")
	}
	if webdav.Code(err) != webdav.CodeUnavailable {
		t.Errorf("error code %q, want %s", webdav.Code(err), webdav.CodeUnavailable)
	}
	if strings.Contains(err.Error(), host) {
		t.Errorf("the error of the pass names the host of the storage: %v", err)
	}
	if text := logs.String(); strings.Contains(text, host) || !strings.Contains(text, `"code":"storage_unavailable"`) {
		t.Errorf("log of the pass (it must not name the host of the storage):\n%s", text)
	}
	if p.records(ids[0]) != 1 || !p.inStorage(ids[0]) {
		t.Error("the archive or its record went although the storage could not be reached")
	}
	if n := wd.Requests(http.MethodDelete); n != 0 {
		t.Errorf("%d DELETE reached the storage", n)
	}
	p.noSecret()
}

// prunedTwo commits 12 Versions in the storage of the Player, 31 days old,
// prunes their history and moves a day on: the archives of the 2 oldest
// are due for deletion. It returns the ids.
func (p *playerPruneEnv) prunedTwo() []string {
	p.t.Helper()
	ids := p.chain("progress", 12, nil)
	p.age(time.Now().Add(-31*24*time.Hour), ids...)
	if err := api.Prune(context.Background(), p.st, p.blobs, nil); err != nil {
		p.t.Fatalf("Prune: %v", err)
	}
	p.aDayLater()
	return ids
}

// storageErrorAt returns the error code and date the store keeps for the
// storage of the Player.
func (p *playerPruneEnv) storageErrorAt() (string, *time.Time) {
	p.t.Helper()
	conn, err := p.st.StorageConnection(context.Background(), p.player)
	if err != nil {
		p.t.Fatalf("StorageConnection: %v", err)
	}
	return conn.ErrorCode, conn.ErrorAt
}

// reconnect hands the storage of the Player over again with password.
func (p *playerPruneEnv) reconnect(password string) {
	p.t.Helper()
	decode[protocol.StorageInfo](p.t, p.send(http.MethodPut, "/v1/storage", p.token, webdavRequest(p.wd.URL, p.wd.User, password)), http.StatusOK)
}

// Story 8.4, E08-REQ-36: a pass where the storage refuses the credential
// the Service keeps (401) fails with storage_auth_failed, keeps every
// record and marks the storage of the Player in error, once; a second
// refused pass keeps the first date. Once the Player hands over the new
// password, the error is cleared and the next pass deletes the archives.
func TestPrunePlayerStorageMarksRefusedCredential(t *testing.T) {
	p := newPlayerPruneEnv(t)
	ctx := context.Background()
	ids := p.prunedTwo()
	oldPassword := p.wd.Password
	newPassword := storagePassword(t)
	p.wd.SetPassword(newPassword) // the kept credential now gets 401

	before := p.wd.Requests(http.MethodDelete)
	err := api.PrunePlayerStorage(ctx, p.ps, p.log)
	if err == nil {
		t.Fatal("pass with a refused credential: no error")
	}
	if webdav.Code(err) != webdav.CodeAuthFailed {
		t.Errorf("error code %q, want %s", webdav.Code(err), webdav.CodeAuthFailed)
	}
	// One deletion was tried; the other archive of the Player waited.
	if n := p.wd.Requests(http.MethodDelete) - before; n < 1 || n > 2 {
		t.Errorf("%d DELETE with a refused credential, want one attempt", n)
	}
	for _, id := range ids[:2] {
		if p.records(id) != 1 || !p.inStorage(id) {
			t.Errorf("%s: record or archive gone although the credential was refused", id)
		}
	}
	code, at := p.storageErrorAt()
	if code != store.StorageErrorAuthFailed || at == nil {
		t.Fatalf("storage error after the pass = %q, %v; want %s with a date", code, at, store.StorageErrorAuthFailed)
	}
	first := *at
	if text := p.logs.String(); !strings.Contains(text, `"code":"storage_auth_failed"`) || strings.Contains(text, "player storage error not recorded") {
		t.Errorf("log of the refused pass:\n%s", text)
	}

	// A second refused pass keeps the first date.
	if err := api.PrunePlayerStorage(ctx, p.ps, p.log); webdav.Code(err) != webdav.CodeAuthFailed {
		t.Errorf("second refused pass: %v, want %s", err, webdav.CodeAuthFailed)
	}
	if code, at := p.storageErrorAt(); code != store.StorageErrorAuthFailed || at == nil || !at.Equal(first) {
		t.Errorf("after a second refused pass: %q, %v; want %s at %v", code, at, store.StorageErrorAuthFailed, first)
	}

	// The new password clears the error; the next pass deletes.
	p.reconnect(newPassword)
	if code, at := p.storageErrorAt(); code != "" || at != nil {
		t.Errorf("after the new password: %q, %v; want no error", code, at)
	}
	if err := api.PrunePlayerStorage(ctx, p.ps, p.log); err != nil {
		t.Fatalf("pass with the new password: %v", err)
	}
	for i, id := range ids {
		kept := i >= 2
		if p.inStorage(id) != kept || (p.records(id) == 1) != kept {
			t.Errorf("version %d with the new password: in storage %v, %d records; kept %v", i, p.inStorage(id), p.records(id), kept)
		}
	}
	if code, _ := p.storageErrorAt(); code != "" {
		t.Errorf("a successful pass marked the storage: %q", code)
	}
	if strings.Contains(p.logs.String(), oldPassword) {
		t.Error("the log of the pruner holds the former password")
	}
	p.noSecret()
}

// reconnectingPruneStore is the real store whose sweep calls after before
// returning: a reconnection of the Player while the pass ran.
type reconnectingPruneStore struct {
	*store.Store
	after func()
}

func (s *reconnectingPruneStore) SweepPlayerBlobs(ctx context.Context, grace time.Duration, del func(context.Context, store.SweptBlob) error) (store.PlayerSweepStats, error) {
	stats, err := s.Store.SweepPlayerBlobs(ctx, grace, del)
	s.after()
	return stats, err
}

// Story 8.4: when the Player hands over a new credential while a pass met
// the refusal of the former one, the pass leaves the new credential alone:
// only the sealed credential the pass used is marked.
func TestPrunePlayerStorageLeavesReplacedCredential(t *testing.T) {
	p := newPlayerPruneEnv(t)
	ctx := context.Background()
	ids := p.prunedTwo()
	newPassword := storagePassword(t)
	p.wd.SetPassword(newPassword)

	racing := p.ps
	racing.Store = &reconnectingPruneStore{Store: p.st, after: func() { p.reconnect(newPassword) }}
	err := api.PrunePlayerStorage(ctx, racing, p.log)
	if webdav.Code(err) != webdav.CodeAuthFailed {
		t.Errorf("pass with the former credential: %v, want %s", err, webdav.CodeAuthFailed)
	}
	if code, at := p.storageErrorAt(); code != "" || at != nil {
		t.Errorf("the new credential is marked in error: %q, %v", code, at)
	}
	for _, id := range ids[:2] {
		if p.records(id) != 1 || !p.inStorage(id) {
			t.Errorf("%s: record or archive gone although the credential was refused", id)
		}
	}

	// The next pass uses the new credential and deletes.
	if err := api.PrunePlayerStorage(ctx, p.ps, p.log); err != nil {
		t.Fatalf("pass with the new credential: %v", err)
	}
	for _, id := range ids[:2] {
		if p.records(id) != 0 || p.inStorage(id) {
			t.Errorf("%s: kept after a pass with the new credential", id)
		}
	}
	if code, _ := p.storageErrorAt(); code != "" {
		t.Errorf("storage marked in error after a successful pass: %q", code)
	}
	p.noSecret()
}

// fakePlayerPruneStore signals each sweep of the storage of the Players.
type fakePlayerPruneStore struct {
	sweeps chan time.Duration
}

func (f *fakePlayerPruneStore) SweepPlayerBlobs(_ context.Context, grace time.Duration, _ func(context.Context, store.SweptBlob) error) (store.PlayerSweepStats, error) {
	f.sweeps <- grace
	return store.PlayerSweepStats{}, nil
}

func (f *fakePlayerPruneStore) StorageConnection(context.Context, string) (store.StorageConnection, error) {
	return store.StorageConnection{}, store.ErrStorageNotConnected
}

func (f *fakePlayerPruneStore) MarkStorageError(context.Context, string, string, []byte) (bool, error) {
	return false, nil
}

// RunPrunerWith sweeps the storage of the Players at every pass, with the
// grace of the hosted archives; PrunePlayerStorage needs a store and a
// sealer.
func TestRunPrunerWithSweepsPlayerStorage(t *testing.T) {
	blobs, err := fsblob.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	player := &fakePlayerPruneStore{sweeps: make(chan time.Duration, 1)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	sealer := testSealer(t)
	go func() {
		defer close(done)
		api.RunPrunerWith(ctx, &fakePruneStore{}, blobs, &api.PlayerStorage{Store: player, Sealer: sealer}, nil, time.Hour)
	}()
	select {
	case grace := <-player.sweeps:
		if grace != api.BlobGrace {
			t.Errorf("grace %v, want %v", grace, api.BlobGrace)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no sweep of the storage of the players at start")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("RunPrunerWith did not return when its context ended")
	}
	if err := api.PrunePlayerStorage(context.Background(), api.PlayerStorage{Store: player}, nil); err == nil {
		t.Error("PrunePlayerStorage without a sealer: expected an error")
	}
}
