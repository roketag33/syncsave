package api_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/credentials"
	"github.com/roketag33/syncsave/internal/server/store"
)

// testStorageURL is the normalised address of the storage of the tests.
const testStorageURL = "https://cloud.example/remote.php/dav/files/alice/"

// testSealer returns a Sealer with a random key.
func testSealer(t *testing.T) *credentials.Sealer {
	t.Helper()
	key := make([]byte, credentials.KeySize)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	s, err := credentials.NewSealer(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// storagePassword returns a distinctive application password, looked for
// in every output of the Service.
func storagePassword(t *testing.T) string {
	t.Helper()
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return "app-pw-" + hex.EncodeToString(b)
}

// newStorageEnv is an env whose API keeps the storage of the Players,
// sealed with sealer (nil: no key), and whose logs, at every level, go to
// the returned buffer.
func newStorageEnv(t *testing.T, maxBytes int64, sealer *credentials.Sealer, mods ...func(*api.Options)) (*env, *lockedBuffer) {
	t.Helper()
	e := newEnv(t, maxBytes)
	logs := &lockedBuffer{}
	opts := api.Options{
		Store: e.st, Blobs: e.blobs, MaxVersionBytes: maxBytes,
		Logger:  slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Storage: e.st, Sealer: sealer,
	}
	for _, mod := range mods {
		mod(&opts)
	}
	h, err := api.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	e.srv = srv
	return e, logs
}

func webdavRequest(url, username, password string) protocol.StorageConnectRequest {
	return protocol.StorageConnectRequest{Kind: protocol.StorageKindWebDAV, URL: url, Username: username, Password: password}
}

// connectStorage connects the storage of the tests for the Player of token.
func (e *env) connectStorage(token, password string) protocol.StorageInfo {
	e.t.Helper()
	return decode[protocol.StorageInfo](e.t, e.send(http.MethodPut, "/v1/storage", token, webdavRequest(testStorageURL, "alice", password)), http.StatusOK)
}

// playerVersionID is a well-formed Version id: the Service never reads an
// archive kept in the storage of the Player.
func playerVersionID(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// filesUnder lists the files under dir, none when it does not exist.
func filesUnder(t *testing.T, dir string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			files = append(files, p)
		}
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return files
}

// noPasswordInLogs checks that the logs were captured and hold none of the
// passwords (E08-REQ-10, INV-20).
func noPasswordInLogs(t *testing.T, logs *lockedBuffer, passwords ...string) {
	t.Helper()
	text := logs.String()
	if !strings.Contains(text, `"path":"/v1/`) {
		t.Error("no access log was captured")
	}
	for _, pw := range passwords {
		if strings.Contains(text, pw) {
			t.Error("the logs of the Service hold a storage password")
		}
	}
}

// E08-REQ-06, E08-REQ-08, E08-REQ-09, E08-REQ-11, INV-20: a Device hands
// over the credential; every Device of the Player gets it back, without
// cache; a Device of another account gets 404 storage_not_connected. The
// database holds the password sealed only; no answer but GET and no log
// holds it.
func TestAPIStorageConnectAndGet(t *testing.T) {
	e, logs := newStorageEnv(t, 0, testSealer(t))
	ctx := context.Background()
	pw := storagePassword(t)

	problem(t, e.do(http.MethodGet, "/v1/storage", e.token, nil), http.StatusNotFound, protocol.CodeStorageNotConnected)

	r := e.send(http.MethodPut, "/v1/storage", e.token, webdavRequest("https://cloud.example/remote.php/dav/files/alice", "alice", pw))
	noSecret(t, r, pw)
	info := decode[protocol.StorageInfo](t, r, http.StatusOK)
	if info.Kind != protocol.StorageKindWebDAV || info.URL != testStorageURL || info.Username != "alice" || info.ConnectedAt.IsZero() {
		t.Errorf("storage info = %+v, want the normalised address %s", info, testStorageURL)
	}

	get := e.do(http.MethodGet, "/v1/storage", e.token, nil)
	cred := decode[protocol.StorageCredential](t, get, http.StatusOK)
	want := protocol.StorageCredential{Kind: protocol.StorageKindWebDAV, URL: testStorageURL, Username: "alice", Password: pw}
	if cred != want {
		t.Errorf("credential = %+v, want %+v", cred, want)
	}
	if cc := get.header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}

	// A second Device of the Player gets it without any input.
	token2, _, _ := e.enroll(e.player)
	if c2 := decode[protocol.StorageCredential](t, e.do(http.MethodGet, "/v1/storage", token2, nil), http.StatusOK); c2 != want {
		t.Errorf("second Device: credential = %+v, want %+v", c2, want)
	}

	// A Device of another account does not.
	tokenB, _, _ := e.enroll("")
	rb := e.do(http.MethodGet, "/v1/storage", tokenB, nil)
	problem(t, rb, http.StatusNotFound, protocol.CodeStorageNotConnected)
	noSecret(t, rb, pw)

	// A new credential replaces the old one; the first connection stays.
	pw2 := storagePassword(t)
	r = e.send(http.MethodPut, "/v1/storage", token2, webdavRequest(testStorageURL, "alice", pw2))
	noSecret(t, r, pw, pw2)
	info2 := decode[protocol.StorageInfo](t, r, http.StatusOK)
	if !info2.ConnectedAt.Equal(info.ConnectedAt) {
		t.Errorf("connected_at = %v after a new credential, want %v", info2.ConnectedAt, info.ConnectedAt)
	}
	if c := decode[protocol.StorageCredential](t, e.do(http.MethodGet, "/v1/storage", e.token, nil), http.StatusOK); c.Password != pw2 {
		t.Error("GET does not give the new password")
	}

	// The database holds the password sealed only.
	var sealed []byte
	var url, username string
	if err := e.pool.QueryRow(ctx,
		`SELECT url, username, password_sealed FROM storage_connections WHERE player_id = $1`, e.player,
	).Scan(&url, &username, &sealed); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte(pw2)) || bytes.Contains(sealed, []byte(pw)) {
		t.Error("password_sealed holds the password in clear")
	}
	if len(sealed) != 12+len(pw2)+16 {
		t.Errorf("password_sealed is %d bytes, want nonce, ciphertext and tag (%d)", len(sealed), 12+len(pw2)+16)
	}
	if url != testStorageURL || username != "alice" {
		t.Errorf("stored url %q, username %q", url, username)
	}
	if n := e.countRows(`SELECT count(*) FROM storage_connections`); n != 1 {
		t.Errorf("%d storage rows, want 1", n)
	}
	noPasswordInLogs(t, logs, pw, pw2)
}

