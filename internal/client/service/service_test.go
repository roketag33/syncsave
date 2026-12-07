package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
