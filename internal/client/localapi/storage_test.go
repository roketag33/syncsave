package localapi_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/localapi"
)

// storagePassword is the app password of these tests; it must never come
// out of the local API, in an answer or a log.
const storagePassword = "app-pass-7Qx9-Lm2Z-only-for-the-storage"

// storageExec answers the storage operations of story 8.1 with canned
// results and records the requests the handler passed. The other
// operations are not called: the embedded Executor is nil.
type storageExec struct {
	daemon.Executor

	mu    sync.Mutex
	calls []string
	reqs  []daemon.StorageRequest
	err   error
	res   daemon.StorageStatus
}

func (f *storageExec) record(call string, req daemon.StorageRequest) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
	f.reqs = append(f.reqs, req)
}

func (f *storageExec) recorded() ([]string, []daemon.StorageRequest) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls), slices.Clone(f.reqs)
}

func (f *storageExec) ConnectStorage(_ context.Context, req daemon.StorageRequest) (daemon.StorageStatus, error) {
	f.record("connect", req)
	return f.res, f.err
}

func (f *storageExec) StorageStatus(context.Context) (daemon.StorageStatus, error) {
	f.record("status", daemon.StorageRequest{})
	return f.res, f.err
}

func (f *storageExec) ReconnectStorage(_ context.Context, req daemon.StorageRequest) (daemon.StorageStatus, error) {
	f.record("reconnect", req)
	return f.res, f.err
}

// lockedLog is a log buffer written by the handler goroutines.
type lockedLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// dialStorage serves exec with a JSON logger into log and returns a Client
// dialled from the files of a state folder, as the CLI does.
func dialStorage(t *testing.T, exec daemon.Executor, log io.Writer) (*localapi.Client, *httptest.Server) {
	t.Helper()
	logger := slog.New(slog.NewJSONHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	srv := httptest.NewServer(localapi.Handler(exec, fakeToken, logger))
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

// rawStorage sends one request to the local API and returns its status and
// body.
func rawStorage(t *testing.T, srv *httptest.Server, method, path, body string) (int, []byte) {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, srv.URL+path, r)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+fakeToken)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, raw
}

// E08-REQ-12: the three routes pass the request to the operations, the
// password in the body only, and answer the status without it.
func TestLocalAPIStorageRoundTrip(t *testing.T) {
	log := &lockedLog{}
	f := &storageExec{res: daemon.StorageStatus{
		State: daemon.StorageConnected, Kind: "webdav", URL: "https://cloud.example.test/remote.php/dav/files/alice/", Username: "alice",
	}}
	c, srv := dialStorage(t, f, log)
	ctx := context.Background()

	req := daemon.StorageRequest{URL: "https://cloud.example.test/remote.php/dav/files/alice/", Username: "alice", Password: storagePassword}
	got, err := c.ConnectStorage(ctx, req)
	if err != nil || !reflect.DeepEqual(got, f.res) {
		t.Errorf("ConnectStorage = %+v, %v; want %+v", got, err, f.res)
	}
	if got, err = c.StorageStatus(ctx); err != nil || !reflect.DeepEqual(got, f.res) {
		t.Errorf("StorageStatus = %+v, %v; want %+v", got, err, f.res)
	}
	if got, err = c.ReconnectStorage(ctx, daemon.StorageRequest{Password: storagePassword}); err != nil || !reflect.DeepEqual(got, f.res) {
		t.Errorf("ReconnectStorage = %+v, %v; want %+v", got, err, f.res)
	}
	// A reconnection without a new credential may have no body at all.
	status, body := rawStorage(t, srv, http.MethodPost, "/v1/storage/reconnect", "")
	if status != http.StatusOK {
		t.Errorf("POST /v1/storage/reconnect without a body: %d %s", status, body)
	}
	if bytes.Contains(body, []byte(storagePassword)) {
		t.Error("an answer of the local API holds the password")
	}
	login := &storageExec{res: daemon.StorageStatus{State: daemon.StorageWaitingLogin, Kind: "webdav", LoginURL: "https://cloud.example.test/login/v2/flow/abc"}}
	lc, _ := dialStorage(t, login, log)
	if got, err := lc.ConnectStorage(ctx, daemon.StorageRequest{Nextcloud: "https://cloud.example.test"}); err != nil || !reflect.DeepEqual(got, login.res) {
		t.Errorf("ConnectStorage with nextcloud = %+v, %v; want %+v", got, err, login.res)
	}

	calls, reqs := f.recorded()
	if want := []string{"connect", "status", "reconnect", "reconnect"}; !slices.Equal(calls, want) {
		t.Fatalf("operations called %q, want %q", calls, want)
	}
	want := []daemon.StorageRequest{req, {}, {Password: storagePassword}, {}}
	if !reflect.DeepEqual(reqs, want) {
		t.Errorf("requests passed to the operations differ:\n%+v\nwant\n%+v", reqs, want)
	}
	if strings.Contains(log.String(), storagePassword) {
		t.Errorf("the log of the local API holds the password:\n%s", log.String())
	}
	if !strings.Contains(log.String(), "/v1/storage/connect") {
		t.Errorf("the log of the local API has no line for the storage routes:\n%s", log.String())
	}
}