// E08-REQ-05: plain http is refused, towards a public host and, at the
// Service, towards a loopback address too; an address that is not a usable
// URL is refused; neither answer quotes the address. The address is kept
// with a single trailing slash.
func TestAPIStorageURLRules(t *testing.T) {
	e, logs := newStorageEnv(t, 0, testSealer(t))
	pw := storagePassword(t)
	put := func(url string) response {
		t.Helper()
		return e.send(http.MethodPut, "/v1/storage", e.token, webdavRequest(url, "alice", pw))
	}

	r := put("http://cloud.example/")
	p := problem(t, r, http.StatusUnprocessableEntity, protocol.CodeStorageURLInsecure)
	noSecret(t, r, pw)
	if strings.Contains(p.Detail, "cloud.example") {
		t.Errorf("detail %q quotes the address", p.Detail)
	}
	problem(t, e.do(http.MethodGet, "/v1/storage", e.token, nil), http.StatusNotFound, protocol.CodeStorageNotConnected)

	for _, bad := range []string{
		"ftp://cloud.example/",
		"https://alice:" + pw + "@cloud.example/",
		"https://cloud.example/dav/?user=alice",
		"https://cloud.example/dav/#top",
		"cloud.example/dav",
		"",
		"https://",
		"http://[::1",
		"https://cloud.example/" + strings.Repeat("a", 2100),
	} {
		r := put(bad)
		p := problem(t, r, http.StatusUnprocessableEntity, protocol.CodeStorageURLInvalid)
		noSecret(t, r, pw)
		if strings.Contains(p.Detail, "cloud.example") {
			t.Errorf("%q: detail %q quotes the address", bad, p.Detail)
		}
	}
	problem(t, e.do(http.MethodGet, "/v1/storage", e.token, nil), http.StatusNotFound, protocol.CodeStorageNotConnected)

	// Follow-up review of story 8.1 (L3): the Service keeps one storage for
	// every Device of the Player, where a loopback address would name
	// another computer: plain http is refused even towards a loopback
	// address.
	for _, loopback := range []string{
		"http://127.0.0.1:8080/dav/",
		"http://localhost:8080/remote.php/dav/files/alice",
		"http://[::1]:8080/dav",
		"HTTP://127.0.0.1/dav",
	} {
		r := put(loopback)
		problem(t, r, http.StatusUnprocessableEntity, protocol.CodeStorageURLInsecure)
		noSecret(t, r, pw)
	}
	problem(t, e.do(http.MethodGet, "/v1/storage", e.token, nil), http.StatusNotFound, protocol.CodeStorageNotConnected)

	for raw, want := range map[string]string{
		"HTTPS://cloud.example":           "https://cloud.example/",
		"  https://cloud.example/dav//  ": "https://cloud.example/dav/",
		"https://127.0.0.1:8443/dav":      "https://127.0.0.1:8443/dav/",
	} {
		info := decode[protocol.StorageInfo](t, put(raw), http.StatusOK)
		if info.URL != want {
			t.Errorf("%q: stored as %q, want %q", raw, info.URL, want)
		}
		cred := decode[protocol.StorageCredential](t, e.do(http.MethodGet, "/v1/storage", e.token, nil), http.StatusOK)
		if cred.URL != want {
			t.Errorf("%q: GET gives %q, want %q", raw, cred.URL, want)
		}
	}
	noPasswordInLogs(t, logs, pw)
}

// E08-REQ-06: only the webdav kind; a user name of 1 to 256 characters
// without a control character and a password of 1 to 1024 characters
// (characters, not bytes); a malformed or oversized body. Nothing is kept
// on a refusal.
func TestAPIStorageRefusesInvalidRequests(t *testing.T) {
	e, logs := newStorageEnv(t, 0, testSealer(t))
	pw := storagePassword(t)
	for name, req := range map[string]protocol.StorageConnectRequest{
		"no kind":           {URL: testStorageURL, Username: "alice", Password: pw},
		"other kind":        {Kind: "gdrive", URL: testStorageURL, Username: "alice", Password: pw},
		"kind in capitals":  {Kind: "WebDAV", URL: testStorageURL, Username: "alice", Password: pw},
		"no username":       {Kind: protocol.StorageKindWebDAV, URL: testStorageURL, Username: "", Password: pw},
		"long username":     {Kind: protocol.StorageKindWebDAV, URL: testStorageURL, Username: strings.Repeat("u", 257), Password: pw},
		"NUL in username":   {Kind: protocol.StorageKindWebDAV, URL: testStorageURL, Username: "alice\x00", Password: pw},
		"line in username":  {Kind: protocol.StorageKindWebDAV, URL: testStorageURL, Username: "alice\r\nbob", Password: pw},
		"no password":       {Kind: protocol.StorageKindWebDAV, URL: testStorageURL, Username: "alice", Password: ""},
		"long password":     {Kind: protocol.StorageKindWebDAV, URL: testStorageURL, Username: "alice", Password: strings.Repeat("p", 1025)},
		"long password (é)": {Kind: protocol.StorageKindWebDAV, URL: testStorageURL, Username: "alice", Password: strings.Repeat("é", 1025)},
	} {
		r := e.send(http.MethodPut, "/v1/storage", e.token, req)
		if r.status != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400; body %s", name, r.status, r.body)
			continue
		}
		problem(t, r, http.StatusBadRequest, protocol.CodeInvalidRequest)
		noSecret(t, r, pw)
	}
	problem(t, e.do(http.MethodGet, "/v1/storage", e.token, nil), http.StatusNotFound, protocol.CodeStorageNotConnected)

	problem(t, e.do(http.MethodPut, "/v1/storage", e.token, strings.NewReader("{")), http.StatusBadRequest, protocol.CodeInvalidRequest)
	problem(t, e.do(http.MethodPut, "/v1/storage", e.token, strings.NewReader(`{"kind":"webdav"} {}`)), http.StatusBadRequest, protocol.CodeInvalidRequest)
	huge := `{"kind":"webdav","password":"` + strings.Repeat("p", 70<<10) + `"}`
	problem(t, e.do(http.MethodPut, "/v1/storage", e.token, strings.NewReader(huge)), http.StatusRequestEntityTooLarge, protocol.CodeRequestTooLarge)
	if n := e.countRows(`SELECT count(*) FROM storage_connections`); n != 0 {
		t.Errorf("%d storage rows after refusals, want 0", n)
	}

	// The limits count characters: 256 and 1024 two-byte characters pass.
	ok := webdavRequest(testStorageURL, strings.Repeat("é", 256), strings.Repeat("é", 1024))
	decode[protocol.StorageInfo](t, e.send(http.MethodPut, "/v1/storage", e.token, ok), http.StatusOK)
	cred := decode[protocol.StorageCredential](t, e.do(http.MethodGet, "/v1/storage", e.token, nil), http.StatusOK)
	if cred.Username != ok.Username || cred.Password != ok.Password {
		t.Error("the credential at the limits does not come back as sent")
	}

	// Device authentication, like every /v1 route; GET and PUT only.
	problem(t, e.send(http.MethodPut, "/v1/storage", "", webdavRequest(testStorageURL, "alice", pw)), http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)
	problem(t, e.do(http.MethodGet, "/v1/storage", "", nil), http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)
	r := e.do(http.MethodPost, "/v1/storage", e.token, nil)
	problem(t, r, http.StatusMethodNotAllowed, protocol.CodeMethodNotAllowed)
	if r.header.Get("Allow") != "GET, PUT" {
		t.Errorf("Allow = %q, want GET, PUT", r.header.Get("Allow"))
	}
	noPasswordInLogs(t, logs, pw)
}

