package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/blob/fsblob"
	"github.com/roketag33/syncsave/internal/server/store"
)

// unknownUUID is a well-formed UUID that names nothing.
const unknownUUID = "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"

// upload builds an archive holding content and uploads it with token.
func (e *env) upload(token, content string) (string, []byte) {
	e.t.Helper()
	id, arc := archive(e.t, map[string]string{"save.bin": content})
	if r := e.putBlob(token, id, arc); r.status != http.StatusCreated && r.status != http.StatusOK {
		e.t.Fatalf("upload %s: status %d, body %s", id, r.status, r.body)
	}
	return id, arc
}

// pushVersion uploads a Version and commits it on testKey; the commit must
// be accepted.
func (e *env) pushVersion(token, content string, base *string) string {
	e.t.Helper()
	id, _ := e.upload(token, content)
	decode[protocol.CommitResponse](e.t, e.commit(token, protocol.CommitRequest{Key: testKey, VersionID: id, BaseVersionID: base}), http.StatusOK)
	return id
}

func (e *env) resolve(token, conflictID string, req protocol.ResolveRequest) response {
	e.t.Helper()
	b, err := json.Marshal(req)
	if err != nil {
		e.t.Fatal(err)
	}
	return e.do(http.MethodPost, "/v1/conflicts/"+conflictID+"/resolution", token, bytes.NewReader(b))
}

type downloaded struct {
	response
	contentLength int64
}

