package localapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/localapi"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/contracttest"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

func newOps(t *testing.T) (*daemon.Ops, string) {
	t.Helper()
	appdata := t.TempDir()
	synthtest.EdenAndLichii(t, appdata)
	stateDir := t.TempDir()
	ops, err := daemon.New(daemon.Config{StateDir: stateDir, GOOS: "windows", Getenv: synthtest.Env(appdata)})
	if err != nil {
		t.Fatal(err)
	}
	return ops, stateDir
}

func problemOf(t *testing.T, resp *http.Response) protocol.Problem {
	t.Helper()
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != protocol.MediaTypeProblem {
		t.Errorf("Content-Type %q, want %s", ct, protocol.MediaTypeProblem)
	}
	var p protocol.Problem
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	if p.Status != resp.StatusCode {
		t.Errorf("problem status %d, HTTP status %d", p.Status, resp.StatusCode)
	}
	return p
}

// E02-REQ-20: without the token, 401 problem; with it, the same result as
// the operation run in process.
func TestLocalAPIToken(t *testing.T) {
	ops, stateDir := newOps(t)
	const token = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	srv := httptest.NewServer(localapi.Handler(ops, token, nil))
	defer srv.Close()

	for _, auth := range []string{"", "Bearer wrong", "Basic " + token, "Bearer " + token + "x"} {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/scan", nil)
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusUnauthorized || resp.Header.Get("WWW-Authenticate") == "" {
			t.Errorf("auth %q: status %d", auth, resp.StatusCode)
		}
		if p := problemOf(t, resp); p.Code != localapi.CodeInvalidLocalToken {
			t.Errorf("auth %q: code %q", auth, p.Code)
		}
	}

	addr := strings.TrimPrefix(srv.URL, "http://")
	if err := os.WriteFile(filepath.Join(stateDir, localapi.AddrFile), []byte(addr+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, localapi.TokenFile), []byte(token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := localapi.Dial(stateDir, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	viaAPI, err := c.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	direct, err := ops.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(viaAPI, direct) {
		t.Errorf("local API scan differs:\n%+v\n%+v", viaAPI, direct)
	}

	var opErr *daemon.OpError
	if _, err := c.Link(context.Background(), "no-such-emulator", t.TempDir()); !errors.As(err, &opErr) || opErr.Code != daemon.CodeUnknownAdapter {
		t.Errorf("operation error through the API: %v", err)
	}
	if _, err := c.Push(context.Background()); !errors.As(err, &opErr) || opErr.Code != daemon.CodeNotEnrolled {
		t.Errorf("push without enrolment: %v", err)
	}
	if _, err := c.Sync(context.Background()); !errors.As(err, &opErr) || opErr.Code != daemon.CodeNotEnrolled {
		t.Errorf("sync without enrolment: %v", err)
	}
	if _, err := c.Finish(context.Background(), "eden"); !errors.As(err, &opErr) || opErr.Code != daemon.CodeNotEnrolled {
		t.Errorf("finish without enrolment: %v", err)
	}
	if _, err := c.Finish(context.Background(), "no-such-emulator"); !errors.As(err, &opErr) || opErr.Code != daemon.CodeUnknownAdapter {
		t.Errorf("finish of an unknown emulator: %v", err)
	}

	// Status needs no Service: the same result through the API.
	if _, err := ops.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	statusAPI, err := c.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	statusDirect, err := ops.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(statusAPI, statusDirect) || len(statusAPI.Saves) != 2 {
		t.Errorf("local API status differs:\n%+v\n%+v", statusAPI, statusDirect)
	}
	// E04-REQ-09, E04-REQ-16: the desktop application reads the name of
	// each emulator and the offline flag in the JSON of status.
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/status", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Saves []struct {
			Bindings []map[string]any `json:"bindings"`
		} `json:"saves"`
		Offline *bool `json:"offline"`
	}
	err = json.NewDecoder(resp.Body).Decode(&raw)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if raw.Offline == nil || *raw.Offline {
		t.Errorf("status offline = %v, want false before any synchronisation", raw.Offline)
	}
	for _, s := range raw.Saves {
		for _, b := range s.Bindings {
			adapter, _ := b["adapter"].(string)
			want := map[string]string{"eden": "Eden", "lichii": "Lichii"}[adapter]
			if b["display_name"] != want {
				t.Errorf("binding %v: display_name %v, want %q", b, b["display_name"], want)
			}
		}
	}
	confirmed, err := c.ConfirmShrink(context.Background(), "eden", synthtest.TitleA)
	if err != nil || confirmed.Adapter != "eden" || confirmed.TitleID != synthtest.TitleA || confirmed.VersionID == "" {
		t.Errorf("confirm through the API: %+v, %v", confirmed, err)
	}
	if _, err := c.ConfirmShrink(context.Background(), "eden", "0400000000FFFFFF"); !errors.As(err, &opErr) || opErr.Code != daemon.CodeUnknownSave {
		t.Errorf("confirm of an unknown save: %v", err)
	}
}

func TestLocalAPIErrorsAreProblems(t *testing.T) {
	ops, _ := newOps(t)
	const token = "t"
	srv := httptest.NewServer(localapi.Handler(ops, token, nil))
	defer srv.Close()
	cases := []struct {
		method, path, body string
		host               string
		status             int
		code               string
	}{
		{http.MethodGet, "/v1/nope", "", "", http.StatusNotFound, localapi.CodeNotFound},
		{http.MethodGet, "/v1/scan", "", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodPost, "/v1/links", "{", "", http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/links", `{"adapter":"eden","path":"/x","extra":1}`, "", http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/links", `{"adapter":"no-such-emulator","path":"/x"}`, "", http.StatusBadRequest, daemon.CodeUnknownAdapter},
		{http.MethodPost, "/v1/links", `{"adapter":"eden","path":"` + strings.Repeat("a", 70<<10) + `"}`, "", http.StatusRequestEntityTooLarge, localapi.CodeRequestTooLarge},
		{http.MethodPost, "/v1/profiles", `{"adapter":"eden","profile":"nope"}`, "", http.StatusBadRequest, daemon.CodeUnknownProfile},
		{http.MethodGet, "/v1/saves", "", "", http.StatusConflict, daemon.CodeNotEnrolled},
		{http.MethodPost, "/v1/sync", "", "", http.StatusConflict, daemon.CodeNotEnrolled},
		{http.MethodGet, "/v1/sync", "", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodPost, "/v1/finish", "", "", http.StatusConflict, daemon.CodeNotEnrolled},
		{http.MethodPost, "/v1/finish", `{"adapter":"eden"}`, "", http.StatusConflict, daemon.CodeNotEnrolled},
		{http.MethodPost, "/v1/finish", `{"adapter":"no-such-emulator"}`, "", http.StatusBadRequest, daemon.CodeUnknownAdapter},
		{http.MethodPost, "/v1/finish", `{"emulator":"eden"}`, "", http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/status", "", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodPost, "/v1/confirmations", "", "", http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/confirmations", `{"adapter":"eden","title_id":"0400000000FFFFFF"}`, "", http.StatusNotFound, daemon.CodeUnknownSave},
		{http.MethodPost, "/v1/scan", "", "evil.example:47820", http.StatusForbidden, localapi.CodeForbiddenHost},
	}
	for _, c := range cases {
		req, _ := http.NewRequest(c.method, srv.URL+c.path, strings.NewReader(c.body))
		req.Header.Set("Authorization", "Bearer "+token)
		if c.host != "" {
			req.Host = c.host
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != c.status {
			t.Errorf("%s %s: status %d, want %d", c.method, c.path, resp.StatusCode, c.status)
		}
		if p := problemOf(t, resp); p.Code != c.code {
			t.Errorf("%s %s: code %q, want %q", c.method, c.path, p.Code, c.code)
		}
	}
}

// E02-REQ-20: an address that is not loopback is refused.
func TestListenRefusesNonLoopback(t *testing.T) {
	// The default address takes a free port of 127.0.0.1 at each start.
	if _, port, err := net.SplitHostPort(localapi.DefaultAddr); err != nil || port != "0" {
		t.Errorf("DefaultAddr = %q, want port 0 (a free port)", localapi.DefaultAddr)
	}
	if _, err := localapi.CheckAddr(localapi.DefaultAddr); err != nil {
		t.Errorf("DefaultAddr: %v", err)
	}
	for _, addr := range []string{":0", "0.0.0.0:0", "[::]:0", "192.168.1.10:0", "example.com:47820", "127.0.0.1"} {
		if ln, err := localapi.Listen(addr); err == nil {
			ln.Close()
			t.Errorf("Listen(%q): expected a refusal", addr)
		}
	}
	for _, addr := range []string{"127.0.0.1:0", "localhost:0"} {
		ln, err := localapi.Listen(addr)
		if err != nil {
			t.Errorf("Listen(%q): %v", addr, err)
			continue
		}
		ln.Close()
	}
}

func TestServeWritesAndRemovesItsFiles(t *testing.T) {
	ops, stateDir := newOps(t)
	ln, err := localapi.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- localapi.Serve(ctx, ln, ops, stateDir, nil) }()

	var c *localapi.Client
	deadline := time.Now().Add(10 * time.Second)
	for {
		c, err = localapi.Dial(stateDir, nil)
		if err == nil || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if res, err := c.Scan(context.Background()); err != nil || len(res.Saves) != 2 {
		t.Errorf("scan through Serve: %+v, %v", res, err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{localapi.AddrFile, localapi.TokenFile} {
		if _, err := os.Stat(filepath.Join(stateDir, name)); !os.IsNotExist(err) {
			t.Errorf("%s left after shutdown: %v", name, err)
		}
	}
	if _, err := localapi.Dial(stateDir, nil); !errors.Is(err, localapi.ErrNotReady) {
		t.Errorf("Dial after shutdown: %v", err)
	}
}

// fakeExec answers the operations of story 2.3 with canned results and
// records what the handler passed to them, so that these tests do not
// depend on the behaviour of the Daemon. The other operations are not
// called: the embedded Executor is nil.
type fakeExec struct {
	daemon.Executor

	mu    sync.Mutex
	calls []string
	err   error

	prepare   daemon.SyncResult
	conflicts daemon.ConflictsResult
	resolve   daemon.ResolveResult
	later     daemon.LaterResult
	history   daemon.HistoryResult
	restore   daemon.RestoreResult
	catalog   daemon.CatalogResult
}

func (f *fakeExec) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
}

func (f *fakeExec) recorded() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *fakeExec) Prepare(_ context.Context, adapter string) (daemon.SyncResult, error) {
	f.record("prepare " + adapter)
	return f.prepare, f.err
}

func (f *fakeExec) Conflicts(context.Context) (daemon.ConflictsResult, error) {
	f.record("conflicts")
	return f.conflicts, f.err
}

func (f *fakeExec) Resolve(_ context.Context, ref string) (daemon.ResolveResult, error) {
	f.record("resolve " + ref)
	return f.resolve, f.err
}

func (f *fakeExec) Later(_ context.Context, ref string) (daemon.LaterResult, error) {
	f.record("later " + ref)
	return f.later, f.err
}

func (f *fakeExec) History(_ context.Context, adapter, titleID string) (daemon.HistoryResult, error) {
	f.record("history " + adapter + " " + titleID)
	return f.history, f.err
}

func (f *fakeExec) Restore(_ context.Context, adapter, titleID, ref string) (daemon.RestoreResult, error) {
	f.record("restore " + adapter + " " + titleID + " " + ref)
	return f.restore, f.err
}

func (f *fakeExec) Catalog(context.Context) (daemon.CatalogResult, error) {
	f.record("catalog")
	return f.catalog, f.err
}

// E03-REQ-16, E03-REQ-17: GET /v1/catalog gives the catalogue in use, its
// new emulators and the last check unchanged through Handler and Client.
func TestLocalAPICatalogRoundTrip(t *testing.T) {
	f := &fakeExec{catalog: daemon.CatalogResult{
		Version: 2, Origin: daemon.OriginReceived, EmbeddedVersion: 1,
		NewEmulators: []daemon.NewEmulator{{Adapter: "sample-fork", DisplayName: "Sample Fork", CatalogVersion: 2}},
		LastCheck:    &state.CatalogCheck{Outcome: state.CatalogRefused, Code: "invalid_signature", CatalogVersion: 3},
	}}
	c, srv := dialFake(t, f)
	ctx := context.Background()
	got, err := c.Catalog(ctx)
	if err != nil || !reflect.DeepEqual(got, f.catalog) {
		t.Errorf("catalog through the local API = %+v, %v; want %+v", got, err, f.catalog)
	}
	// Before any check: no last_check, an empty list rather than null.
	f.catalog = daemon.CatalogResult{Version: 1, Origin: daemon.OriginEmbedded, EmbeddedVersion: 1, NewEmulators: []daemon.NewEmulator{}}
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/catalog", nil)
	req.Header.Set("Authorization", "Bearer "+fakeToken)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"new_emulators":[]`) || strings.Contains(string(body), "last_check") {
		t.Errorf("GET /v1/catalog = %d %s", resp.StatusCode, body)
	}
	req, _ = http.NewRequest(http.MethodPost, srv.URL+"/v1/catalog", nil)
	req.Header.Set("Authorization", "Bearer "+fakeToken)
	resp, err = srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST /v1/catalog: status %d, want 405", resp.StatusCode)
	}
	if got := f.recorded(); !slices.Equal(got, []string{"catalog", "catalog"}) {
		t.Errorf("operations called: %q", got)
	}
}

const fakeToken = "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"

// dialFake serves exec on a test server and returns a Client dialled the
// way the CLI does it, from the files of a state folder.
func dialFake(t *testing.T, exec daemon.Executor) (*localapi.Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(localapi.Handler(exec, fakeToken, nil))
	t.Cleanup(srv.Close)
	stateDir := t.TempDir()
	addr := strings.TrimPrefix(srv.URL, "http://")
	if err := os.WriteFile(filepath.Join(stateDir, localapi.AddrFile), []byte(addr+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, localapi.TokenFile), []byte(fakeToken+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := localapi.Dial(stateDir, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	return c, srv
}

func ptr[T any](v T) *T { return &v }

var (
	keyA       = protocol.SaveKey{System: "switch", TitleID: synthtest.TitleA, FormatFamily: "switch-save-fs", Slot: "account"}
	versionA   = "sha256:" + strings.Repeat("1a", 32)
	versionB   = "sha256:" + strings.Repeat("5e", 32)
	conflictID = "6f1c2d3e-4a5b-4c6d-8e7f-90a1b2c3d4e5"
	saveID     = "0b1c2d3e-4f5a-4b6c-9d7e-8f9a0b1c2d3e"
)

// E02-REQ-43, E02-REQ-49 to E02-REQ-54: every route of story 2.3 gives the
// result of the operation unchanged through Handler and Client, with the
// arguments the CLI passed; the Versions of a Conflict keep the order the
// Daemon gave (INV-5).
func TestLocalAPIConflictRoutesRoundTrip(t *testing.T) {
	received := time.Date(2026, 12, 1, 12, 0, 1, 0, time.UTC)
	synced := daemon.SyncResult{Items: []daemon.SyncItem{
		{Key: keyA, Adapter: "eden", ProfileID: "p", State: daemon.StateUnverified, Cause: "offline", Action: daemon.ActionNone},
		{Key: keyA, Adapter: "lichii", ProfileID: "p", State: daemon.StateConflict, Action: daemon.ActionConflict,
			VersionID: versionB, Head: versionA, ConflictID: conflictID, ExcludedFiles: 2},
	}}
	versions := []daemon.ConflictVersions{
		{VersionID: versionB, ThisDevice: true, Adapter: "eden"},
		{VersionID: versionA, DeviceName: "PC", SessionDurationMS: ptr(int64(7200000)), ReceivedAt: &received, SizeBytes: ptr(int64(1024))},
	}
	f := &fakeExec{
		prepare: synced,
		conflicts: daemon.ConflictsResult{Offline: true, Conflicts: []daemon.ConflictEntry{
			{Key: keyA, ConflictID: conflictID, Postponed: true, Versions: versions},
		}},
		resolve: daemon.ResolveResult{Key: keyA, ConflictID: conflictID, Chosen: versionA, Head: versionA, Sync: synced},
		later:   daemon.LaterResult{Conflicts: []daemon.LaterConflict{{Key: keyA, ConflictID: conflictID}}},
		history: daemon.HistoryResult{Key: keyA, SaveID: saveID, Versions: []daemon.HistoryEntry{
			{ConflictVersions: versions[1], Head: true},
			{ConflictVersions: versions[0], InOpenConflict: true},
		}},
		restore: daemon.RestoreResult{Key: keyA, VersionID: versionA, Head: versionA, Sync: synced},
	}
	c, srv := dialFake(t, f)
	ctx := context.Background()

	check := func(name string, got, want any, err error) {
		t.Helper()
		if err != nil {
			t.Errorf("%s: %v", name, err)
			return
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s through the local API differs:\n%+v\nwant\n%+v", name, got, want)
		}
	}
	prepared, err := c.Prepare(ctx, "eden")
	check("prepare", prepared, f.prepare, err)
	prepared, err = c.Prepare(ctx, "")
	check("prepare of every emulator", prepared, f.prepare, err)
	listed, err := c.Conflicts(ctx)
	check("conflicts", listed, f.conflicts, err)
	resolved, err := c.Resolve(ctx, "1a1a1a1a")
	check("resolve", resolved, f.resolve, err)
	postponed, err := c.Later(ctx, "")
	check("later", postponed, f.later, err)
	postponed, err = c.Later(ctx, conflictID)
	check("later of one conflict", postponed, f.later, err)
	history, err := c.History(ctx, "eden", strings.ToLower(synthtest.TitleA))
	check("history", history, f.history, err)
	restored, err := c.Restore(ctx, "eden", synthtest.TitleA, versionA)
	check("restore", restored, f.restore, err)

	// The bodies that may be empty: no adapter, no ref.
	for _, path := range []string{"/v1/prepare", "/v1/postponements"} {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+fakeToken)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("POST %s without a body: status %d", path, resp.StatusCode)
		}
	}

	want := []string{
		"prepare eden", "prepare ", "conflicts", "resolve 1a1a1a1a", "later ", "later " + conflictID,
		"history eden " + strings.ToLower(synthtest.TitleA), "restore eden " + synthtest.TitleA + " " + versionA,
		"prepare ", "later ",
	}
	if got := f.recorded(); !slices.Equal(got, want) {
		t.Errorf("operations called:\n%q\nwant\n%q", got, want)
	}
}

// The routes of story 2.3 refuse a bad request with a problem before any
// operation runs.
func TestLocalAPIConflictRoutesRefuseBadRequests(t *testing.T) {
	f := &fakeExec{}
	_, srv := dialFake(t, f)
	cases := []struct {
		method, path, body string
		status             int
		code               string
	}{
		{http.MethodGet, "/v1/prepare", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodPost, "/v1/prepare", "{", http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/prepare", `{"emulator":"eden"}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/conflicts", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodGet, "/v1/resolutions", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodPost, "/v1/resolutions", "", http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/resolutions", `{}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/resolutions", `{"version":""}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/resolutions", `{"version":"  "}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/resolutions", `{"ref":"1a1a1a1a"}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/resolutions", `{"version":"1a1a1a1a"} {}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/resolutions", `{"version":"` + strings.Repeat("a", 70<<10) + `"}`, http.StatusRequestEntityTooLarge, localapi.CodeRequestTooLarge},
		{http.MethodGet, "/v1/postponements", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodPost, "/v1/postponements", `{"version":"1a1a1a1a"}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/history", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodGet, "/v1/history", "", http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodGet, "/v1/history?adapter=eden", "", http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodGet, "/v1/history?title_id=" + synthtest.TitleA, "", http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodGet, "/v1/history?adapter=eden&title_id=", "", http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodGet, "/v1/history?adapter=eden&title_id=%zz", "", http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodGet, "/v1/restorations", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodPost, "/v1/restorations", "", http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/restorations", `{"adapter":"eden","title_id":"` + synthtest.TitleA + `"}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/restorations", `{"adapter":"","title_id":"` + synthtest.TitleA + `","version":"1a1a1a1a"}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/restorations", `{"adapter":"eden","title_id":"","version":"1a1a1a1a"}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/restorations", `{"adapter":"eden","title_id":"` + synthtest.TitleA + `","version":"1a1a1a1a","extra":1}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
	}
	for _, c := range cases {
		req, _ := http.NewRequest(c.method, srv.URL+c.path, strings.NewReader(c.body))
		req.Header.Set("Authorization", "Bearer "+fakeToken)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != c.status {
			t.Errorf("%s %s %.40q: status %d, want %d", c.method, c.path, c.body, resp.StatusCode, c.status)
		}
		if p := problemOf(t, resp); p.Code != c.code {
			t.Errorf("%s %s %.40q: code %q, want %q", c.method, c.path, c.body, p.Code, c.code)
		}
	}
	if calls := f.recorded(); len(calls) != 0 {
		t.Errorf("operations ran on refused requests: %q", calls)
	}
	// Without the token, the new routes answer 401 like the others.
	for _, r := range []localapi.Route{{Method: http.MethodGet, Path: "/v1/conflicts"}, {Method: http.MethodGet, Path: "/v1/history"}} {
		req, _ := http.NewRequest(r.Method, srv.URL+r.Path, nil)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if p := problemOf(t, resp); resp.StatusCode != http.StatusUnauthorized || p.Code != localapi.CodeInvalidLocalToken {
			t.Errorf("%s %s without the token: status %d, code %q", r.Method, r.Path, resp.StatusCode, p.Code)
		}
	}
}

// The error codes of story 2.3 have their HTTP status, and the Client gives
// them back as the *daemon.OpError the operation returned.
func TestLocalAPIConflictErrorCodes(t *testing.T) {
	cases := []struct {
		code   string
		status int
	}{
		{daemon.CodeServiceUnreachable, http.StatusServiceUnavailable},
		{daemon.CodeConflictClosed, http.StatusConflict},
		{daemon.CodeConflictOpen, http.StatusConflict},
		{daemon.CodeAmbiguousVersion, http.StatusConflict},
		{daemon.CodeUnsentVersion, http.StatusConflict},
		{daemon.CodeUnknownVersion, http.StatusNotFound},
		{daemon.CodeVersionGone, http.StatusGone},
		{daemon.CodeUnknownSave, http.StatusNotFound},
	}
	for _, c := range cases {
		const message = "a message for the player"
		f := &fakeExec{err: &daemon.OpError{Code: c.code, Message: message}}
		client, srv := dialFake(t, f)

		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/resolutions", strings.NewReader(`{"version":"1a1a1a1a"}`))
		req.Header.Set("Authorization", "Bearer "+fakeToken)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != c.status {
			t.Errorf("%s: status %d, want %d", c.code, resp.StatusCode, c.status)
		}
		if p := problemOf(t, resp); p.Code != c.code || p.Detail != message {
			t.Errorf("%s: problem %+v", c.code, p)
		}

		ctx := context.Background()
		errs := map[string]error{}
		_, errs["prepare"] = client.Prepare(ctx, "eden")
		_, errs["conflicts"] = client.Conflicts(ctx)
		_, errs["resolve"] = client.Resolve(ctx, "1a1a1a1a")
		_, errs["later"] = client.Later(ctx, "")
		_, errs["history"] = client.History(ctx, "eden", synthtest.TitleA)
		_, errs["restore"] = client.Restore(ctx, "eden", synthtest.TitleA, "1a1a1a1a")
		for name, err := range errs {
			var opErr *daemon.OpError
			if !errors.As(err, &opErr) || opErr.Code != c.code || opErr.Message != message {
				t.Errorf("%s: %s through the Client: %v", c.code, name, err)
			}
		}
	}
}

// Contracts (AD-23): the local API routes are those of its OpenAPI file.
func TestOpenAPIDescribesRoutes(t *testing.T) {
	var routes []contracttest.Route
	for _, r := range localapi.Routes() {
		routes = append(routes, contracttest.Route{Method: r.Method, Path: r.Path})
	}
	contracttest.CheckOpenAPI(t, "../../../contracts/localapi/localapi-v1.yaml", routes)
}
