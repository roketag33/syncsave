package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
)

const testToken = "ssd_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func TestValidateServerURL(t *testing.T) {
	good := map[string]string{
		"https://sync.example":       "https://sync.example",
		"https://sync.example/base/": "https://sync.example/base",
		"http://127.0.0.1:8080":      "http://127.0.0.1:8080",
		"http://localhost:8080/":     "http://localhost:8080",
		"http://[::1]:8080":          "http://[::1]:8080",
	}
	for raw, want := range good {
		got, err := ValidateServerURL(raw)
		if err != nil || got != want {
			t.Errorf("ValidateServerURL(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{"http://sync.example", "ftp://x", "sync.example", "https://u:p@x", "https://x/?a=1", "https://x/#f", ""} {
		if _, err := ValidateServerURL(raw); err == nil {
			t.Errorf("ValidateServerURL(%q): expected an error", raw)
		}
	}
}

func TestNewRejectsBadToken(t *testing.T) {
	for _, tok := range []string{"", "ssd_short", "xyz_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"} {
		if _, err := New("http://127.0.0.1:1", tok, nil); err == nil {
			t.Errorf("token %q: expected an error", tok)
		}
	}
}

func TestClientCalls(t *testing.T) {
	head := "sha256:" + strings.Repeat("b", 64)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !strings.HasPrefix(r.Header.Get(protocol.HeaderClient), "syncsave/") {
			t.Errorf("missing %s header", protocol.HeaderClient)
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/device":
			_ = json.NewEncoder(w).Encode(protocol.DeviceInfo{DeviceID: "d", PlayerID: "p", Name: "PC"})
		case "PUT /v1/blobs/" + head:
			body, _ := io.ReadAll(r.Body)
			if r.ContentLength != 5 || string(body) != "bytes" {
				t.Errorf("blob body %q (length %d)", body, r.ContentLength)
			}
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(protocol.BlobInfo{VersionID: head, CompressedBytes: 5, SizeBytes: 3, FileCount: 1})
		case "POST /v1/commits":
			w.Header().Set("Content-Type", protocol.MediaTypeProblem)
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(protocol.Problem{Type: "about:blank", Title: "Conflict", Status: 409, Code: protocol.CodeHeadChanged, Head: &head, SaveID: "s", ConflictID: "c"})
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	}))
	defer srv.Close()

	c, err := New(srv.URL, testToken, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	dev, err := c.Device(ctx)
	if err != nil || dev.DeviceID != "d" || dev.PlayerID != "p" {
		t.Errorf("Device = %+v, %v", dev, err)
	}
	info, err := c.PutBlob(ctx, head, strings.NewReader("bytes"), 5)
	if err != nil || info.FileCount != 1 {
		t.Errorf("PutBlob = %+v, %v", info, err)
	}
	_, err = c.Commit(ctx, protocol.CommitRequest{VersionID: head})
	if !IsCode(err, protocol.CodeHeadChanged) {
		t.Fatalf("Commit error %v, want head_changed", err)
	}
	pe := err.(*ProblemError)
	if pe.Status != 409 || pe.Problem.Head == nil || *pe.Problem.Head != head || pe.Problem.ConflictID != "c" {
		t.Errorf("problem %+v", pe.Problem)
	}
	_, err = c.Saves(ctx)
	if pe, ok := err.(*ProblemError); !ok || pe.Status != http.StatusTeapot || pe.Problem.Code != "http_418" {
		t.Errorf("non-problem answer: %v", err)
	}
	if strings.Contains(err.Error(), testToken) {
		t.Error("an error message holds the token")
	}
	if _, err := c.PutBlob(ctx, "sha256:bad", strings.NewReader(""), 0); err == nil {
		t.Error("PutBlob with a bad id: expected an error")
	}
}

