package api_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/roketag33/syncsave/internal/core/releasesign"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/releases"
)

// getRelease asks srv for path without any Authorization header, with the
// given request headers. Redirects are not followed.
func getRelease(t *testing.T, srv *httptest.Server, method, path string, header map[string]string) response {
	t.Helper()
	req, err := http.NewRequest(method, srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	client := *srv.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response{status: resp.StatusCode, header: resp.Header, body: b}
}

// releaseFile returns the manifest entry of content.
func releaseFile(kind, target, name string, content []byte) releasesign.File {
	sum := sha256.Sum256(content)
	return releasesign.File{Kind: kind, Target: target, Name: name, Size: int64(len(content)), SHA256: hex.EncodeToString(sum[:])}
}

// publishRelease writes into dir the envelope of a manifest of version
// naming files, signed by priv, and returns it.
func publishRelease(t *testing.T, dir string, priv ed25519.PrivateKey, version string, files ...releasesign.File) []byte {
	t.Helper()
	env, err := releasesign.Sign(releasesign.Manifest{Format: releasesign.ManifestFormat, Version: version, Files: files}, priv)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, releasesign.ManifestFileName), env, 0o644); err != nil {
		t.Fatal(err)
	}
	return env
}

// E04-REQ-30: the signed manifest and the binaries it names are served
// without a token, byte for byte as published; anything else answers 404
// release_not_found, and no file outside the folder is ever served.
func TestAPIReleases(t *testing.T) {
	e := newEnv(t, 0)
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	daemonName := "syncsave-0.3.0-linux-amd64"
	daemon := []byte("the Daemon 0.3.0 for linux-amd64, standing in for a real binary\n")
	desktopName := "SyncSave_0.3.0_x64-setup.exe"
	desktop := []byte("MZ installer of the desktop application\x00\x01\x02\xff")

	// A secret beside the release folder, reached by a link and by
	// traversals below.
	parent := t.TempDir()
	secret := []byte("a file outside the release folder")
	if err := os.WriteFile(filepath.Join(parent, "secret"), secret, 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(parent, "releases")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	h, err := api.New(api.Options{Store: e.st, Blobs: e.blobs, Releases: releases.New(dir)})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	// Without a releases store, and with an empty folder: 404, not 401.
	problem(t, getRelease(t, e.srv, http.MethodGet, "/v1/releases/manifest", nil), http.StatusNotFound, protocol.CodeReleaseNotFound)
	problem(t, getRelease(t, e.srv, http.MethodGet, "/v1/releases/files/"+daemonName, nil), http.StatusNotFound, protocol.CodeReleaseNotFound)
	problem(t, getRelease(t, srv, http.MethodGet, "/v1/releases/manifest", nil), http.StatusNotFound, protocol.CodeReleaseNotFound)
	problem(t, getRelease(t, srv, http.MethodGet, "/v1/releases/files/"+daemonName, nil), http.StatusNotFound, protocol.CodeReleaseNotFound)

	// A file in the folder is not served while no manifest names it.
	if err := os.WriteFile(filepath.Join(dir, daemonName), daemon, 0o644); err != nil {
		t.Fatal(err)
	}
	problem(t, getRelease(t, srv, http.MethodGet, "/v1/releases/files/"+daemonName, nil), http.StatusNotFound, protocol.CodeReleaseNotFound)

	if err := os.WriteFile(filepath.Join(dir, desktopName), desktop, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("left here by the founder"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := publishRelease(t, dir, priv, "0.3.0",
		releaseFile(releasesign.KindDaemon, releasesign.TargetLinuxAMD64, daemonName, daemon),
		releaseFile(releasesign.KindDesktop, releasesign.TargetWindowsAMD64, desktopName, desktop),
		// Named, but its file is missing.
		releaseFile(releasesign.KindDaemon, releasesign.TargetWindowsAMD64, "syncsave-0.3.0-windows-amd64.exe", daemon),
		// Named, but a link out of the folder.
		releaseFile(releasesign.KindDaemon, releasesign.TargetLinuxARM64, "escape", secret))

	t.Run("manifest", func(t *testing.T) {
		r := getRelease(t, srv, http.MethodGet, "/v1/releases/manifest", nil)
		if r.status != http.StatusOK || !bytes.Equal(r.body, env) {
			t.Fatalf("GET /v1/releases/manifest = %d, %d bytes; want 200 and the %d published bytes", r.status, len(r.body), len(env))
		}
		for name, want := range map[string]string{
			"Content-Type":           "application/json",
			"Content-Length":         strconv.Itoa(len(env)),
			"Cache-Control":          "no-store",
			"X-Content-Type-Options": "nosniff",
		} {
			if got := r.header.Get(name); got != want {
				t.Errorf("%s = %q, want %q", name, got, want)
			}
		}
		// The served bytes still open with the key that signed them.
		checked, err := releasesign.Check(r.body, releasesign.NewKeySet(pub))
		if err != nil || checked.Manifest.Version != "0.3.0" {
			t.Errorf("served envelope: %v", err)
		}
		// A new publication is served at once: the folder is read again.
		env2 := publishRelease(t, dir, priv, "0.3.1",
			releaseFile(releasesign.KindDaemon, releasesign.TargetLinuxAMD64, daemonName, daemon),
			releaseFile(releasesign.KindDesktop, releasesign.TargetWindowsAMD64, desktopName, desktop),
			releaseFile(releasesign.KindDaemon, releasesign.TargetWindowsAMD64, "syncsave-0.3.0-windows-amd64.exe", daemon),
			releaseFile(releasesign.KindDaemon, releasesign.TargetLinuxARM64, "escape", secret))
		if r := getRelease(t, srv, http.MethodGet, "/v1/releases/manifest", nil); r.status != http.StatusOK || !bytes.Equal(r.body, env2) {
			t.Errorf("after a new publication: %d, %d bytes", r.status, len(r.body))
		}
		if err := os.WriteFile(filepath.Join(dir, releasesign.ManifestFileName), env, 0o644); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("files", func(t *testing.T) {
		for name, want := range map[string][]byte{daemonName: daemon, desktopName: desktop} {
			r := getRelease(t, srv, http.MethodGet, "/v1/releases/files/"+name, nil)
			if r.status != http.StatusOK || !bytes.Equal(r.body, want) {
				t.Fatalf("GET %s = %d, %q; want 200 and its %d bytes", name, r.status, r.body, len(want))
			}
			for header, value := range map[string]string{
				"Content-Type":           "application/octet-stream",
				"Content-Length":         strconv.Itoa(len(want)),
				"Cache-Control":          "no-store",
				"X-Content-Type-Options": "nosniff",
				"Accept-Ranges":          "bytes",
				"Last-Modified":          "",
			} {
				if got := r.header.Get(header); got != value {
					t.Errorf("%s: %s = %q, want %q", name, header, got, value)
				}
			}
		}
		// No date decides anything (INV-16): If-Modified-Since is ignored.
		r := getRelease(t, srv, http.MethodGet, "/v1/releases/files/"+daemonName,
			map[string]string{"If-Modified-Since": "Fri, 01 Jan 2100 00:00:00 GMT"})
		if r.status != http.StatusOK || !bytes.Equal(r.body, daemon) {
			t.Errorf("with If-Modified-Since: %d, %d bytes", r.status, len(r.body))
		}
	})

	t.Run("range", func(t *testing.T) {
		r := getRelease(t, srv, http.MethodGet, "/v1/releases/files/"+daemonName, map[string]string{"Range": "bytes=4-9"})
		if r.status != http.StatusPartialContent || !bytes.Equal(r.body, daemon[4:10]) {
			t.Fatalf("Range bytes=4-9: %d, %q; want 206 and %q", r.status, r.body, daemon[4:10])
		}
		if got, want := r.header.Get("Content-Range"), "bytes 4-9/"+strconv.Itoa(len(daemon)); got != want {
			t.Errorf("Content-Range = %q, want %q", got, want)
		}
		if got := r.header.Get("Content-Length"); got != "6" {
			t.Errorf("Content-Length = %q, want 6", got)
		}
		// The rest of an interrupted download.
		r = getRelease(t, srv, http.MethodGet, "/v1/releases/files/"+daemonName, map[string]string{"Range": "bytes=10-"})
		if r.status != http.StatusPartialContent || !bytes.Equal(r.body, daemon[10:]) {
			t.Errorf("Range bytes=10-: %d, %q", r.status, r.body)
		}
	})

	t.Run("not found", func(t *testing.T) {
		for _, path := range []string{
			"/v1/releases/files/notes.txt",                        // in the folder, not in the manifest
			"/v1/releases/files/syncsave-0.3.0-windows-amd64.exe", // in the manifest, not in the folder
			"/v1/releases/files/manifest.json",                    // served by its own route only
			"/v1/releases/files/..%2Fsecret",                      // encoded traversal
			"/v1/releases/files/%2E%2E%2Fsecret",
			"/v1/releases/files/..%2F..%2Fsecret",
			"/v1/releases/files/..%5Csecret",
			"/v1/releases/files/%2Fetc%2Fpasswd",
			"/v1/releases/files/.hidden",
		} {
			r := getRelease(t, srv, http.MethodGet, path, nil)
			problem(t, r, http.StatusNotFound, protocol.CodeReleaseNotFound)
			if bytes.Contains(r.body, secret) {
				t.Errorf("%s served the file outside the folder", path)
			}
		}
	})

	t.Run("link out of the folder", func(t *testing.T) {
		if err := os.Symlink(filepath.Join(parent, "secret"), filepath.Join(dir, "escape")); err != nil {
			t.Skipf("cannot make a symbolic link here: %v", err)
		}
		r := getRelease(t, srv, http.MethodGet, "/v1/releases/files/escape", nil)
		problem(t, r, http.StatusNotFound, protocol.CodeReleaseNotFound)
		if bytes.Contains(r.body, secret) {
			t.Error("the file outside the folder was served through a link")
		}
	})

	t.Run("method", func(t *testing.T) {
		for _, path := range []string{"/v1/releases/manifest", "/v1/releases/files/" + daemonName} {
			r := getRelease(t, srv, http.MethodPost, path, nil)
			problem(t, r, http.StatusMethodNotAllowed, protocol.CodeMethodNotAllowed)
			if got := r.header.Get("Allow"); got != "GET" {
				t.Errorf("%s: Allow = %q, want GET", path, got)
			}
		}
	})

	t.Run("sync disabled", func(t *testing.T) {
		// Like every route of /v1, 503 without a blob folder.
		off, err := api.New(api.Options{Releases: releases.New(dir)})
		if err != nil {
			t.Fatal(err)
		}
		offSrv := httptest.NewServer(off)
		t.Cleanup(offSrv.Close)
		problem(t, getRelease(t, offSrv, http.MethodGet, "/v1/releases/manifest", nil), http.StatusServiceUnavailable, protocol.CodeSyncDisabled)
		problem(t, getRelease(t, offSrv, http.MethodGet, "/v1/releases/files/"+daemonName, nil), http.StatusServiceUnavailable, protocol.CodeSyncDisabled)
	})

	t.Run("broken publication", func(t *testing.T) {
		// A manifest.json larger than the bound is a fault of the Service,
		// not an absence.
		big := t.TempDir()
		if err := os.WriteFile(filepath.Join(big, releasesign.ManifestFileName), bytes.Repeat([]byte(" "), releasesign.MaxEnvelopeBytes+1), 0o644); err != nil {
			t.Fatal(err)
		}
		h, err := api.New(api.Options{Store: e.st, Blobs: e.blobs, Releases: releases.New(big)})
		if err != nil {
			t.Fatal(err)
		}
		bigSrv := httptest.NewServer(h)
		t.Cleanup(bigSrv.Close)
		problem(t, getRelease(t, bigSrv, http.MethodGet, "/v1/releases/manifest", nil), http.StatusInternalServerError, protocol.CodeInternalError)
	})
}