// E08-REQ-07: without a sealing key, or without a storage store, GET and
// PUT /v1/storage answer 503 storage_encryption_unavailable and nothing is
// kept; the rest of /v1 works, hosted archives included.
func TestAPIStorageWithoutKey(t *testing.T) {
	e, logs := newStorageEnv(t, 0, nil)
	pw := storagePassword(t)
	r := e.send(http.MethodPut, "/v1/storage", e.token, webdavRequest(testStorageURL, "alice", pw))
	problem(t, r, http.StatusServiceUnavailable, protocol.CodeStorageEncryptionUnavailable)
	noSecret(t, r, pw)
	problem(t, e.do(http.MethodGet, "/v1/storage", e.token, nil), http.StatusServiceUnavailable, protocol.CodeStorageEncryptionUnavailable)
	if n := e.countRows(`SELECT count(*) FROM storage_connections`); n != 0 {
		t.Errorf("%d storage rows without a key, want 0", n)
	}
	e.saves(e.token)
	id := e.pushVersion(e.token, "hosted without a key", nil)
	if d := e.download(e.token, id); d.status != http.StatusOK {
		t.Errorf("hosted archive without a key: status %d", d.status)
	}
	noPasswordInLogs(t, logs, pw)

	// The API of the earlier stories: no storage store, no key.
	plain := newEnv(t, 0)
	problem(t, plain.do(http.MethodGet, "/v1/storage", plain.token, nil), http.StatusServiceUnavailable, protocol.CodeStorageEncryptionUnavailable)
	problem(t, plain.send(http.MethodPut, "/v1/storage", plain.token, webdavRequest(testStorageURL, "alice", pw)), http.StatusServiceUnavailable, protocol.CodeStorageEncryptionUnavailable)
	plain.saves(plain.token)
	// A declared blob changes nothing there: the archive must be uploaded.
	problem(t, plain.commit(plain.token, protocol.CommitRequest{
		Key: testKey, VersionID: playerVersionID("nowhere"),
		Blob: &protocol.CommitBlob{CompressedBytes: 10, SizeBytes: 10, FileCount: 1},
	}), http.StatusUnprocessableEntity, protocol.CodeBlobMissing)
}