func TestTransportErrorHidesNothingSecret(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	c, err := New(url, testToken, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Device(context.Background())
	if err == nil || strings.Contains(err.Error(), testToken) {
		t.Errorf("error %v", err)
	}
}

// E02-REQ-30: the default HTTP client bounds the connection, the TLS
// handshake and the wait for the answer headers.
func TestDefaultClientHasTimeLimits(t *testing.T) {
	c, err := New("http://127.0.0.1:1", testToken, nil)
	if err != nil {
		t.Fatal(err)
	}
	tr, ok := c.http.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport %T", c.http.Transport)
	}
	if tr.TLSHandshakeTimeout != 10*time.Second || tr.ResponseHeaderTimeout != 30*time.Second || tr.DialContext == nil {
		t.Errorf("transport limits: TLS %v, headers %v, dial set %v", tr.TLSHandshakeTimeout, tr.ResponseHeaderTimeout, tr.DialContext != nil)
	}
	if c.CallTimeout != 0 || DefaultCallTimeout != 30*time.Second {
		t.Errorf("call timeout %v, default %v", c.CallTimeout, DefaultCallTimeout)
	}
}

// E02-REQ-30: a Service that takes the connection and never answers does
// not hold a metadata call beyond its time limit; the error is a transport
// error (offline), not an answer of the Service.
func TestMetadataCallsGiveUp(t *testing.T) {
	stop := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-stop:
		}
	}))
	defer srv.Close()
	defer close(stop)
	c, err := New(srv.URL, testToken, nil)
	if err != nil {
		t.Fatal(err)
	}
	c.CallTimeout = 100 * time.Millisecond
	ctx := context.Background()
	calls := map[string]func() error{
		"device": func() error { _, err := c.Device(ctx); return err },
		"saves":  func() error { _, err := c.Saves(ctx); return err },
		"commit": func() error {
			_, err := c.Commit(ctx, protocol.CommitRequest{VersionID: "sha256:" + strings.Repeat("a", 64)})
			return err
		},
	}
	for name, call := range calls {
		start := time.Now()
		err := call()
		var pe *ProblemError
		if err == nil || errors.As(err, &pe) || !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%s: %v, want a deadline error", name, err)
		}
		if d := time.Since(start); d > 10*time.Second {
			t.Errorf("%s took %v", name, d)
		}
	}
}

// A write that makes no progress fails after writeStallTimeout instead of
// holding an upload forever: stallConn gives every write a fresh deadline.
func TestStallConnSetsADeadlinePerWrite(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		if conn, err := ln.Accept(); err == nil {
			defer conn.Close()
			_, _ = io.Copy(io.Discard, conn)
		}
	}()
	raw, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	// A deadline already past would fail the write at once: stallConn
	// replaces it with now + writeStallTimeout before writing.
	if err := raw.SetWriteDeadline(time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Write([]byte("x")); err == nil {
		t.Fatal("a write past its deadline succeeded: the test cannot see the deadline")
	}
	if _, err := (stallConn{raw}).Write([]byte("x")); err != nil {
		t.Errorf("write through stallConn: %v", err)
	}
}

