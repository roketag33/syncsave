package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/catalogtest"
	"github.com/roketag33/syncsave/internal/core/catalogsign"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/blob/fsblob"
	"github.com/roketag33/syncsave/internal/server/pgtest"
	"github.com/roketag33/syncsave/internal/server/store"
)

// trustKeys makes publish-catalog trust only the given key for one test.
func trustKeys(t *testing.T, keys *catalogsign.KeySet) {
	t.Helper()
	old := catalogKeys
	catalogKeys = func() (*catalogsign.KeySet, error) { return keys, nil }
	t.Cleanup(func() { catalogKeys = old })
}

func publish(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(append([]string{"admin", "publish-catalog"}, args...), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// refusedWith checks that stderr holds one RFC 9457 problem line.
func refusedWith(t *testing.T, name string, code int, stderr string, status int, want string) {
	t.Helper()
	if code != 1 {
		t.Errorf("%s: exit code %d, want 1", name, code)
	}
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	if len(lines) != 1 {
		t.Errorf("%s: stderr is not one line:\n%s", name, stderr)
		return
	}
	var p protocol.Problem
	if err := json.Unmarshal([]byte(lines[0]), &p); err != nil {
		t.Errorf("%s: stderr %q is not a problem: %v", name, lines[0], err)
		return
	}
	if p.Status != status || p.Code != want || p.Type != "about:blank" || p.Title != http.StatusText(status) {
		t.Errorf("%s: problem %+v, want %d %s", name, p, status, want)
	}
}

// E03-REQ-05, E03-REQ-06: a well signed catalogue is kept and served to the
// enrolled Devices; a badly signed one is an RFC 9457 problem on stderr,
// exit code 1, and nothing is kept.
func TestAdminPublishCatalog(t *testing.T) {
	dbURL := pgtest.NewDatabase(t)
	t.Setenv("SYNCSAVE_DATABASE_URL", dbURL)
	t.Setenv("SYNCSAVE_DATABASE_URL_FILE", "")
	ctx := context.Background()
	pub, priv := catalogtest.NewKey(t)
	trustKeys(t, catalogsign.NewKeySet(pub))

	dir := t.TempDir()
	env := catalogtest.Sign(t, catalogtest.Catalog(t, 2, catalogtest.AddSampleFork), priv)
	file := filepath.Join(dir, "signed.json")
	if err := os.WriteFile(file, env, 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := publish(t, "--file", file)
	if code != 0 {
		t.Fatalf("publish: exit code %d; stderr %s", code, errOut)
	}
	if field(t, out, "catalog_version") != "2" || field(t, out, "key_id") != catalogsign.KeyID(pub) || !strings.Contains(out, "\npublished\n") {
		t.Errorf("publish output:\n%s", out)
	}

	// Served byte for byte by GET /v1/catalog to an enrolled Device.
	st, err := store.Open(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	blobs, err := fsblob.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h, err := api.New(api.Options{Store: st, Blobs: blobs, Catalogs: st})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	token, digest := api.NewDeviceToken()
	if _, err := st.EnrollDevice(ctx, store.NewDevice{Name: "PC", TokenSHA256: digest[:]}); err != nil {
		t.Fatal(err)
	}
	served := func() (int, []byte) {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/catalog", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, b
	}
	if status, body := served(); status != http.StatusOK || !bytes.Equal(body, env) {
		t.Fatalf("GET /v1/catalog = %d, %d bytes; want the published envelope", status, len(body))
	}

	// The same envelope from standard input: success without change.
	stdin = bytes.NewReader(env)
	t.Cleanup(func() { stdin = os.Stdin })
	code, out, errOut = publish(t, "--file", "-")
	if code != 0 || !strings.Contains(out, "already published") {
		t.Errorf("replay: exit code %d, stdout %q, stderr %q", code, out, errOut)
	}

	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	refused := map[string]struct {
		env    []byte
		status int
		code   string
	}{
		"bad signature": {catalogtest.Tamper(catalogtest.Sign(t, catalogtest.Catalog(t, 3), priv)), 422, catalogsign.CodeInvalidSignature},
		"older version": {catalogtest.Sign(t, catalogtest.Catalog(t, 1), priv), 409, protocol.CodeCatalogNotNewer},
		"nand/system": {catalogtest.Sign(t, catalogtest.Catalog(t, 3, catalogtest.Edit("eden", func(a map[string]any) {
			a["save_layout"] = "nand/system/save/{profile}/{title_id}"
		})), priv), 422, catalogsign.CodeInvalidCatalog},
		"not an envelope": {[]byte("catalogue"), 400, catalogsign.CodeInvalidEnvelope},
	}
	for name, c := range refused {
		code, out, errOut := publish(t, "--file", write("refused.json", c.env))
		refusedWith(t, name, code, errOut, c.status, c.code)
		if out != "" {
			t.Errorf("%s: stdout %q", name, out)
		}
	}
	if status, body := served(); status != http.StatusOK || !bytes.Equal(body, env) {
		t.Errorf("after the refusals: %d; the published catalogue changed", status)
	}

	// E03-REQ-12: once version 3 is published, the envelope of version 2
	// published before is refused, not "already published" with code 0.
	if code, _, errOut := publish(t, "--file", write("v3-first.json", catalogtest.Sign(t, catalogtest.Catalog(t, 3), priv))); code != 0 {
		t.Fatalf("publish v3: exit code %d; stderr %s", code, errOut)
	}
	code, out, errOut = publish(t, "--file", file)
	refusedWith(t, "older envelope published again", code, errOut, 409, protocol.CodeCatalogNotNewer)
	if out != "" {
		t.Errorf("older envelope published again: stdout %q", out)
	}

	// AD-09: with the keys embedded in the binary (none today), a catalogue
	// signed by a test key is refused.
	catalogKeys = catalogsign.EmbeddedKeys
	code, _, errOut = publish(t, "--file", write("v3.json", catalogtest.Sign(t, catalogtest.Catalog(t, 3), priv)))
	embedded, err := catalogsign.EmbeddedKeys()
	if err != nil {
		t.Fatal(err)
	}
	if embedded.Len() == 0 {
		refusedWith(t, "embedded keys", code, errOut, 422, catalogsign.CodeNoTrustedKey)
	} else {
		refusedWith(t, "embedded keys", code, errOut, 422, catalogsign.CodeUntrustedKey)
	}

	if code, _, _ := publish(t); code != 2 {
		t.Errorf("missing --file: exit code %d, want 2", code)
	}
	if code, _, _ := publish(t, "--file", filepath.Join(dir, "none.json")); code != 1 {
		t.Errorf("missing file: exit code %d, want 1", code)
	}
}

// AD-09: the Service only checks catalogue signatures; no code of the
// Service signs a catalogue, parses a private key or writes a PEM private
// key itself. AD-15 (story 7.2): the one private key the Service holds is
// the licence signing key, loaded by core/licence from a Docker secret; only
// the files listed in licenceKeyFiles may name an ed25519.PrivateKey.
func TestServiceReadsNoPrivateKey(t *testing.T) {
	forbidden := []string{"catalogsign.Sign", "ParsePKCS8PrivateKey", "PRIVATE KEY"}
	licenceKeyFiles := map[string]bool{
		"licence.go": false, // serve and admin licence keygen
		filepath.Join("..", "..", "internal", "server", "api", "api.go"): false, // Options.LicenceKey
	}
	checked := 0
	for _, root := range []string{".", filepath.Join("..", "..", "internal", "server")} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			checked++
			for _, word := range forbidden {
				if bytes.Contains(data, []byte(word)) {
					t.Errorf("%s contains %q: the Service must never read a private key", path, word)
				}
			}
			if _, licenceFile := licenceKeyFiles[path]; licenceFile {
				licenceKeyFiles[path] = true
			} else if bytes.Contains(data, []byte("ed25519.PrivateKey")) {
				t.Errorf("%s contains ed25519.PrivateKey: only the licence signing key may be held, in %v", path, licenceKeyFiles)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if checked < 10 {
		t.Fatalf("only %d Go files checked: wrong roots", checked)
	}
	for path, seen := range licenceKeyFiles {
		if !seen {
			t.Errorf("%s was not checked: update licenceKeyFiles", path)
		}
	}
}