// A sealed password that the key of the Service no longer opens (the key
// changed) answers 503 storage_encryption_unavailable; the log tells it
// without any content.
func TestAPIStorageKeyChanged(t *testing.T) {
	e, _ := newStorageEnv(t, 0, testSealer(t))
	pw := storagePassword(t)
	e.connectStorage(e.token, pw)

	logs := &lockedBuffer{}
	h, err := api.New(api.Options{
		Store: e.st, Blobs: e.blobs, Storage: e.st, Sealer: testSealer(t),
		Logger: slog.New(slog.NewJSONHandler(logs, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	r := serveFrom(t, h, http.MethodGet, "/v1/storage", e.token, "192.0.2.1:1234", "", nil)
	problem(t, r, http.StatusServiceUnavailable, protocol.CodeStorageEncryptionUnavailable)
	noSecret(t, r, pw)
	if !strings.Contains(logs.String(), "storage credential cannot be unsealed") {
		t.Errorf("the failure is not logged: %s", logs.String())
	}
	noPasswordInLogs(t, logs, pw)

	// The Player still keeps their archives in their own storage.
	id := playerVersionID("after the key changed")
	req := httptest.NewRequest(http.MethodPut, "/v1/blobs/"+id, strings.NewReader("archive"))
	req.Header.Set("Authorization", "Bearer "+e.token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	problem(t, response{status: rec.Code, header: rec.Header(), body: rec.Body.Bytes()}, http.StatusConflict, protocol.CodePlayerStorageConnected)
}

// E08-REQ-13, E08-REQ-17, E08-REQ-18, E08-REQ-25: once the Player has a
// storage, the Service takes no archive (409 player_storage_connected,
// nothing under the blob root); a commit declares the archive written to
// the storage of the Player; GET of its archive answers 409
// blob_in_player_storage; the history tells where each archive is; a
// Version hosted before the connection stays served.
func TestAPIPlayerStorageTakesNoArchive(t *testing.T) {
	e, logs := newStorageEnv(t, 0, testSealer(t))
	ctx := context.Background()
	pw := storagePassword(t)

	hostedID, hostedArc := e.upload(e.token, "hosted progress")
	first := decode[protocol.CommitResponse](t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: hostedID}), http.StatusOK)
	e.connectStorage(e.token, pw)

	const content = "progress kept by the player"
	newID, newArc := archive(t, map[string]string{"save.bin": content})
	problem(t, e.putBlob(e.token, newID, newArc), http.StatusConflict, protocol.CodePlayerStorageConnected)
	e.nothingWritten(newID)
	token2, _, _ := e.enroll(e.player)
	problem(t, e.putBlob(token2, newID, newArc), http.StatusConflict, protocol.CodePlayerStorageConnected)
	e.nothingWritten(newID)
	// Even an archive the Service already holds is refused: the Player
	// uploads nothing any more.
	problem(t, e.putBlob(e.token, hostedID, hostedArc), http.StatusConflict, protocol.CodePlayerStorageConnected)
	if files := filesUnder(t, filepath.Join(e.blobRoot, "syncsave", e.player)); len(files) != 1 {
		t.Errorf("files of the Player under the blob root: %v, want only the hosted archive", files)
	}

	// The hosted Version is still served.
	if d := e.download(e.token, hostedID); d.status != http.StatusOK || !bytes.Equal(d.body, hostedArc) {
		t.Errorf("hosted archive: status %d, %d bytes; want 200 and the %d bytes uploaded", d.status, len(d.body), len(hostedArc))
	}

	declared := &protocol.CommitBlob{CompressedBytes: int64(len(newArc)), SizeBytes: int64(len(content)), FileCount: 1}
	commitNew := protocol.CommitRequest{Key: testKey, VersionID: newID, BaseVersionID: &hostedID, Blob: declared}
	res := decode[protocol.CommitResponse](t, e.commit(e.token, commitNew), http.StatusOK)
	if res.Head != newID || res.SaveID != first.SaveID {
		t.Fatalf("commit with a declared archive = %+v, want head %s in save %s", res, newID, first.SaveID)
	}
	if again := decode[protocol.CommitResponse](t, e.commit(e.token, commitNew), http.StatusOK); !reflect.DeepEqual(again, res) {
		t.Errorf("repeated commit = %+v, want %+v", again, res)
	}
	rec, err := e.st.Blob(ctx, e.player, newID)
	if err != nil || rec.Location != protocol.BlobLocationPlayer || rec.CompressedBytes != int64(len(newArc)) || rec.SizeBytes != int64(len(content)) || rec.FileCount != 1 {
		t.Errorf("blob record = %+v, %v; want the declared figures in the storage of the Player", rec, err)
	}

	for _, token := range []string{e.token, token2} {
		problem(t, e.download(token, newID).response, http.StatusConflict, protocol.CodeBlobInPlayerStorage)
	}
	if _, err := os.Stat(e.blobPath(e.player, newID)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the archive of the Player is under the blob root: %v", err)
	}
	if temps, err := e.blobs.TempFiles(); err != nil || len(temps) != 0 {
		t.Errorf("temporary files left: %v, %v", temps, err)
	}

	history := decode[protocol.HistoryResponse](t, e.do(http.MethodGet, "/v1/saves/"+res.SaveID+"/versions", e.token, nil), http.StatusOK)
	want := map[string]string{hostedID: protocol.BlobLocationService, newID: protocol.BlobLocationPlayer}
	if len(history.Versions) != len(want) {
		t.Fatalf("history = %+v, want %d Versions", history.Versions, len(want))
	}
	for _, v := range history.Versions {
		if v.BlobLocation != want[v.VersionID] {
			t.Errorf("history: blob_location of %s = %q, want %q", v.VersionID, v.BlobLocation, want[v.VersionID])
		}
	}

	// Restoring the hosted Version declares a blob too: its record stays
	// at the Service and it is still served (E08-REQ-25).
	restore := protocol.CommitRequest{Key: testKey, VersionID: hostedID, BaseVersionID: &newID,
		Blob: &protocol.CommitBlob{CompressedBytes: int64(len(hostedArc)), SizeBytes: int64(len("hosted progress")), FileCount: 1}}
	if restored := decode[protocol.CommitResponse](t, e.commit(token2, restore), http.StatusOK); restored.Head != hostedID {
		t.Errorf("restore = %+v, want head %s", restored, hostedID)
	}
	if rec, err := e.st.Blob(ctx, e.player, hostedID); err != nil || rec.Location != protocol.BlobLocationService {
		t.Errorf("hosted record after the restore = %+v, %v", rec, err)
	}
	if d := e.download(token2, hostedID); d.status != http.StatusOK || !bytes.Equal(d.body, hostedArc) {
		t.Errorf("hosted archive after the restore: status %d", d.status)
	}
	if files := filesUnder(t, filepath.Join(e.blobRoot, "syncsave", e.player)); len(files) != 1 {
		t.Errorf("files of the Player under the blob root: %v, want only the hosted archive", files)
	}
	noPasswordInLogs(t, logs, pw)
}

// E08-REQ-19, INV-4: two Devices commit on the same base with archives in
// the storage of the Player: two Versions and an open Conflict, by the
// unchanged Store.Commit (AD-06); both sides are reported "player".
func TestAPIPlayerStorageConflict(t *testing.T) {
	e, logs := newStorageEnv(t, 0, testSealer(t))
	pw := storagePassword(t)
	e.connectStorage(e.token, pw)
	deck, _, _ := e.enroll(e.player)
	declared := &protocol.CommitBlob{CompressedBytes: 120, SizeBytes: 300, FileCount: 2}
	v1, fromPC, fromDeck := playerVersionID("v1"), playerVersionID("from the pc"), playerVersionID("from the deck")

	base := decode[protocol.CommitResponse](t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: v1, Blob: declared}), http.StatusOK)
	decode[protocol.CommitResponse](t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: fromPC, BaseVersionID: &v1, Blob: declared}), http.StatusOK)
	p := problem(t, e.commit(deck, protocol.CommitRequest{Key: testKey, VersionID: fromDeck, BaseVersionID: &v1, Blob: declared}), http.StatusConflict, protocol.CodeHeadChanged)
	if p.Head == nil || *p.Head != fromPC || p.SaveID != base.SaveID || p.ConflictID == "" {
		t.Fatalf("409 problem = %+v", p)
	}
	if len(p.ConflictVersions) != 2 || p.ConflictVersions[0] != fromPC || p.ConflictVersions[1] != fromDeck {
		t.Errorf("conflict versions = %v, want [%s %s]", p.ConflictVersions, fromPC, fromDeck)
	}

	saves := e.saves(e.token)
	if len(saves.Saves) != 1 || len(saves.Saves[0].OpenConflicts) != 1 || len(saves.Saves[0].OpenConflicts[0].Versions) != 2 {
		t.Fatalf("saves = %+v, want one open Conflict of two Versions", saves)
	}
	for _, v := range saves.Saves[0].OpenConflicts[0].Versions {
		if v.BlobLocation != protocol.BlobLocationPlayer {
			t.Errorf("conflict: blob_location of %s = %q, want player", v.VersionID, v.BlobLocation)
		}
	}
	history := decode[protocol.HistoryResponse](t, e.do(http.MethodGet, "/v1/saves/"+base.SaveID+"/versions", deck, nil), http.StatusOK)
	if len(history.Versions) != 3 {
		t.Fatalf("history = %+v, want 3 Versions", history.Versions)
	}
	for _, v := range history.Versions {
		if v.BlobLocation != protocol.BlobLocationPlayer {
			t.Errorf("history: blob_location of %s = %q, want player", v.VersionID, v.BlobLocation)
		}
	}
	if files := filesUnder(t, filepath.Join(e.blobRoot, "syncsave", e.player)); len(files) != 0 {
		t.Errorf("files of the Player under the blob root: %v, want none", files)
	}
	noPasswordInLogs(t, logs, pw)
}