// Story 2.3: the changes feed, the download of an archive, a resolution and
// the history of a Save.
func TestClientCallsOfStory23(t *testing.T) {
	head := "sha256:" + strings.Repeat("c", 64)
	archive := []byte("archive bytes")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/changes":
			if got := r.URL.Query().Get("since"); got != "0" && got != "7" {
				t.Errorf("since=%q", got)
			}
			_ = json.NewEncoder(w).Encode(protocol.ChangesResponse{Cursor: "9", Full: r.URL.Query().Get("since") == "0", Saves: []protocol.SaveInfo{}})
		case "GET /v1/blobs/" + head:
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(archive)
		case "GET /v1/blobs/sha256:" + strings.Repeat("d", 64):
			w.Header().Set("Content-Type", protocol.MediaTypeProblem)
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(protocol.Problem{Status: 404, Code: protocol.CodeNotFound})
		case "POST /v1/conflicts/c-1/resolution":
			var req protocol.ResolveRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.VersionID != head || req.BaseVersionID != nil {
				t.Errorf("resolution body %+v, %v", req, err)
			}
			_ = json.NewEncoder(w).Encode(protocol.ResolveResponse{SaveID: "s-1", ConflictID: "c-1", Head: head})
		case "POST /v1/conflicts/c-2/resolution":
			w.Header().Set("Content-Type", protocol.MediaTypeProblem)
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(protocol.Problem{Status: 409, Code: protocol.CodeConflictClosed})
		case "GET /v1/saves/s-1/versions":
			_ = json.NewEncoder(w).Encode(protocol.HistoryResponse{SaveID: "s-1", Head: &head, Versions: []protocol.HistoryVersion{{VersionInfo: protocol.VersionInfo{VersionID: head, DeviceName: "PC"}, Head: true}}})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c, err := New(srv.URL, testToken, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	if ch, err := c.Changes(ctx, ""); err != nil || ch.Cursor != "9" || !ch.Full {
		t.Errorf("Changes(\"\") = %+v, %v", ch, err)
	}
	if ch, err := c.Changes(ctx, "7"); err != nil || ch.Cursor != "9" || ch.Full {
		t.Errorf("Changes(7) = %+v, %v", ch, err)
	}
	for _, bad := range []string{"-1", "1&x=2", "abc", "12345678901234567890"} {
		if _, err := c.Changes(ctx, bad); err == nil {
			t.Errorf("Changes(%q): expected an error", bad)
		}
	}

	body, err := c.GetBlob(ctx, head, int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(body)
	body.Close()
	if err != nil || string(got) != string(archive) {
		t.Errorf("GetBlob = %q, %v", got, err)
	}
	if body, err := c.GetBlob(ctx, head, int64(len(archive))-1); err == nil {
		_, err = io.ReadAll(body)
		body.Close()
		if !errors.Is(err, ErrBlobTooLarge) {
			t.Errorf("GetBlob past its limit: %v", err)
		}
	} else if !errors.Is(err, ErrBlobTooLarge) {
		t.Errorf("GetBlob past its limit: %v", err)
	}
	if _, err := c.GetBlob(ctx, "sha256:"+strings.Repeat("d", 64), 100); !IsCode(err, protocol.CodeNotFound) {
		t.Errorf("GetBlob of a missing archive: %v", err)
	}
	if _, err := c.GetBlob(ctx, "not-an-id", 100); err == nil {
		t.Error("GetBlob of an invalid id: expected an error")
	}

	if res, err := c.Resolve(ctx, "c-1", protocol.ResolveRequest{VersionID: head}); err != nil || res.Head != head || res.ConflictID != "c-1" {
		t.Errorf("Resolve = %+v, %v", res, err)
	}
	if _, err := c.Resolve(ctx, "c-2", protocol.ResolveRequest{VersionID: head}); !IsCode(err, protocol.CodeConflictClosed) {
		t.Errorf("Resolve of a closed conflict: %v", err)
	}
	if h, err := c.History(ctx, "s-1"); err != nil || len(h.Versions) != 1 || !h.Versions[0].Head || h.Versions[0].DeviceName != "PC" {
		t.Errorf("History = %+v, %v", h, err)
	}
}

// E03-REQ-07: the catalogue comes back byte for byte; the version the
// Daemon holds is sent in If-None-Match and a 304 is not an error.
func TestCatalogNotModified(t *testing.T) {
	env := []byte("{\n  \"format\": \"syncsave-signed-catalog-v1\"\n}\n")
	var published atomic.Bool
	published.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/catalog" || r.Header.Get("Authorization") != "Bearer "+testToken {
			w.WriteHeader(http.StatusTeapot)
			return
		}
		if !published.Load() {
			w.Header().Set("Content-Type", protocol.MediaTypeProblem)
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(protocol.Problem{Type: "about:blank", Title: "Not Found", Status: 404, Code: protocol.CodeCatalogNotFound})
			return
		}
		w.Header().Set("ETag", `"2"`)
		if r.Header.Get("If-None-Match") == `"2"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(env)
	}))
	defer srv.Close()
	c, err := New(srv.URL, testToken, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	got, notModified, err := c.Catalog(ctx, `"1"`)
	if err != nil || notModified || string(got) != string(env) {
		t.Errorf("Catalog(\"1\") = %q, %v, %v; want the exact envelope", got, notModified, err)
	}
	if got, _, err := c.Catalog(ctx, ""); err != nil || string(got) != string(env) {
		t.Errorf("Catalog without a version = %q, %v", got, err)
	}
	got, notModified, err = c.Catalog(ctx, `"2"`)
	if err != nil || !notModified || got != nil {
		t.Errorf("Catalog(\"2\") = %q, %v, %v; want not modified", got, notModified, err)
	}
	published.Store(false)
	if _, _, err := c.Catalog(ctx, `"2"`); !IsCode(err, protocol.CodeCatalogNotFound) {
		t.Errorf("nothing published: %v, want catalog_not_found", err)
	}
}

// Follow-up review: no call follows a redirect, whatever the HTTP client
// given, so that no wait token, pairing code, device token nor Version goes
// to another address; the 3xx comes back as a *ProblemError, and the
// client given is left as it is.
func TestClientFollowsNoRedirect(t *testing.T) {
	var elsewhere atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/elsewhere" {
			elsewhere.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
			return
		}
		w.Header().Set("Location", "/elsewhere")
		w.WriteHeader(http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	ctx := context.Background()
	following := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return nil }}
	redirected := func(name string, err error) {
		t.Helper()
		var pe *ProblemError
		if !errors.As(err, &pe) || pe.Status != http.StatusTemporaryRedirect || pe.Problem.Code != "http_307" {
			t.Errorf("%s: err = %v; want the 307 as a problem", name, err)
		}
	}
	for name, hc := range map[string]*http.Client{"default client": nil, "test client": srv.Client(), "client that follows": following} {
		anon, err := NewAnonymous(srv.URL, hc)
		if err != nil {
			t.Fatal(err)
		}
		_, err = anon.CreatePairing(ctx, protocol.PairingRequest{DeviceName: "Deck"})
		redirected(name+", pairing", err)
		_, err = anon.CollectPairing(ctx, "ssw_synthetic-wait-token")
		redirected(name+", collection", err)
		c, err := New(srv.URL, testToken, hc)
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.ApprovePairing(ctx, "ABCD-2345")
		redirected(name+", approval", err)
		_, err = c.Device(ctx)
		redirected(name+", device", err)
		_, err = c.GetBlob(ctx, "sha256:"+strings.Repeat("c", 64), 1<<20)
		redirected(name+", blob", err)
	}
	if n := elsewhere.Load(); n != 0 {
		t.Errorf("a redirect was followed %d times", n)
	}
	if following.CheckRedirect == nil || following.CheckRedirect(nil, nil) != nil {
		t.Error("New changed the redirect policy of the client given")
	}
	if NewHTTPClient().CheckRedirect == nil {
		t.Error("the default client follows redirects")
	}
}

// Follow-up review: an error answer carries the wait of its Retry-After
// header in whole seconds; a date or anything else gives 0.
func TestProblemRetryAfter(t *testing.T) {
	for header, want := range map[string]time.Duration{
		"":                              0,
		"120":                           2 * time.Minute,
		" 7 ":                           7 * time.Second,
		"0":                             0,
		"-3":                            0,
		"1.5":                           0,
		"Wed, 21 Oct 2026 07:28:00 GMT": 0,
		"99999999999":                   maxRetryAfter,
	} {
		if got := retryAfter(header); got != want {
			t.Errorf("retryAfter(%q) = %v, want %v", header, got, want)
		}
	}
	for header, want := range map[string]time.Duration{"3600": time.Hour, "": 0} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if header != "" {
				w.Header().Set("Retry-After", header)
			}
			w.Header().Set("Content-Type", protocol.MediaTypeProblem)
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(protocol.Problem{Type: "about:blank", Title: "Too Many Requests", Status: 429, Code: protocol.CodeTooManyAccounts})
		}))
		c, err := NewAnonymous(srv.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.CreateAccount(context.Background(), protocol.AccountRequest{DeviceName: "PC"})
		srv.Close()
		var pe *ProblemError
		if !errors.As(err, &pe) || pe.Status != http.StatusTooManyRequests || pe.Problem.Code != protocol.CodeTooManyAccounts || pe.RetryAfter != want {
			t.Errorf("Retry-After %q: err = %#v; want 429 too_many_accounts with a wait of %v", header, err, want)
		}
	}
}
