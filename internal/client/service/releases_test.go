package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/core/releasesign"
	"github.com/roketag33/syncsave/internal/protocol"
)

// E04-REQ-30, E04-REQ-31: the release routes are public: the anonymous
// client sends no Authorization header; the manifest comes back as served,
// a file is read up to its limit, and 404 is a ProblemError.
func TestReleaseCalls(t *testing.T) {
	envelope := []byte(`{"format":"syncsave-signed-release-v1"}` + "\n")
	binary := bytes.Repeat([]byte("b"), 100)
	published := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("Authorization %q sent to a public route", got)
		}
		if r.Header.Get(protocol.HeaderClient) == "" {
			t.Error("no client header")
		}
		notFound := func() {
			w.Header().Set("Content-Type", protocol.MediaTypeProblem)
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(protocol.Problem{Status: 404, Code: protocol.CodeReleaseNotFound})
		}
		switch {
		case r.Method != http.MethodGet:
			t.Errorf("method %s", r.Method)
		case r.URL.Path == "/v1/releases/manifest" && published:
			_, _ = w.Write(envelope)
		case r.URL.Path == "/v1/releases/files/syncsave-0.3.0-linux-amd64" && published:
			_, _ = w.Write(binary)
		default:
			notFound()
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	c, err := NewAnonymous(srv.URL, srv.Client())
	if err != nil {
		t.Fatal(err)
	}

	got, err := c.ReleaseManifest(ctx)
	if err != nil || !bytes.Equal(got, envelope) {
		t.Fatalf("ReleaseManifest = %q, %v", got, err)
	}
	body, err := c.ReleaseFile(ctx, "syncsave-0.3.0-linux-amd64", int64(len(binary)))
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(body)
	body.Close()
	if err != nil || !bytes.Equal(data, binary) {
		t.Fatalf("ReleaseFile read %d bytes, %v", len(data), err)
	}

	// Past its limit, a file fails: by its Content-Length or while read.
	if body, err := c.ReleaseFile(ctx, "syncsave-0.3.0-linux-amd64", 10); err == nil {
		_, err = io.ReadAll(body)
		body.Close()
		if !errors.Is(err, ErrBlobTooLarge) {
			t.Errorf("read past the limit: %v, want ErrBlobTooLarge", err)
		}
	} else if !errors.Is(err, ErrBlobTooLarge) {
		t.Errorf("ReleaseFile past the limit: %v, want ErrBlobTooLarge", err)
	}

	// A name that is not a file name is refused before any request.
	for _, name := range []string{"", "../x", "a/b", releasesign.ManifestFileName, strings.Repeat("a", 129)} {
		if _, err := c.ReleaseFile(ctx, name, 10); err == nil {
			t.Errorf("ReleaseFile(%q) accepted", name)
		}
	}

	published = false
	if _, err := c.ReleaseManifest(ctx); !IsCode(err, protocol.CodeReleaseNotFound) {
		t.Errorf("nothing published: %v, want %s", err, protocol.CodeReleaseNotFound)
	}
	if _, err := c.ReleaseFile(ctx, "syncsave-0.3.0-linux-amd64", 100); !IsCode(err, protocol.CodeReleaseNotFound) {
		t.Errorf("file absent: %v, want %s", err, protocol.CodeReleaseNotFound)
	}
}

// A manifest larger than releasesign.MaxEnvelopeBytes is refused.
func TestReleaseManifestTooLarge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(bytes.Repeat([]byte(" "), releasesign.MaxEnvelopeBytes+1))
	}))
	defer srv.Close()
	c, err := NewAnonymous(srv.URL, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ReleaseManifest(context.Background()); err == nil {
		t.Error("an oversized manifest was accepted")
	}
}