// E08-REQ-17: the declared figures are checked before anything is
// recorded (400 invalid_request, 413 version_too_large); a Player without
// a storage keeps the hosted behaviour, the declared blob ignored.
func TestAPIPlayerStorageBlobSizes(t *testing.T) {
	const limit = 4096
	e, _ := newStorageEnv(t, limit, testSealer(t))
	ctx := context.Background()
	e.connectStorage(e.token, storagePassword(t))

	for name, c := range map[string]struct {
		blob   protocol.CommitBlob
		status int
		code   string
	}{
		"no compressed bytes":       {protocol.CommitBlob{CompressedBytes: 0, SizeBytes: 10, FileCount: 1}, http.StatusBadRequest, protocol.CodeInvalidRequest},
		"negative compressed bytes": {protocol.CommitBlob{CompressedBytes: -1, SizeBytes: 10, FileCount: 1}, http.StatusBadRequest, protocol.CodeInvalidRequest},
		"negative size":             {protocol.CommitBlob{CompressedBytes: 10, SizeBytes: -1, FileCount: 1}, http.StatusBadRequest, protocol.CodeInvalidRequest},
		"no file":                   {protocol.CommitBlob{CompressedBytes: 10, SizeBytes: 10, FileCount: 0}, http.StatusBadRequest, protocol.CodeInvalidRequest},
		"negative file count":       {protocol.CommitBlob{CompressedBytes: 10, SizeBytes: 10, FileCount: -3}, http.StatusBadRequest, protocol.CodeInvalidRequest},
		"archive above the limit":   {protocol.CommitBlob{CompressedBytes: limit + 1, SizeBytes: 10, FileCount: 1}, http.StatusRequestEntityTooLarge, protocol.CodeVersionTooLarge},
		"files above the limit":     {protocol.CommitBlob{CompressedBytes: 10, SizeBytes: limit + 1, FileCount: 1}, http.StatusRequestEntityTooLarge, protocol.CodeVersionTooLarge},
	} {
		id := playerVersionID(name)
		blob := c.blob
		r := e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: id, Blob: &blob})
		if r.status != c.status {
			t.Errorf("%s: status %d, want %d; body %s", name, r.status, c.status, r.body)
			continue
		}
		problem(t, r, c.status, c.code)
		if n := e.countRows(`SELECT count(*) FROM blobs WHERE version_id = $1`, id); n != 0 {
			t.Errorf("%s: %d blob rows, want 0", name, n)
		}
		if n := e.countRows(`SELECT count(*) FROM versions WHERE version_id = $1`, id); n != 0 {
			t.Errorf("%s: %d version rows, want 0", name, n)
		}
	}
	if n := e.countRows(`SELECT count(*) FROM saves WHERE player_id = $1`, e.player); n != 0 {
		t.Errorf("%d saves after refusals, want 0", n)
	}

	// At the limit, and a single empty file: accepted.
	atLimit, empty := playerVersionID("at the limit"), playerVersionID("one empty file")
	decode[protocol.CommitResponse](t, e.commit(e.token, protocol.CommitRequest{
		Key: testKey, VersionID: atLimit, Blob: &protocol.CommitBlob{CompressedBytes: limit, SizeBytes: limit, FileCount: 1},
	}), http.StatusOK)
	decode[protocol.CommitResponse](t, e.commit(e.token, protocol.CommitRequest{
		Key: testKey, VersionID: empty, BaseVersionID: &atLimit, Blob: &protocol.CommitBlob{CompressedBytes: 1, SizeBytes: 0, FileCount: 1},
	}), http.StatusOK)
	// No declared blob and no archive: blob_missing, as before.
	problem(t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: playerVersionID("undeclared"), BaseVersionID: &empty}),
		http.StatusUnprocessableEntity, protocol.CodeBlobMissing)

	// A Player without a storage: the declared blob is ignored.
	tokenB, playerB, _ := e.enroll("")
	problem(t, e.commit(tokenB, protocol.CommitRequest{
		Key: testKey, VersionID: playerVersionID("declared by b"), Blob: &protocol.CommitBlob{CompressedBytes: 10, SizeBytes: 10, FileCount: 1},
	}), http.StatusUnprocessableEntity, protocol.CodeBlobMissing)
	idB, arcB := archive(t, map[string]string{"save.bin": "b"})
	decode[protocol.BlobInfo](t, e.putBlob(tokenB, idB, arcB), http.StatusCreated)
	decode[protocol.CommitResponse](t, e.commit(tokenB, protocol.CommitRequest{
		Key: testKey, VersionID: idB, Blob: &protocol.CommitBlob{CompressedBytes: limit * 10, SizeBytes: -1, FileCount: 0},
	}), http.StatusOK)
	rec, err := e.st.Blob(ctx, playerB, idB)
	if err != nil || rec.Location != protocol.BlobLocationService || rec.CompressedBytes != int64(len(arcB)) {
		t.Errorf("hosted record of B = %+v, %v; want the uploaded archive at the Service", rec, err)
	}
	if d := e.download(tokenB, idB); d.status != http.StatusOK || !bytes.Equal(d.body, arcB) {
		t.Errorf("hosted archive of B: status %d", d.status)
	}
}

// Follow-up review of story 8.1 (H2): before any archive is kept in the
// storage of the Player, its address may change; once a commit declared
// one, another address or user name answers 409 storage_change_unsupported
// and changes nothing, while a new password is still taken.
func TestAPIStorageChangeUnsupported(t *testing.T) {
	e, logs := newStorageEnv(t, 0, testSealer(t))
	pw := storagePassword(t)
	const otherURL = "https://other.example/remote.php/dav/files/alice/"

	// An archive hosted at the Service is not in the storage of the Player.
	e.pushVersion(e.token, "hosted before the storage", nil)

	// No archive kept in the storage yet: the address and the user name
	// change freely, and back.
	decode[protocol.StorageInfo](t, e.send(http.MethodPut, "/v1/storage", e.token, webdavRequest(otherURL, "alice", pw)), http.StatusOK)
	decode[protocol.StorageInfo](t, e.send(http.MethodPut, "/v1/storage", e.token, webdavRequest(testStorageURL, "bob", pw)), http.StatusOK)
	e.connectStorage(e.token, pw)

	key := testKey
	key.TitleID = "0400000000AB2000"
	id := playerVersionID("kept in the storage of the player")
	decode[protocol.CommitResponse](t, e.commit(e.token, protocol.CommitRequest{
		Key: key, VersionID: id, Blob: &protocol.CommitBlob{CompressedBytes: 10, SizeBytes: 10, FileCount: 1},
	}), http.StatusOK)

	deck, _, _ := e.enroll(e.player)
	for name, req := range map[string]protocol.StorageConnectRequest{
		"another address":   webdavRequest(otherURL, "alice", pw),
		"another user name": webdavRequest(testStorageURL, "bob", pw),
	} {
		for _, token := range []string{e.token, deck} {
			r := e.send(http.MethodPut, "/v1/storage", token, req)
			problem(t, r, http.StatusConflict, protocol.CodeStorageChangeUnsupported)
			noSecret(t, r, pw)
		}
		cred := decode[protocol.StorageCredential](t, e.do(http.MethodGet, "/v1/storage", deck, nil), http.StatusOK)
		if cred.URL != testStorageURL || cred.Username != "alice" || cred.Password != pw {
			t.Errorf("%s: credential after the refusal = %s %s, want the storage unchanged", name, cred.URL, cred.Username)
		}
	}

	// The password alone may change, from any Device of the Player.
	pw2 := storagePassword(t)
	decode[protocol.StorageInfo](t, e.send(http.MethodPut, "/v1/storage", deck, webdavRequest(testStorageURL, "alice", pw2)), http.StatusOK)
	if cred := decode[protocol.StorageCredential](t, e.do(http.MethodGet, "/v1/storage", e.token, nil), http.StatusOK); cred.Password != pw2 {
		t.Error("GET does not give the new password")
	}
	// Another Player keeps their own freedom.
	tokenB, _, _ := e.enroll("")
	decode[protocol.StorageInfo](t, e.send(http.MethodPut, "/v1/storage", tokenB, webdavRequest(otherURL, "carol", pw)), http.StatusOK)
	decode[protocol.StorageInfo](t, e.send(http.MethodPut, "/v1/storage", tokenB, webdavRequest(testStorageURL, "carol", pw)), http.StatusOK)
	noPasswordInLogs(t, logs, pw, pw2)
}

