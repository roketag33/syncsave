package localapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/localapi"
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
	if _, err := c.Link(context.Background(), "yuzu", t.TempDir()); !errors.As(err, &opErr) || opErr.Code != daemon.CodeUnknownAdapter {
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
	if _, err := c.Finish(context.Background(), "yuzu"); !errors.As(err, &opErr) || opErr.Code != daemon.CodeUnknownAdapter {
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
		{http.MethodPost, "/v1/links", `{"adapter":"yuzu","path":"/x"}`, "", http.StatusBadRequest, daemon.CodeUnknownAdapter},
		{http.MethodPost, "/v1/links", `{"adapter":"eden","path":"` + strings.Repeat("a", 70<<10) + `"}`, "", http.StatusRequestEntityTooLarge, localapi.CodeRequestTooLarge},
		{http.MethodPost, "/v1/profiles", `{"adapter":"eden","profile":"nope"}`, "", http.StatusBadRequest, daemon.CodeUnknownProfile},
		{http.MethodGet, "/v1/saves", "", "", http.StatusConflict, daemon.CodeNotEnrolled},
		{http.MethodPost, "/v1/sync", "", "", http.StatusConflict, daemon.CodeNotEnrolled},
		{http.MethodGet, "/v1/sync", "", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodPost, "/v1/finish", "", "", http.StatusConflict, daemon.CodeNotEnrolled},
		{http.MethodPost, "/v1/finish", `{"adapter":"eden"}`, "", http.StatusConflict, daemon.CodeNotEnrolled},
		{http.MethodPost, "/v1/finish", `{"adapter":"yuzu"}`, "", http.StatusBadRequest, daemon.CodeUnknownAdapter},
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

// Contracts (AD-23): the local API routes are those of its OpenAPI file.
func TestOpenAPIDescribesRoutes(t *testing.T) {
	var routes []contracttest.Route
	for _, r := range localapi.Routes() {
		routes = append(routes, contracttest.Route{Method: r.Method, Path: r.Path})
	}
	contracttest.CheckOpenAPI(t, "../../../contracts/localapi/localapi-v1.yaml", routes)
}