// statusOf: each storage code has its HTTP status, and the client gives the
// code back as a daemon.OpError; the password never comes out.
func TestLocalAPIStorageStatuses(t *testing.T) {
	cases := []struct {
		code   string
		status int
	}{
		{daemon.CodeStorageNotConnected, http.StatusNotFound},
		{daemon.CodeStorageAuthFailed, http.StatusUnprocessableEntity},
		{daemon.CodeStorageTestFailed, http.StatusUnprocessableEntity},
		{daemon.CodeStorageUnavailable, http.StatusServiceUnavailable},
		{daemon.CodeStorageEncryptionUnavailable, http.StatusServiceUnavailable},
		{daemon.CodeStorageLoginExpired, http.StatusGone},
		// Follow-up review of story 8.1 (H2, L2).
		{daemon.CodeStorageRefused, http.StatusUnprocessableEntity},
		{daemon.CodeStorageChangeUnsupported, http.StatusConflict},
		{daemon.CodeStorageURLInsecure, http.StatusBadRequest},
		{daemon.CodeStorageURLInvalid, http.StatusBadRequest},
		{daemon.CodeNotEnrolled, http.StatusConflict},
		{daemon.CodeServiceUnreachable, http.StatusServiceUnavailable},
		// Story 8.3 (E08-REQ-32).
		{daemon.CodeStorageBlobMissing, http.StatusGone},
	}
	log := &lockedLog{}
	for _, tc := range cases {
		f := &storageExec{err: &daemon.OpError{Code: tc.code, Message: "refused for the test"}}
		c, srv := dialStorage(t, f, log)
		status, body := rawStorage(t, srv, http.MethodPost, "/v1/storage/connect",
			`{"url":"https://cloud.example.test/dav/","username":"alice","password":"`+storagePassword+`"}`)
		if status != tc.status {
			t.Errorf("%s: status %d, want %d (%s)", tc.code, status, tc.status, body)
		}
		if bytes.Contains(body, []byte(storagePassword)) {
			t.Errorf("%s: the problem holds the password", tc.code)
		}
		_, err := c.StorageStatus(context.Background())
		var oe *daemon.OpError
		if !errors.As(err, &oe) || oe.Code != tc.code {
			t.Errorf("%s: StorageStatus through the client = %v, want an OpError with this code", tc.code, err)
		} else if strings.Contains(err.Error(), storagePassword) {
			t.Errorf("%s: the error holds the password", tc.code)
		}
	}
	if strings.Contains(log.String(), storagePassword) {
		t.Errorf("the log of the local API holds the password:\n%s", log.String())
	}
}

// The storage routes refuse a bad request before any operation runs, and an
// executor without the storage operations answers 404 not_found.
func TestLocalAPIStorageRefusals(t *testing.T) {
	f := &storageExec{}
	_, srv := dialStorage(t, f, io.Discard)
	cases := []struct {
		method, path, body string
		status             int
		code               string
	}{
		{http.MethodGet, "/v1/storage/connect", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodPost, "/v1/storage", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodPut, "/v1/storage", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodGet, "/v1/storage/reconnect", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodPost, "/v1/storage/connect", "", http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/storage/connect", "{", http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/storage/connect", `{"url":"https://x.test/","user":"a","pass":"p"}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/storage/reconnect", `{"password":"p"}{}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/storage/connect", `{"password":"` + strings.Repeat("a", 70<<10) + `"}`, http.StatusRequestEntityTooLarge, localapi.CodeRequestTooLarge},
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
	if calls, _ := f.recorded(); len(calls) != 0 {
		t.Errorf("operations ran on refused requests: %q", calls)
	}

	// An executor that does not implement daemon.StorageExecutor.
	plain := &accountExec{}
	_, psrv := dialFake(t, plain)
	for _, rt := range []struct{ method, path, body string }{
		{http.MethodPost, "/v1/storage/connect", `{"nextcloud":"https://cloud.example.test"}`},
		{http.MethodGet, "/v1/storage", ""},
		{http.MethodPost, "/v1/storage/reconnect", ""},
	} {
		req, _ := http.NewRequest(rt.method, psrv.URL+rt.path, strings.NewReader(rt.body))
		req.Header.Set("Authorization", "Bearer "+fakeToken)
		resp, err := psrv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s %s without storage operations: status %d, want 404", rt.method, rt.path, resp.StatusCode)
		}
		if p := problemOf(t, resp); p.Code != localapi.CodeNotFound {
			t.Errorf("%s %s without storage operations: code %q, want not_found", rt.method, rt.path, p.Code)
		}
	}
	if calls := plain.recorded(); len(calls) != 0 {
		t.Errorf("operations ran without storage operations: %q", calls)
	}
}

// The local API client implements the storage operations, so that the CLI
// reaches a running Daemon the same way.
func TestLocalAPIClientIsStorageExecutor(t *testing.T) {
	var exec daemon.Executor = (*localapi.Client)(nil)
	if _, ok := exec.(daemon.StorageExecutor); !ok {
		t.Fatal("localapi.Client does not implement daemon.StorageExecutor")
	}
	var ops daemon.Executor = (*daemon.Ops)(nil)
	if _, ok := ops.(daemon.StorageExecutor); !ok {
		t.Fatal("daemon.Ops does not implement daemon.StorageExecutor")
	}
}