// Follow-up review of story 8.1 (L5): the sealed password is bound to the
// address and the user name of its row as well as to the Player: a row
// whose address or user name changed behind the Service no longer opens.
func TestAPIStorageSealBoundToRow(t *testing.T) {
	e, _ := newStorageEnv(t, 0, testSealer(t))
	ctx := context.Background()
	pw := storagePassword(t)
	e.connectStorage(e.token, pw)
	decode[protocol.StorageCredential](t, e.do(http.MethodGet, "/v1/storage", e.token, nil), http.StatusOK)

	for _, change := range []string{
		`UPDATE storage_connections SET url = 'https://evil.example/dav/' WHERE player_id = $1`,
		`UPDATE storage_connections SET url = $2, username = 'mallory' WHERE player_id = $1`,
	} {
		args := []any{e.player}
		if strings.Contains(change, "$2") {
			args = append(args, testStorageURL)
		}
		if _, err := e.pool.Exec(ctx, change, args...); err != nil {
			t.Fatal(err)
		}
		r := e.do(http.MethodGet, "/v1/storage", e.token, nil)
		problem(t, r, http.StatusServiceUnavailable, protocol.CodeStorageEncryptionUnavailable)
		noSecret(t, r, pw)
	}
	// The sealed value of a Player copied to another Player does not open.
	tokenB, playerB, _ := e.enroll("")
	e.connectStorage(tokenB, storagePassword(t))
	if _, err := e.pool.Exec(ctx, `
		UPDATE storage_connections SET password_sealed = (SELECT password_sealed FROM storage_connections WHERE player_id = $1),
		       url = $3, username = 'alice'
		WHERE player_id = $2`, e.player, playerB, testStorageURL); err != nil {
		t.Fatal(err)
	}
	problem(t, e.do(http.MethodGet, "/v1/storage", tokenB, nil), http.StatusServiceUnavailable, protocol.CodeStorageEncryptionUnavailable)
}

// Follow-up review of story 8.1 (L4): a commit the licence refuses records
// no archive of the storage of the Player (403 with the code of the
// licence, no blob row); a Version the Save keeps is still restored.
func TestAPIPlayerStorageLicenceRefusedRecordsNothing(t *testing.T) {
	e, _ := newStorageEnv(t, 0, testSealer(t))
	ctx := context.Background()
	e.connectStorage(e.token, storagePassword(t))
	declared := &protocol.CommitBlob{CompressedBytes: 10, SizeBytes: 10, FileCount: 1}
	v1, v2 := playerVersionID("before the trial ended"), playerVersionID("after the trial ended")
	decode[protocol.CommitResponse](t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: v1, Blob: declared}), http.StatusOK)

	if _, err := e.pool.Exec(ctx, `UPDATE players SET trial_started_at = now() - interval '15 days' WHERE id = $1`, e.player); err != nil {
		t.Fatal(err)
	}
	problem(t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: v2, BaseVersionID: &v1, Blob: declared}),
		http.StatusForbidden, protocol.CodeLicenceTrialEnded)
	if n := e.countRows(`SELECT count(*) FROM blobs WHERE version_id = $1`, v2); n != 0 {
		t.Errorf("%d blob rows for the refused Version, want 0", n)
	}
	if n := e.countRows(`SELECT count(*) FROM versions WHERE version_id = $1`, v2); n != 0 {
		t.Errorf("%d version rows for the refused Version, want 0", n)
	}
	// The kept Version is restored as before (INV-15).
	if res := decode[protocol.CommitResponse](t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: v1, BaseVersionID: &v1, Blob: declared}), http.StatusOK); res.Head != v1 {
		t.Errorf("restore of the kept Version = %+v, want head %s", res, v1)
	}
}

// refusal posts a storage refusal naming digest.
func (e *env) refusal(token, digest string) response {
	e.t.Helper()
	return e.send(http.MethodPost, "/v1/storage/refusal", token, protocol.StorageRefusalRequest{CredentialDigest: digest})
}

// storageError returns the error the store keeps for the storage of player.
func (e *env) storageError(player string) (string, bool) {
	e.t.Helper()
	conn, err := e.st.StorageConnection(context.Background(), player)
	if err != nil {
		e.t.Fatalf("StorageConnection: %v", err)
	}
	return conn.ErrorCode, conn.ErrorAt != nil
}

