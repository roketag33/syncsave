package api_test

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/klauspost/compress/zstd"

	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/blob/fsblob"
	"github.com/roketag33/syncsave/internal/server/pgtest"
	"github.com/roketag33/syncsave/internal/server/store"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

var (
	codePattern = regexp.MustCompile(`^[a-z]+(_[a-z]+)*$`)
	testKey     = protocol.SaveKey{System: "switch", TitleID: "0400000000AB1000", FormatFamily: "switch-save-fs", Slot: "account"}
)

type env struct {
	t        *testing.T
	srv      *httptest.Server
	st       *store.Store
	pool     *pgxpool.Pool
	blobs    *fsblob.Store
	blobRoot string
	token    string
	player   string
	device   string
}

func newEnv(t *testing.T, maxBytes int64) *env {
	t.Helper()
	ctx := context.Background()
	dbURL := pgtest.NewDatabase(t)
	st, err := store.Open(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	root := t.TempDir()
	blobs, err := fsblob.New(root)
	if err != nil {
		t.Fatal(err)
	}
	h, err := api.New(api.Options{Store: st, Blobs: blobs, MaxVersionBytes: maxBytes})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	e := &env{t: t, srv: srv, st: st, pool: pool, blobs: blobs, blobRoot: root}
	e.token, e.player, e.device = e.enroll("")
	return e
}

// enroll creates a Device (and a Player when player is empty).
func (e *env) enroll(player string) (token, playerID, deviceID string) {
	e.t.Helper()
	token, digest := api.NewDeviceToken()
	d, err := e.st.EnrollDevice(context.Background(), store.NewDevice{PlayerID: player, Name: "PC", TokenSHA256: digest[:]})
	if err != nil {
		e.t.Fatal(err)
	}
	return token, d.PlayerID, d.ID
}

type response struct {
	status int
	header http.Header
	body   []byte
}

func (e *env) do(method, path, token string, body io.Reader) response {
	e.t.Helper()
	req, err := http.NewRequest(method, e.srv.URL+path, body)
	if err != nil {
		e.t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := e.srv.Client().Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		e.t.Fatal(err)
	}
	return response{status: resp.StatusCode, header: resp.Header, body: b}
}

func (e *env) putBlob(token, id string, archive []byte) response {
	e.t.Helper()
	return e.do(http.MethodPut, "/v1/blobs/"+id, token, bytes.NewReader(archive))
}

func (e *env) commit(token string, req protocol.CommitRequest) response {
	e.t.Helper()
	b, err := json.Marshal(req)
	if err != nil {
		e.t.Fatal(err)
	}
	return e.do(http.MethodPost, "/v1/commits", token, bytes.NewReader(b))
}

// problem checks an RFC 9457 answer and returns it.
func problem(t *testing.T, r response, status int, code string) protocol.Problem {
	t.Helper()
	if r.status != status {
		t.Fatalf("status %d, want %d; body %s", r.status, status, r.body)
	}
	if ct := r.header.Get("Content-Type"); ct != protocol.MediaTypeProblem {
		t.Errorf("Content-Type %q, want %q", ct, protocol.MediaTypeProblem)
	}
	var p protocol.Problem
	if err := json.Unmarshal(r.body, &p); err != nil {
		t.Fatalf("problem body %s: %v", r.body, err)
	}
	if p.Code != code || p.Status != status || p.Type != "about:blank" || p.Title == "" || !codePattern.MatchString(p.Code) {
		t.Errorf("problem = %+v, want code %s and status %d", p, code, status)
	}
	return p
}

func decode[T any](t *testing.T, r response, status int) T {
	t.Helper()
	if r.status != status {
		t.Fatalf("status %d, want %d; body %s", r.status, status, r.body)
	}
	var v T
	if err := json.Unmarshal(r.body, &v); err != nil {
		t.Fatalf("body %s: %v", r.body, err)
	}
	return v
}

// archive builds a real Version from files.
func archive(t *testing.T, files map[string]string) (string, []byte) {
	t.Helper()
	dir := t.TempDir()
	for rel, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m, err := version.Build(dir, []string{"**"})
	if err != nil {
		t.Fatal(err)
	}
	id, err := m.ID()
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := version.WriteArchive(&buf, dir, m); err != nil {
		t.Fatal(err)
	}
	return id, buf.Bytes()
}

// craft writes an archive that bypasses the client scope, as a hostile or
// broken client could.
func craft(t *testing.T, files map[string]string) (string, []byte) {
	t.Helper()
	m := version.Manifest{Format: version.Format}
	for p, c := range files {
		sum := sha256.Sum256([]byte(c))
		m.Files = append(m.Files, version.File{Path: p, Size: int64(len(c)), SHA256: hex.EncodeToString(sum[:])})
	}
	canonical, err := m.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	return craftRaw(t, canonical, files)
}

// craftRaw writes an archive whose manifest member holds canonical as it
// is, for a manifest that Canonical refuses to write.
func craftRaw(t *testing.T, canonical []byte, files map[string]string) (string, []byte) {
	t.Helper()
	var buf bytes.Buffer
	zw, _ := zstd.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	write := func(name string, content []byte) {
		if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: name, Size: int64(len(content)), Mode: 0o644, ModTime: time.Unix(0, 0)}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	write(version.ManifestName, canonical)
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths) // byte order, the order of the manifest
	for _, p := range paths {
		write(version.FilesPrefix+p, []byte(files[p]))
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(canonical)
	return "sha256:" + hex.EncodeToString(sum[:]), buf.Bytes()
}

func (e *env) blobPath(player, id string) string {
	key, err := version.BlobKey(player, id)
	if err != nil {
		e.t.Fatal(err)
	}
	return filepath.Join(e.blobRoot, filepath.FromSlash(key))
}

// nothingWritten checks that no archive, temporary file or blob row exists.
func (e *env) nothingWritten(id string) {
	e.t.Helper()
	if _, err := os.Stat(e.blobPath(e.player, id)); !errors.Is(err, os.ErrNotExist) {
		e.t.Errorf("archive file exists: %v", err)
	}
	if temps, err := e.blobs.TempFiles(); err != nil || len(temps) != 0 {
		e.t.Errorf("temporary files left: %v, %v", temps, err)
	}
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM blobs WHERE version_id = $1`, id).Scan(&n); err != nil || n != 0 {
		e.t.Errorf("%d blob rows for %s (%v), want 0", n, id, err)
	}
}

func ptr[T any](v T) *T { return &v }

// E02-REQ-16: a missing, malformed or unknown token is refused.
func TestAPIUnknownTokenIs401(t *testing.T) {
	e := newEnv(t, 0)
	unknown, _ := api.NewDeviceToken()
	for name, header := range map[string]string{
		"missing":   "",
		"malformed": "Bearer not-a-token",
		"unknown":   "Bearer " + unknown,
		"basic":     "Basic " + e.token,
	} {
		req, _ := http.NewRequest(http.MethodGet, e.srv.URL+"/v1/saves", nil)
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		resp, err := e.srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		r := response{status: resp.StatusCode, header: resp.Header, body: b}
		t.Run(name, func(t *testing.T) {
			problem(t, r, http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)
			if !strings.HasPrefix(r.header.Get("WWW-Authenticate"), "Bearer") {
				t.Errorf("WWW-Authenticate = %q", r.header.Get("WWW-Authenticate"))
			}
		})
	}
	info := decode[protocol.DeviceInfo](t, e.do(http.MethodGet, "/v1/device", e.token, nil), http.StatusOK)
	if info.DeviceID != e.device || info.PlayerID != e.player || info.Name != "PC" {
		t.Errorf("device = %+v", info)
	}
}

// E02-REQ-10, E02-REQ-13, E02-REQ-14: upload, commit on the right base,
// Head readable; the archive is a file under the blob root.
func TestAPIPushAndCommit(t *testing.T) {
	e := newEnv(t, 0)
	id, arc := archive(t, map[string]string{"save.bin": "progress", "meta/system.dat": "meta"})

	info := decode[protocol.BlobInfo](t, e.putBlob(e.token, id, arc), http.StatusCreated)
	if info.VersionID != id || info.CompressedBytes != int64(len(arc)) || info.FileCount != 2 || info.SizeBytes != int64(len("progress")+len("meta")) {
		t.Errorf("blob info = %+v", info)
	}
	stored, err := os.ReadFile(e.blobPath(e.player, id))
	if err != nil || !bytes.Equal(stored, arc) {
		t.Fatalf("stored archive: %v (%d bytes)", err, len(stored))
	}
	again := decode[protocol.BlobInfo](t, e.putBlob(e.token, id, arc), http.StatusOK)
	if again != info {
		t.Errorf("second upload = %+v, want %+v", again, info)
	}

	res := decode[protocol.CommitResponse](t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: id}), http.StatusOK)
	if res.Head != id || res.SaveID == "" {
		t.Fatalf("commit = %+v", res)
	}
	// Same Version again: 200, no Conflict.
	res2 := decode[protocol.CommitResponse](t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: id}), http.StatusOK)
	if !reflect.DeepEqual(res2, res) || res.HeadInfo == nil || res.HeadInfo.DeviceID == "" {
		t.Errorf("repeated commit = %+v, want %+v", res2, res)
	}

	id2, arc2 := archive(t, map[string]string{"save.bin": "more progress"})
	decode[protocol.BlobInfo](t, e.putBlob(e.token, id2, arc2), http.StatusCreated)
	res3 := decode[protocol.CommitResponse](t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: id2, BaseVersionID: &id, SessionDurationMS: ptr(int64(1200))}), http.StatusOK)
	if res3.Head != id2 || res3.SaveID != res.SaveID {
		t.Errorf("second commit = %+v", res3)
	}

	saves := decode[protocol.SavesResponse](t, e.do(http.MethodGet, "/v1/saves", e.token, nil), http.StatusOK)
	if len(saves.Saves) != 1 || saves.Saves[0].Key != testKey || saves.Saves[0].Head == nil || *saves.Saves[0].Head != id2 || len(saves.Saves[0].OpenConflicts) != 0 {
		t.Errorf("saves = %+v", saves)
	}
}

// E02-REQ-11, E02-REQ-12, INV-4: a stale base answers 409 with the Head;
// both Versions and their archives stay; a repeated push reuses the
// Conflict.
func TestAPIStaleBaseIs409(t *testing.T) {
	e := newEnv(t, 0)
	v1, a1 := archive(t, map[string]string{"save.bin": "one"})
	v2, a2 := archive(t, map[string]string{"save.bin": "two"})
	v3, a3 := archive(t, map[string]string{"save.bin": "three"})
	for id, arc := range map[string][]byte{v1: a1, v2: a2, v3: a3} {
		decode[protocol.BlobInfo](t, e.putBlob(e.token, id, arc), http.StatusCreated)
	}
	decode[protocol.CommitResponse](t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: v1}), http.StatusOK)
	head := decode[protocol.CommitResponse](t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: v2, BaseVersionID: &v1}), http.StatusOK)

	p := problem(t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: v3, BaseVersionID: &v1}), http.StatusConflict, protocol.CodeHeadChanged)
	if p.Head == nil || *p.Head != v2 || p.SaveID != head.SaveID || p.ConflictID == "" {
		t.Fatalf("409 problem = %+v", p)
	}
	p2 := problem(t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: v3, BaseVersionID: &v1}), http.StatusConflict, protocol.CodeHeadChanged)
	if p2.ConflictID != p.ConflictID {
		t.Errorf("repeated push opened conflict %s, want %s", p2.ConflictID, p.ConflictID)
	}
	for _, id := range []string{v2, v3} {
		if _, err := os.Stat(e.blobPath(e.player, id)); err != nil {
			t.Errorf("archive of %s: %v", id, err)
		}
	}
	saves := decode[protocol.SavesResponse](t, e.do(http.MethodGet, "/v1/saves", e.token, nil), http.StatusOK)
	if len(saves.Saves) != 1 || len(saves.Saves[0].OpenConflicts) != 1 {
		t.Fatalf("saves = %+v", saves)
	}
	c := saves.Saves[0].OpenConflicts[0]
	if c.ConflictID != p.ConflictID || len(c.Versions) != 2 {
		t.Fatalf("conflict = %+v", c)
	}
	for _, v := range c.Versions {
		if v.DeviceID != e.device || v.SessionDurationMS != nil || v.ReceivedAt.IsZero() {
			t.Errorf("version metadata = %+v", v)
		}
	}
}

// INV-1, INV-2: the Service checks the deny list again on what it receives.
func TestAPIRejectsForbiddenFile(t *testing.T) {
	e := newEnv(t, 0)
	id, arc := craft(t, map[string]string{"save.bin": "progress", "prod.keys": "secret"})
	problem(t, e.putBlob(e.token, id, arc), http.StatusUnprocessableEntity, protocol.CodeForbiddenFile)
	e.nothingWritten(id)

	id, arc = craft(t, map[string]string{"game.nsp": "rom"})
	problem(t, e.putBlob(e.token, id, arc), http.StatusUnprocessableEntity, protocol.CodeForbiddenFile)
	e.nothingWritten(id)

	id, arc = craft(t, map[string]string{})
	problem(t, e.putBlob(e.token, id, arc), http.StatusUnprocessableEntity, protocol.CodeEmptyVersion)
	e.nothingWritten(id)
}

// Follow-up (1) of the 2.1 review: a path that Windows or Linux cannot hold
// as it is answers 422 non_portable_path and nothing is stored.
func TestAPIRejectsNonPortablePath(t *testing.T) {
	e := newEnv(t, 0)
	for _, files := range []map[string]string{
		{"CON.txt": "v"},
		{"x.": "v"},
		{"save.bin": "a", "SAVE.BIN": "b"},
		{"dir/aux.dat": "v", "save.bin": "s"},
	} {
		id, arc := craft(t, files)
		problem(t, e.putBlob(e.token, id, arc), http.StatusUnprocessableEntity, protocol.CodeNonPortablePath)
		e.nothingWritten(id)
	}
	sum := sha256.Sum256([]byte("v"))
	raw := `{"format":"syncsave-manifest-v1","files":[{"path":"a:b","size":1,"sha256":"` + hex.EncodeToString(sum[:]) + `"}]}`
	id, arc := craftRaw(t, []byte(raw), map[string]string{"a:b": "v"})
	problem(t, e.putBlob(e.token, id, arc), http.StatusUnprocessableEntity, protocol.CodeNonPortablePath)
	e.nothingWritten(id)
}

// Follow-up (3) of the 2.1 review, INV-18: a commit attached to an open
// Conflict whose incoming Version is its base replaces that Version and
// answers 409 with the same Conflict; the Head does not move.
func TestAPICommitAttachesToOpenConflict(t *testing.T) {
	e := newEnv(t, 0)
	v1, a1 := archive(t, map[string]string{"save.bin": "one"})
	v2, a2 := archive(t, map[string]string{"save.bin": "two"})
	v3, a3 := archive(t, map[string]string{"save.bin": "three"})
	v4, a4 := archive(t, map[string]string{"save.bin": "four"})
	for id, arc := range map[string][]byte{v1: a1, v2: a2, v3: a3, v4: a4} {
		decode[protocol.BlobInfo](t, e.putBlob(e.token, id, arc), http.StatusCreated)
	}
	decode[protocol.CommitResponse](t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: v1}), http.StatusOK)
	decode[protocol.CommitResponse](t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: v2, BaseVersionID: &v1}), http.StatusOK)
	p := problem(t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: v3, BaseVersionID: &v1}), http.StatusConflict, protocol.CodeHeadChanged)

	p2 := problem(t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: v4, BaseVersionID: &v3, ConflictID: &p.ConflictID}), http.StatusConflict, protocol.CodeHeadChanged)
	if p2.ConflictID != p.ConflictID || p2.Head == nil || *p2.Head != v2 {
		t.Fatalf("attached commit = %+v, want conflict %s and head %s", p2, p.ConflictID, v2)
	}
	saves := decode[protocol.SavesResponse](t, e.do(http.MethodGet, "/v1/saves", e.token, nil), http.StatusOK)
	if len(saves.Saves) != 1 || saves.Saves[0].Head == nil || *saves.Saves[0].Head != v2 || len(saves.Saves[0].OpenConflicts) != 1 {
		t.Fatalf("saves = %+v", saves)
	}
	got := map[string]bool{}
	for _, v := range saves.Saves[0].OpenConflicts[0].Versions {
		got[v.VersionID] = true
	}
	if len(got) != 2 || !got[v2] || !got[v4] {
		t.Errorf("conflict versions = %v, want %s and %s", got, v2, v4)
	}

	bad := "not-a-uuid"
	problem(t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: v4, BaseVersionID: &v3, ConflictID: &bad}), http.StatusBadRequest, protocol.CodeInvalidRequest)
}

// E02-REQ-13: an archive that is not the announced Version is refused and
// nothing is written.
func TestAPIRejectsMismatch(t *testing.T) {
	e := newEnv(t, 0)
	_, arc := archive(t, map[string]string{"save.bin": "real"})
	other, _ := archive(t, map[string]string{"save.bin": "other"})
	problem(t, e.putBlob(e.token, other, arc), http.StatusUnprocessableEntity, protocol.CodeVersionMismatch)
	e.nothingWritten(other)

	problem(t, e.putBlob(e.token, other, []byte("not an archive")), http.StatusUnprocessableEntity, protocol.CodeVersionMismatch)
	e.nothingWritten(other)

	problem(t, e.putBlob(e.token, "sha256:ABC", arc), http.StatusBadRequest, protocol.CodeInvalidVersionID)
}

// E02-REQ-15: an archive, or a sum of file sizes, above the limit is
// refused with 413 and nothing is written.
func TestAPIVersionTooLarge(t *testing.T) {
	const limit = 4096
	e := newEnv(t, limit)

	big := bytes.Repeat([]byte{0x5a}, limit+1)
	problem(t, e.putBlob(e.token, "sha256:"+strings.Repeat("a", 64), big), http.StatusRequestEntityTooLarge, protocol.CodeVersionTooLarge)

	// Zeros compress well: a small archive whose files add up to more.
	id, arc := archive(t, map[string]string{"save.bin": strings.Repeat("\x00", 3*limit)})
	if len(arc) >= limit {
		t.Fatalf("test archive is %d bytes, want less than %d", len(arc), limit)
	}
	problem(t, e.putBlob(e.token, id, arc), http.StatusRequestEntityTooLarge, protocol.CodeVersionTooLarge)
	e.nothingWritten(id)

	// A body without Content-Length that goes past the limit: random files
	// under the limit, whose archive is above it.
	random := make([]byte, limit-8)
	if _, err := rand.Read(random); err != nil {
		t.Fatal(err)
	}
	id, arc = archive(t, map[string]string{"save.bin": string(random)})
	if len(arc) <= limit {
		t.Fatalf("test archive is %d bytes, want more than %d", len(arc), limit)
	}
	chunked := io.NopCloser(struct{ io.Reader }{bytes.NewReader(arc)})
	problem(t, e.do(http.MethodPut, "/v1/blobs/"+id, e.token, chunked), http.StatusRequestEntityTooLarge, protocol.CodeVersionTooLarge)
	e.nothingWritten(id)
}

// E02-REQ-17: Player B sees none of A's Saves and cannot commit A's archive.
func TestAPITenantIsolation(t *testing.T) {
	e := newEnv(t, 0)
	id, arc := archive(t, map[string]string{"save.bin": "A's progress"})
	decode[protocol.BlobInfo](t, e.putBlob(e.token, id, arc), http.StatusCreated)
	decode[protocol.CommitResponse](t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: id}), http.StatusOK)

	tokenB, playerB, _ := e.enroll("")
	if playerB == e.player {
		t.Fatal("B must be another Player")
	}
	saves := decode[protocol.SavesResponse](t, e.do(http.MethodGet, "/v1/saves", tokenB, nil), http.StatusOK)
	if len(saves.Saves) != 0 {
		t.Errorf("B sees %d saves, want 0", len(saves.Saves))
	}
	problem(t, e.commit(tokenB, protocol.CommitRequest{Key: testKey, VersionID: id}), http.StatusUnprocessableEntity, protocol.CodeBlobMissing)
}

// E02-REQ-19: every error under /v1 is a problem with a stable code, and
// the codes are snake_case.
func TestAPIErrorsAreProblems(t *testing.T) {
	e := newEnv(t, 0)
	problem(t, e.do(http.MethodGet, "/v1/nope", e.token, nil), http.StatusNotFound, protocol.CodeNotFound)
	problem(t, e.do(http.MethodGet, "/v1/blobs/a/b", e.token, nil), http.StatusNotFound, protocol.CodeNotFound)
	r := e.do(http.MethodDelete, "/v1/saves", e.token, nil)
	problem(t, r, http.StatusMethodNotAllowed, protocol.CodeMethodNotAllowed)
	if r.header.Get("Allow") != "GET" {
		t.Errorf("Allow = %q", r.header.Get("Allow"))
	}
	problem(t, e.do(http.MethodPost, "/v1/commits", e.token, strings.NewReader("{")), http.StatusBadRequest, protocol.CodeInvalidRequest)
	problem(t, e.do(http.MethodPost, "/v1/commits", e.token, strings.NewReader(`{"key":{}}`)), http.StatusBadRequest, protocol.CodeInvalidRequest)
	problem(t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: "sha1:x"}), http.StatusBadRequest, protocol.CodeInvalidVersionID)
	problem(t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: "sha256:" + strings.Repeat("b", 64), SessionDurationMS: ptr(int64(-1))}), http.StatusBadRequest, protocol.CodeInvalidRequest)
	huge := `{"key":` + strings.Repeat(" ", 70<<10) + `}`
	problem(t, e.do(http.MethodPost, "/v1/commits", e.token, strings.NewReader(huge)), http.StatusRequestEntityTooLarge, protocol.CodeRequestTooLarge)
	problem(t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: "sha256:" + strings.Repeat("c", 64)}), http.StatusUnprocessableEntity, protocol.CodeBlobMissing)

	// 500: a store failure is a problem too, without detail.
	failing, err := api.New(api.Options{Store: failingStore{Store: e.st}, Blobs: e.blobs})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/saves", nil)
	req.Header.Set("Authorization", "Bearer "+e.token)
	failing.ServeHTTP(rec, req)
	p := problem(t, response{status: rec.Code, header: rec.Header(), body: rec.Body.Bytes()}, http.StatusInternalServerError, protocol.CodeInternalError)
	if p.Detail != "" {
		t.Errorf("500 detail %q, want none", p.Detail)
	}
}

type failingStore struct{ *store.Store }

func (failingStore) Saves(context.Context, string) ([]protocol.SaveInfo, error) {
	return nil, fmt.Errorf("database is gone")
}

// Without a blob folder the API answers 503 sync_disabled, and 404 for
// unknown routes.
func TestAPISyncDisabled(t *testing.T) {
	h, err := api.New(api.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]int{"/v1/device": http.StatusServiceUnavailable, "/v1/unknown": http.StatusNotFound} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		code := protocol.CodeSyncDisabled
		if want == http.StatusNotFound {
			code = protocol.CodeNotFound
		}
		problem(t, response{status: rec.Code, header: rec.Header(), body: rec.Body.Bytes()}, want, code)
	}
	if _, err := api.New(api.Options{Blobs: &fsblob.Store{}}); err == nil {
		t.Error("blobs without a store: expected an error")
	}
}