func (e *env) download(token, id string) downloaded {
	e.t.Helper()
	req, err := http.NewRequest(http.MethodGet, e.srv.URL+"/v1/blobs/"+id, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := e.srv.Client().Do(req)
	if err != nil {
		e.t.Fatalf("GET /v1/blobs/%s: %v", id, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		e.t.Fatal(err)
	}
	return downloaded{response: response{status: resp.StatusCode, header: resp.Header, body: b}, contentLength: resp.ContentLength}
}

func (e *env) countRows(query string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", query, err)
	}
	return n
}

func (e *env) saves(token string) protocol.SavesResponse {
	e.t.Helper()
	return decode[protocol.SavesResponse](e.t, e.do(http.MethodGet, "/v1/saves", token, nil), http.StatusOK)
}

// E02-REQ-43, E02-REQ-17: the archive of a Version comes back byte for
// byte, as an octet stream of the recorded length; another Player, an
// unknown Version or a missing file answer 404 not_found.
func TestAPIGetBlob(t *testing.T) {
	e := newEnv(t, 0)
	id, arc := e.upload(e.token, "progress")

	r := e.download(e.token, id)
	if r.status != http.StatusOK {
		t.Fatalf("status %d, body %s", r.status, r.body)
	}
	if !bytes.Equal(r.body, arc) {
		t.Errorf("downloaded %d bytes differing from the uploaded %d", len(r.body), len(arc))
	}
	if r.contentLength != int64(len(arc)) {
		t.Errorf("Content-Length %d, want %d", r.contentLength, len(arc))
	}
	for name, want := range map[string]string{
		"Content-Type":           "application/octet-stream",
		"Cache-Control":          "no-store",
		"X-Content-Type-Options": "nosniff",
	} {
		if got := r.header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if r.header.Get("X-Request-Id") == "" {
		t.Error("no X-Request-Id")
	}
	if _, err := version.VerifyArchive(bytes.NewReader(r.body), id, api.DefaultMaxVersionBytes); err != nil {
		t.Errorf("the downloaded archive is not the Version: %v", err)
	}

	tokenB, _, _ := e.enroll("")
	problem(t, e.download(tokenB, id).response, http.StatusNotFound, protocol.CodeNotFound)
	problem(t, e.download(e.token, "sha256:"+strings.Repeat("d", 64)).response, http.StatusNotFound, protocol.CodeNotFound)
	problem(t, e.download(e.token, "sha256:XYZ").response, http.StatusBadRequest, protocol.CodeInvalidVersionID)
	problem(t, e.download("", id).response, http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)

	// The record is there but the file is gone: 404 too.
	if err := os.Remove(e.blobPath(e.player, id)); err != nil {
		t.Fatal(err)
	}
	problem(t, e.download(e.token, id).response, http.StatusNotFound, protocol.CodeNotFound)
}

// E02-REQ-50, INV-4, INV-5: choosing a Version of an open Conflict closes
// it and moves the Head; a closed Conflict answers 409 conflict_closed, a
// Version outside it 422 invalid_choice, a stale base 409 head_changed
// with the current Head, an unknown Conflict 404 conflict_not_found.
func TestAPIResolveConflict(t *testing.T) {
	e := newEnv(t, 0)
	tokenB, _, deviceB := e.enroll(e.player)
	v1 := e.pushVersion(e.token, "one", nil)
	v2 := e.pushVersion(e.token, "two", &v1)
	v3, _ := e.upload(tokenB, "three")
	p := problem(t, e.commit(tokenB, protocol.CommitRequest{Key: testKey, VersionID: v3, BaseVersionID: &v1}), http.StatusConflict, protocol.CodeHeadChanged)
	path := "/v1/conflicts/" + p.ConflictID + "/resolution"

	problem(t, e.resolve(tokenB, p.ConflictID, protocol.ResolveRequest{VersionID: v1, BaseVersionID: &v2}), http.StatusUnprocessableEntity, protocol.CodeInvalidChoice)
	stale := problem(t, e.resolve(tokenB, p.ConflictID, protocol.ResolveRequest{VersionID: v3, BaseVersionID: &v1}), http.StatusConflict, protocol.CodeHeadChanged)
	if stale.Head == nil || *stale.Head != v2 || stale.SaveID != p.SaveID || stale.ConflictID != p.ConflictID {
		t.Errorf("stale base: problem %+v, want head %s, save %s, conflict %s", stale, v2, p.SaveID, p.ConflictID)
	}

	// Malformed requests.
	problem(t, e.resolve(tokenB, p.ConflictID, protocol.ResolveRequest{VersionID: "sha1:x"}), http.StatusBadRequest, protocol.CodeInvalidVersionID)
	bad := "sha256:ABC"
	problem(t, e.resolve(tokenB, p.ConflictID, protocol.ResolveRequest{VersionID: v3, BaseVersionID: &bad}), http.StatusBadRequest, protocol.CodeInvalidVersionID)
	problem(t, e.do(http.MethodPost, path, tokenB, strings.NewReader("{")), http.StatusBadRequest, protocol.CodeInvalidRequest)
	problem(t, e.do(http.MethodPost, path, tokenB, strings.NewReader(`{"version_id":"`+v3+`"} {}`)), http.StatusBadRequest, protocol.CodeInvalidRequest)
	huge := `{"version_id":` + strings.Repeat(" ", 70<<10) + `}`
	problem(t, e.do(http.MethodPost, path, tokenB, strings.NewReader(huge)), http.StatusRequestEntityTooLarge, protocol.CodeRequestTooLarge)
	r := e.do(http.MethodGet, path, tokenB, nil)
	problem(t, r, http.StatusMethodNotAllowed, protocol.CodeMethodNotAllowed)
	if r.header.Get("Allow") != "POST" {
		t.Errorf("Allow = %q, want POST", r.header.Get("Allow"))
	}

	// Unknown, malformed or another Player's Conflict.
	problem(t, e.resolve(tokenB, unknownUUID, protocol.ResolveRequest{VersionID: v3, BaseVersionID: &v2}), http.StatusNotFound, protocol.CodeConflictNotFound)
	problem(t, e.resolve(tokenB, "not-a-uuid", protocol.ResolveRequest{VersionID: v3, BaseVersionID: &v2}), http.StatusNotFound, protocol.CodeConflictNotFound)
	tokenC, _, _ := e.enroll("")
	problem(t, e.resolve(tokenC, p.ConflictID, protocol.ResolveRequest{VersionID: v3, BaseVersionID: &v2}), http.StatusNotFound, protocol.CodeConflictNotFound)

	// None of the refusals changed anything.
	saves := e.saves(e.token)
	if len(saves.Saves) != 1 || saves.Saves[0].Head == nil || *saves.Saves[0].Head != v2 || len(saves.Saves[0].OpenConflicts) != 1 {
		t.Fatalf("saves after the refusals = %+v", saves)
	}

	res := decode[protocol.ResolveResponse](t, e.resolve(tokenB, p.ConflictID, protocol.ResolveRequest{VersionID: v3, BaseVersionID: &v2}), http.StatusOK)
	if res != (protocol.ResolveResponse{SaveID: p.SaveID, ConflictID: p.ConflictID, Head: v3}) {
		t.Errorf("resolution = %+v", res)
	}
	problem(t, e.resolve(tokenB, p.ConflictID, protocol.ResolveRequest{VersionID: v3, BaseVersionID: &v3}), http.StatusConflict, protocol.CodeConflictClosed)

	saves = e.saves(e.token)
	if len(saves.Saves) != 1 || saves.Saves[0].Head == nil || *saves.Saves[0].Head != v3 || len(saves.Saves[0].OpenConflicts) != 0 {
		t.Fatalf("saves after the resolution = %+v", saves)
	}
	if n := e.countRows(`SELECT count(*) FROM versions WHERE version_id = ANY($1)`, []string{v2, v3}); n != 2 {
		t.Errorf("%d of the two versions of the conflict kept, want 2", n)
	}
	if n := e.countRows(`SELECT count(*) FROM conflicts WHERE id = $1 AND status = 'resolved' AND resolved_by_device_id = $2 AND resolved_version_id = $3`, p.ConflictID, deviceB, v3); n != 1 {
		t.Error("the resolution does not record the Device and the chosen Version")
	}
}

// E02-REQ-55: the changes feed over HTTP; a since that is not an integer
// of 0 or more answers 400 invalid_request.
func TestAPIChanges(t *testing.T) {
	e := newEnv(t, 0)
	changes := func(token, query string) protocol.ChangesResponse {
		t.Helper()
		r := e.do(http.MethodGet, "/v1/changes"+query, token, nil)
		c := decode[protocol.ChangesResponse](t, r, http.StatusOK)
		if c.Saves == nil {
			t.Fatalf("GET /v1/changes%s: saves is null: %s", query, r.body)
		}
		return c
	}

	if c := changes(e.token, ""); c.Cursor != "0" || !c.Full || len(c.Saves) != 0 {
		t.Fatalf("empty account: %+v", c)
	}
	v1 := e.pushVersion(e.token, "one", nil)
	c := changes(e.token, "?since=0")
	if c.Cursor != "1" || !c.Full || len(c.Saves) != 1 || c.Saves[0].Head == nil || *c.Saves[0].Head != v1 || c.Saves[0].Key != testKey {
		t.Fatalf("since=0: %+v", c)
	}
	if c = changes(e.token, "?since=1"); c.Cursor != "1" || c.Full || len(c.Saves) != 0 {
		t.Fatalf("since=1, no change: %+v", c)
	}
	v2 := e.pushVersion(e.token, "two", &v1)
	if c = changes(e.token, "?since=1"); c.Cursor != "2" || c.Full || len(c.Saves) != 1 || *c.Saves[0].Head != v2 {
		t.Fatalf("since=1 after a commit: %+v", c)
	}
	if c = changes(e.token, "?since=99"); c.Cursor != "2" || !c.Full || len(c.Saves) != 1 {
		t.Fatalf("since beyond the service: %+v", c)
	}

	for _, q := range []string{
		"?since=-1", "?since=abc", "?since=", "?since=1.5", "?since=+1", "?since=%201",
		"?since=99999999999999999999", "?since=1&since=2",
	} {
		problem(t, e.do(http.MethodGet, "/v1/changes"+q, e.token, nil), http.StatusBadRequest, protocol.CodeInvalidRequest)
	}

	tokenB, _, _ := e.enroll("")
	if c := changes(tokenB, ""); c.Cursor != "0" || len(c.Saves) != 0 {
		t.Errorf("another player: %+v", c)
	}
}

// E02-REQ-53: the history of a Save over HTTP, newest first; a Save of
// another Player answers 404 not_found.
func TestAPIHistory(t *testing.T) {
	e := newEnv(t, 0)
	v1 := e.pushVersion(e.token, "one", nil)
	v2 := e.pushVersion(e.token, "two", &v1)
	// Make the order of reception certain whatever the clock resolution.
	if _, err := e.pool.Exec(context.Background(), `UPDATE versions SET received_at = received_at - interval '1 hour' WHERE version_id = $1`, v1); err != nil {
		t.Fatal(err)
	}
	saveID := e.saves(e.token).Saves[0].SaveID

	h := decode[protocol.HistoryResponse](t, e.do(http.MethodGet, "/v1/saves/"+saveID+"/versions", e.token, nil), http.StatusOK)
	if h.SaveID != saveID || h.Key != testKey || h.Head == nil || *h.Head != v2 || len(h.Versions) != 2 {
		t.Fatalf("history = %+v", h)
	}
	if h.Versions[0].VersionID != v2 || !h.Versions[0].Head || h.Versions[1].VersionID != v1 || h.Versions[1].Head {
		t.Errorf("versions = %+v, want %s (head) then %s", h.Versions, v2, v1)
	}
	for _, v := range h.Versions {
		if v.DeviceID != e.device || v.DeviceName != "PC" || v.InOpenConflict || v.ReceivedAt.IsZero() {
			t.Errorf("version metadata = %+v", v)
		}
	}
	if p := h.Versions[0].ParentVersionID; p == nil || *p != v1 {
		t.Errorf("parent of %s = %v, want %s", v2, p, v1)
	}

	tokenB, _, _ := e.enroll("")
	problem(t, e.do(http.MethodGet, "/v1/saves/"+saveID+"/versions", tokenB, nil), http.StatusNotFound, protocol.CodeNotFound)
	problem(t, e.do(http.MethodGet, "/v1/saves/"+unknownUUID+"/versions", e.token, nil), http.StatusNotFound, protocol.CodeNotFound)
	problem(t, e.do(http.MethodGet, "/v1/saves/not-a-uuid/versions", e.token, nil), http.StatusNotFound, protocol.CodeNotFound)
}

// E02-REQ-48: two Devices of one Player commit two different contents of a
// new Save at once: one Save, one 200, one 409 and one open Conflict.
func TestAPIConcurrentCreation(t *testing.T) {
	e := newEnv(t, 0)
	tokenB, _, _ := e.enroll(e.player)
	va, _ := e.upload(e.token, "from A")
	vb, _ := e.upload(tokenB, "from B")

	type result struct {
		status int
		header http.Header
		body   []byte
		err    error
	}
	results := make([]result, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, c := range []struct{ token, id string }{{e.token, va}, {tokenB, vb}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			body, err := json.Marshal(protocol.CommitRequest{Key: testKey, VersionID: c.id})
			if err != nil {
				results[i].err = err
				return
			}
			req, err := http.NewRequest(http.MethodPost, e.srv.URL+"/v1/commits", bytes.NewReader(body))
			if err != nil {
				results[i].err = err
				return
			}
			req.Header.Set("Authorization", "Bearer "+c.token)
			<-start
			resp, err := e.srv.Client().Do(req)
			if err != nil {
				results[i].err = err
				return
			}
			defer resp.Body.Close()
			b, err := io.ReadAll(resp.Body)
			results[i] = result{status: resp.StatusCode, header: resp.Header, body: b, err: err}
		}()
	}
	close(start)
	wg.Wait()

	byStatus := map[int]int{}
	for i, r := range results {
		if r.err != nil {
			t.Fatalf("commit %d: %v", i, r.err)
		}
		byStatus[r.status]++
		if r.status == http.StatusConflict {
			p := problem(t, response{status: r.status, header: r.header, body: r.body}, http.StatusConflict, protocol.CodeHeadChanged)
			if p.ConflictID == "" || p.Head == nil {
				t.Errorf("409 problem = %+v", p)
			}
		}
	}
	if byStatus[http.StatusOK] != 1 || byStatus[http.StatusConflict] != 1 {
		t.Fatalf("statuses = %v, want one 200 and one 409", byStatus)
	}
	saves := e.saves(e.token)
	if len(saves.Saves) != 1 || len(saves.Saves[0].OpenConflicts) != 1 {
		t.Fatalf("saves = %+v, want one save with one open conflict", saves)
	}
	got := map[string]bool{}
	for _, v := range saves.Saves[0].OpenConflicts[0].Versions {
		got[v.VersionID] = true
	}
	if len(got) != 2 || !got[va] || !got[vb] {
		t.Errorf("conflict versions = %v, want %s and %s", got, va, vb)
	}
	if n := e.countRows(`SELECT count(*) FROM saves`); n != 1 {
		t.Errorf("%d saves, want 1", n)
	}
	if n := e.countRows(`SELECT count(*) FROM conflicts WHERE status = 'open'`); n != 1 {
		t.Errorf("%d open conflicts, want 1", n)
	}
}

// E02-REQ-53, AD-20: Prune removes the pruned Versions' rows at once and
// their archive files only after the grace; a file already missing is no
// error; the files of the kept Versions stay.
func TestPruneDeletesSweptBlobFiles(t *testing.T) {
	e := newEnv(t, 0)
	ctx := context.Background()
	ids := make([]string, 0, 12)
	var base *string
	for i := 1; i <= 12; i++ {
		id := e.pushVersion(e.token, fmt.Sprintf("progress %d", i), base)
		ids = append(ids, id)
		base = &id
	}
	// Received more than 30 days ago, one second apart, oldest first: the
	// two oldest are beyond the 10 latest. Each became the Head when it was
	// pushed, so its last_head_at moves back with its reception.
	old := time.Now().Add(-40 * 24 * time.Hour)
	for i, id := range ids {
		if _, err := e.pool.Exec(ctx, `UPDATE versions SET received_at = $1, last_head_at = $1 WHERE player_id = $2 AND version_id = $3`,
			old.Add(time.Duration(i)*time.Second), e.player, id); err != nil {
			t.Fatal(err)
		}
	}
	fileExists := func(id string) bool {
		t.Helper()
		_, err := os.Stat(e.blobPath(e.player, id))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		return err == nil
	}

	if err := api.Prune(ctx, e.st, e.blobs, nil); err != nil {
		t.Fatalf("Prune: %v", err)
	}
	for i, id := range ids {
		wantRows := 1
		if i < 2 {
			wantRows = 0
		}
		if n := e.countRows(`SELECT count(*) FROM versions WHERE version_id = $1`, id); n != wantRows {
			t.Errorf("version %d: %d rows, want %d", i+1, n, wantRows)
		}
		if !fileExists(id) {
			t.Errorf("version %d: archive file deleted before the grace", i+1)
		}
	}

	// A day and more later, the two archives go; one file is already gone.
	if _, err := e.pool.Exec(ctx, `UPDATE blobs SET unreferenced_since = unreferenced_since - interval '25 hours' WHERE unreferenced_since IS NOT NULL`); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(e.blobPath(e.player, ids[1])); err != nil {
		t.Fatal(err)
	}
	if err := api.Prune(ctx, e.st, e.blobs, nil); err != nil {
		t.Fatalf("Prune after the grace: %v", err)
	}
	for i, id := range ids {
		swept := i < 2
		if exists := fileExists(id); exists == swept {
			t.Errorf("version %d: archive file exists %v, want %v", i+1, exists, !swept)
		}
		wantRows := 1
		if swept {
			wantRows = 0
		}
		if n := e.countRows(`SELECT count(*) FROM blobs WHERE player_id = $1 AND version_id = $2`, e.player, id); n != wantRows {
			t.Errorf("version %d: %d archive records, want %d", i+1, n, wantRows)
		}
	}
	// The kept Versions still download.
	if r := e.download(e.token, ids[11]); r.status != http.StatusOK {
		t.Errorf("download of the Head after pruning: status %d", r.status)
	}
}

// fakePruneStore records the calls of the pruner.
type fakePruneStore struct {
	passes     chan struct{}
	historyErr error
	mu         sync.Mutex
	sweeps     int
}

func (f *fakePruneStore) PruneHistory(context.Context) (store.PruneStats, error) {
	if f.passes != nil {
		f.passes <- struct{}{}
	}
	return store.PruneStats{}, f.historyErr
}

func (f *fakePruneStore) SweepBlobs(_ context.Context, grace time.Duration) ([]store.SweptBlob, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if grace != api.BlobGrace {
		return nil, fmt.Errorf("grace %v, want %v", grace, api.BlobGrace)
	}
	f.sweeps++
	return []store.SweptBlob{}, nil
}

// RunPruner runs a pass at once and returns when its context ends; a failed
// history pruning is reported and does not prevent the sweep.
func TestRunPrunerRunsAtOnceAndStops(t *testing.T) {
	blobs, err := fsblob.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	st := &fakePruneStore{passes: make(chan struct{}, 1)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		api.RunPruner(ctx, st, blobs, nil, time.Hour)
	}()
	select {
	case <-st.passes:
	case <-time.After(10 * time.Second):
		t.Fatal("no pruning pass at start")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("RunPruner did not return when its context ended")
	}

	failing := &fakePruneStore{historyErr: errors.New("database is gone")}
	if err := api.Prune(context.Background(), failing, blobs, nil); err == nil || !strings.Contains(err.Error(), "database is gone") {
		t.Errorf("Prune with a failing history: err = %v", err)
	}
	if failing.sweeps != 1 {
		t.Errorf("%d sweeps after a failed history pruning, want 1", failing.sweeps)
	}
}