// Story 8.4, E08-REQ-36: a Device reports that the storage refused the
// credential named by its digest; only the credential the Service keeps
// now is marked in error, and the answer is 204 either way. A digest of an
// old password, reported after a reconnection, marks nothing. A new
// credential clears the error. The logs hold no password.
func TestAPIStorageRefusal(t *testing.T) {
	e, logs := newStorageEnv(t, 0, testSealer(t))
	pw, pw2 := storagePassword(t), storagePassword(t)
	oldDigest := protocol.StorageCredentialDigest(protocol.StorageKindWebDAV, testStorageURL, "alice", pw)
	newDigest := protocol.StorageCredentialDigest(protocol.StorageKindWebDAV, testStorageURL, "alice", pw2)

	// Without a storage: 404 storage_not_connected.
	problem(t, e.refusal(e.token, oldDigest), http.StatusNotFound, protocol.CodeStorageNotConnected)

	e.connectStorage(e.token, pw)
	e.connectStorage(e.token, pw2)

	// The digest of the old password, reported late: 204, nothing marked.
	r := e.refusal(e.token, oldDigest)
	if r.status != http.StatusNoContent || len(r.body) != 0 {
		t.Fatalf("stale digest: status %d, body %s; want 204 without a body", r.status, r.body)
	}
	if code, at := e.storageError(e.player); code != "" || at {
		t.Errorf("stale digest marked the storage: %q, %v", code, at)
	}
	// A digest of another address or user name: 204, nothing marked.
	for _, other := range []string{
		protocol.StorageCredentialDigest(protocol.StorageKindWebDAV, "https://other.example/dav/", "alice", pw2),
		protocol.StorageCredentialDigest(protocol.StorageKindWebDAV, testStorageURL, "bob", pw2),
	} {
		if r := e.refusal(e.token, other); r.status != http.StatusNoContent {
			t.Errorf("digest of another storage: status %d, want 204; body %s", r.status, r.body)
		}
	}
	if code, at := e.storageError(e.player); code != "" || at {
		t.Errorf("a digest of another storage marked the storage: %q, %v", code, at)
	}

	// The digest of the kept credential, from another Device of the
	// Player: 204 and the storage is in error.
	deck, _, _ := e.enroll(e.player)
	r = e.refusal(deck, newDigest)
	if r.status != http.StatusNoContent || len(r.body) != 0 {
		t.Fatalf("matching digest: status %d, body %s; want 204 without a body", r.status, r.body)
	}
	if cc := r.header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}
	if code, at := e.storageError(e.player); code != "storage_auth_failed" || !at {
		t.Errorf("after a matching digest: error %q, dated %v; want storage_auth_failed with a date", code, at)
	}
	// Reported again: still 204, still in error.
	if r := e.refusal(e.token, newDigest); r.status != http.StatusNoContent {
		t.Errorf("repeated refusal: status %d, want 204", r.status)
	}

	// A Device of another account, without a storage: 404, and the storage
	// of the first Player is not touched by its digest.
	tokenB, playerB, _ := e.enroll("")
	problem(t, e.refusal(tokenB, newDigest), http.StatusNotFound, protocol.CodeStorageNotConnected)
	e.connectStorage(tokenB, pw2)
	if r := e.refusal(tokenB, oldDigest); r.status != http.StatusNoContent {
		t.Errorf("other Player, stale digest: status %d, want 204", r.status)
	}
	if code, _ := e.storageError(playerB); code != "" {
		t.Errorf("the storage of the other Player is in error: %q", code)
	}

	// A new credential clears the error.
	pw3 := storagePassword(t)
	e.connectStorage(e.token, pw3)
	if code, at := e.storageError(e.player); code != "" || at {
		t.Errorf("after a new credential: error %q, dated %v; want none", code, at)
	}
	// The digest of the credential just replaced no longer marks it.
	if r := e.refusal(e.token, newDigest); r.status != http.StatusNoContent {
		t.Errorf("digest of the replaced credential: status %d, want 204", r.status)
	}
	if code, at := e.storageError(e.player); code != "" || at {
		t.Errorf("the replaced credential marked the new one: %q, %v", code, at)
	}
	noPasswordInLogs(t, logs, pw, pw2, pw3)
}

// Story 8.4: a credential_digest that is not a lowercase hexadecimal
// SHA-256, or a malformed body, answers 400 invalid_request and marks
// nothing; the route takes a Device token and POST only.
func TestAPIStorageRefusalInvalid(t *testing.T) {
	e, logs := newStorageEnv(t, 0, testSealer(t))
	pw := storagePassword(t)
	e.connectStorage(e.token, pw)
	digest := protocol.StorageCredentialDigest(protocol.StorageKindWebDAV, testStorageURL, "alice", pw)

	for name, bad := range map[string]string{
		"empty":      "",
		"short":      digest[:63],
		"long":       digest + "0",
		"upper case": strings.ToUpper(digest),
		"not hex":    "g" + digest[1:],
		"prefixed":   "sha256:" + digest[7:],
	} {
		r := e.refusal(e.token, bad)
		if r.status != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400; body %s", name, r.status, r.body)
			continue
		}
		problem(t, r, http.StatusBadRequest, protocol.CodeInvalidRequest)
	}
	problem(t, e.do(http.MethodPost, "/v1/storage/refusal", e.token, strings.NewReader("{")), http.StatusBadRequest, protocol.CodeInvalidRequest)
	problem(t, e.do(http.MethodPost, "/v1/storage/refusal", e.token, strings.NewReader(`{"credential_digest":"`+digest+`"} {}`)), http.StatusBadRequest, protocol.CodeInvalidRequest)
	if code, at := e.storageError(e.player); code != "" || at {
		t.Errorf("an invalid refusal marked the storage: %q, %v", code, at)
	}

	problem(t, e.refusal("", digest), http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)
	if code, _ := e.storageError(e.player); code != "" {
		t.Errorf("an unauthenticated refusal marked the storage: %q", code)
	}
	problem(t, e.do(http.MethodGet, "/v1/storage/refusal", e.token, nil), http.StatusMethodNotAllowed, protocol.CodeMethodNotAllowed)
	noPasswordInLogs(t, logs, pw)
}

// Story 8.4: without a sealing key, or without a storage store, POST
// /v1/storage/refusal answers 503 storage_encryption_unavailable.
func TestAPIStorageRefusalWithoutKey(t *testing.T) {
	digest := protocol.StorageCredentialDigest(protocol.StorageKindWebDAV, testStorageURL, "alice", "pw")
	e, _ := newStorageEnv(t, 0, nil)
	problem(t, e.refusal(e.token, digest), http.StatusServiceUnavailable, protocol.CodeStorageEncryptionUnavailable)

	plain := newEnv(t, 0)
	problem(t, plain.refusal(plain.token, digest), http.StatusServiceUnavailable, protocol.CodeStorageEncryptionUnavailable)
}

