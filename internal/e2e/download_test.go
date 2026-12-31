package e2e

// Verify of story 4.7 with the real Service: a release signed by a test key
// is shown by the download page in the three languages, and each link of
// the page gives the bytes whose size and SHA-256 the page and the manifest
// announce. Synthetic files only.

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/core/releasesign"
	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/blob/fsblob"
	"github.com/roketag33/syncsave/internal/server/pgtest"
	"github.com/roketag33/syncsave/internal/server/releases"
	"github.com/roketag33/syncsave/internal/server/store"
	"github.com/roketag33/syncsave/internal/server/web"
)

func TestE2EDownloadPageLinksGiveTheAnnouncedFiles(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, pgtest.NewDatabase(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	blobs, err := fsblob.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	content := map[string][]byte{}
	m := releasesign.Manifest{Format: releasesign.ManifestFormat, Version: "0.3.0"}
	for _, f := range [][3]string{
		{releasesign.KindDesktop, releasesign.TargetWindowsAMD64, "SyncSave_0.3.0_x64-setup.exe"},
		{releasesign.KindDesktop, releasesign.TargetLinuxAMD64, "SyncSave_0.3.0_amd64.AppImage"},
		{releasesign.KindDecky, releasesign.TargetLinuxAMD64, "SyncSave-0.3.0-decky.zip"},
		{releasesign.KindMuOS, releasesign.TargetLinuxARM64, "SyncSave-0.3.0-arm64.muxzip"},
		{releasesign.KindAndroid, releasesign.TargetAndroidARM64, "SyncSave-0.3.0-android.apk"},
	} {
		data := bytes.Repeat([]byte("synthetic "+f[2]), 1000)
		sum := sha256.Sum256(data)
		content[f[2]] = data
		m.Files = append(m.Files, releasesign.File{Kind: f[0], Target: f[1], Name: f[2], Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])})
		if err := os.WriteFile(filepath.Join(dir, f[2]), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	env, err := releasesign.Sign(m, priv)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, releasesign.ManifestFileName), env, 0o644); err != nil {
		t.Fatal(err)
	}

	_, licenceKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	published := releases.New(dir)
	sync, err := api.New(api.Options{Store: st, Blobs: blobs, Catalogs: st, GameBindings: st, LicenceKey: licenceKey, Releases: published})
	if err != nil {
		t.Fatal(err)
	}
	cat, err := i18n.Load()
	if err != nil {
		t.Fatal(err)
	}
	pages, err := web.New(web.Options{Store: st, Catalog: cat,
		Download: &web.Download{Releases: published, Keys: releasesign.NewKeySet(pub)}})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/v1/", sync)
	mux.Handle("/", pages)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	get := func(path string) []byte {
		t.Helper()
		resp, err := srv.Client().Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: %d, %v", path, resp.StatusCode, err)
		}
		return b
	}

	link := regexp.MustCompile(`href="(/v1/releases/files/([^"]+))"`)
	digest := regexp.MustCompile(`data-download="sha256">([0-9a-f]{64})<`)
	for _, lang := range i18n.Languages {
		page := string(get("/" + lang + "/download"))
		if !strings.Contains(page, cat.T(lang, "download.version", "version", "0.3.0")) {
			t.Errorf("%s: the version is missing", lang)
		}
		links, digests := link.FindAllStringSubmatch(page, -1), digest.FindAllStringSubmatch(page, -1)
		if len(links) != 5 || len(digests) != 5 {
			t.Fatalf("%s: %d links and %d digests, want 5 and 5", lang, len(links), len(digests))
		}
		for i, l := range links {
			got := get(l[1])
			sum := sha256.Sum256(got)
			if !bytes.Equal(got, content[l[2]]) || hex.EncodeToString(sum[:]) != digests[i][1] {
				t.Errorf("%s: %s does not give the announced file", lang, l[1])
			}
		}
	}
	// The envelope stays served byte for byte.
	if got := get("/v1/releases/manifest"); !bytes.Equal(got, env) {
		t.Error("the published envelope is not served as it is")
	}
}
