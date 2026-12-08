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