// Story 8.4, E08-REQ-40: a commit whose blob names another storage address
// or user name than the one the Service keeps answers 409 storage_changed
// and records nothing (no blob row, no Version). A blob naming the kept
// storage, its address in any form ValidateStorageURL normalises to the
// kept one, or naming none (an older Daemon), is committed as before.
func TestAPICommitStorageChanged(t *testing.T) {
	e, logs := newStorageEnv(t, 0, testSealer(t))
	ctx := context.Background()
	pw := storagePassword(t)
	e.connectStorage(e.token, pw)

	refused := map[string]protocol.CommitBlob{
		"another address":      {StorageURL: "https://other.example/remote.php/dav/files/alice/", StorageUsername: "alice"},
		"another address only": {StorageURL: "https://other.example/remote.php/dav/files/alice/"},
		"another path":         {StorageURL: "https://cloud.example/remote.php/dav/files/bob/", StorageUsername: "alice"},
		"another user name":    {StorageURL: testStorageURL, StorageUsername: "bob"},
		"another user only":    {StorageUsername: "bob"},
	}
	for name, blob := range refused {
		blob.CompressedBytes, blob.SizeBytes, blob.FileCount = 10, 10, 1
		id := playerVersionID("refused: " + name)
		r := e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: id, Blob: &blob})
		if r.status != http.StatusConflict {
			t.Errorf("%s: status %d, want 409; body %s", name, r.status, r.body)
			continue
		}
		problem(t, r, http.StatusConflict, protocol.CodeStorageChanged)
		noSecret(t, r, pw)
		if n := e.countRows(`SELECT count(*) FROM blobs WHERE version_id = $1`, id); n != 0 {
			t.Errorf("%s: %d blob rows, want 0", name, n)
		}
		if n := e.countRows(`SELECT count(*) FROM versions WHERE version_id = $1`, id); n != 0 {
			t.Errorf("%s: %d version rows, want 0", name, n)
		}
	}
	if n := e.countRows(`SELECT count(*) FROM saves WHERE player_id = $1`, e.player); n != 0 {
		t.Errorf("%d saves after refusals, want 0", n)
	}

	// The kept storage, its address without the trailing slash.
	v1 := playerVersionID("kept storage, short address")
	decode[protocol.CommitResponse](t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: v1, Blob: &protocol.CommitBlob{
		CompressedBytes: 10, SizeBytes: 10, FileCount: 1,
		StorageURL: "https://cloud.example/remote.php/dav/files/alice", StorageUsername: "alice",
	}}), http.StatusOK)
	if rec, err := e.st.Blob(ctx, e.player, v1); err != nil || rec.Location != protocol.BlobLocationPlayer {
		t.Errorf("blob record of %s = %+v, %v; want it in the storage of the Player", v1, rec, err)
	}
	// The kept storage, its exact address, from another Device.
	deck, _, _ := e.enroll(e.player)
	v2 := playerVersionID("kept storage, exact address")
	decode[protocol.CommitResponse](t, e.commit(deck, protocol.CommitRequest{Key: testKey, VersionID: v2, BaseVersionID: &v1, Blob: &protocol.CommitBlob{
		CompressedBytes: 10, SizeBytes: 10, FileCount: 1, StorageURL: testStorageURL, StorageUsername: "alice",
	}}), http.StatusOK)
	// The address alone, in capitals of scheme.
	v3 := playerVersionID("kept storage, address only")
	decode[protocol.CommitResponse](t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: v3, BaseVersionID: &v2, Blob: &protocol.CommitBlob{
		CompressedBytes: 10, SizeBytes: 10, FileCount: 1, StorageURL: "HTTPS://cloud.example/remote.php/dav/files/alice/",
	}}), http.StatusOK)
	// An older Daemon names no storage.
	v4 := playerVersionID("older daemon")
	res := decode[protocol.CommitResponse](t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: v4, BaseVersionID: &v3, Blob: &protocol.CommitBlob{
		CompressedBytes: 10, SizeBytes: 10, FileCount: 1,
	}}), http.StatusOK)
	if res.Head != v4 {
		t.Errorf("commit without storage fields = %+v, want head %s", res, v4)
	}
	for _, id := range []string{v1, v2, v3, v4} {
		if n := e.countRows(`SELECT count(*) FROM versions WHERE version_id = $1`, id); n != 1 {
			t.Errorf("%s: %d version rows, want 1", id, n)
		}
	}

	// A Player without a storage: the storage fields change nothing, the
	// archive must be uploaded as before.
	tokenB, _, _ := e.enroll("")
	problem(t, e.commit(tokenB, protocol.CommitRequest{Key: testKey, VersionID: playerVersionID("b names a storage"), Blob: &protocol.CommitBlob{
		CompressedBytes: 10, SizeBytes: 10, FileCount: 1, StorageURL: testStorageURL, StorageUsername: "alice",
	}}), http.StatusUnprocessableEntity, protocol.CodeBlobMissing)
	noPasswordInLogs(t, logs, pw)
}

// changingStore changes the storage of the Player just before an archive
// is recorded: the change made on the web account space between the check
// of a commit and the record of its archive (follow-up review of story
// 8.4).
type changingStore struct {
	*store.Store
	t      *testing.T
	player string
	url    string
}

func (c changingStore) RecordBlob(ctx context.Context, playerID string, b store.BlobRecord) (bool, error) {
	if _, err := c.Store.PutStorageConnection(ctx, store.StorageConnection{
		PlayerID: c.player, Kind: protocol.StorageKindWebDAV, URL: c.url, Username: "alice", PasswordSealed: []byte("sealed"),
	}); err != nil {
		c.t.Errorf("change of storage: %v", err)
	}
	return c.Store.RecordBlob(ctx, playerID, b)
}

// Follow-up review of story 8.4, INV-8: a storage replaced between the
// check of a commit and the record of its archive refuses the commit with
// 409 storage_changed and records nothing: the archive is not declared in
// a storage the other Devices no longer read.
func TestAPICommitStorageChangedWhileRecording(t *testing.T) {
	e, _ := newStorageEnv(t, 0, testSealer(t))
	e.connectStorage(e.token, storagePassword(t))
	const moved = "https://moved.example/remote.php/dav/files/alice/"
	h, err := api.New(api.Options{
		Store:   changingStore{Store: e.st, t: t, player: e.player, url: moved},
		Blobs:   e.blobs,
		Storage: e.st, Sealer: testSealer(t),
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	e.srv = srv

	id := playerVersionID("written to the former storage")
	r := e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: id, Blob: &protocol.CommitBlob{
		CompressedBytes: 10, SizeBytes: 10, FileCount: 1, StorageURL: testStorageURL, StorageUsername: "alice",
	}})
	problem(t, r, http.StatusConflict, protocol.CodeStorageChanged)
	if n := e.countRows(`SELECT count(*) FROM blobs WHERE version_id = $1`, id); n != 0 {
		t.Errorf("%d blob rows, want 0", n)
	}
	if n := e.countRows(`SELECT count(*) FROM versions WHERE version_id = $1`, id); n != 0 {
		t.Errorf("%d version rows, want 0", n)
	}
}
