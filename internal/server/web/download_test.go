package web

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/core/releasesign"
	"github.com/roketag33/syncsave/internal/server/releases"
)

var (
	platformPattern  = regexp.MustCompile(`data-platform="([a-z]+)"`)
	fileLinkPattern  = regexp.MustCompile(`href="(/v1/releases/files/[^"]+)"`)
	datePattern      = regexp.MustCompile(`20[0-9]{2}`)
	allPlatforms     = []string{"windows", "mac", "linux", "steamdeck", "muos", "android"}
	platformNames    = map[string]string{"windows": "SyncSave_0.3.0_x64-setup.exe", "mac": "SyncSave-0.3.0-macos.dmg", "linux": "SyncSave_0.3.0_amd64.AppImage", "steamdeck": "SyncSave-0.3.0-decky.zip", "muos": "SyncSave-0.3.0-arm64.muxzip", "android": "SyncSave-0.3.0-android.apk"}
	downloadTestPubl = "0.3.0"
)

// releaseFolder is a releases folder signed by a key made in memory: no
// test depends on the keys embedded in the repository, empty or not.
type releaseFolder struct {
	dir   string
	keys  *releasesign.KeySet
	files []releasesign.File
}

// newReleaseFolder publishes version 0.3.0 with a synthetic file for each of
// the given platforms, and a Daemon alone.
func newReleaseFolder(t *testing.T, ids ...string) *releaseFolder {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	f := &releaseFolder{dir: t.TempDir(), keys: releasesign.NewKeySet(pub)}
	add := func(kind, target, name string) {
		data := bytes.Repeat([]byte(name+"\n"), 5000)
		sum := sha256.Sum256(data)
		f.files = append(f.files, releasesign.File{Kind: kind, Target: target, Name: name, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])})
		if err := os.WriteFile(filepath.Join(f.dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range platforms {
		if slices.Contains(ids, p.ID) {
			add(p.Kind, p.Target, platformNames[p.ID])
		}
	}
	add(releasesign.KindDaemon, releasesign.TargetLinuxAMD64, "syncsave-0.3.0-linux-amd64")
	env, err := releasesign.Sign(releasesign.Manifest{Format: releasesign.ManifestFormat, Version: downloadTestPubl, Files: f.files}, priv)
	if err != nil {
		t.Fatal(err)
	}
	f.write(t, env)
	return f
}

func (f *releaseFolder) write(t *testing.T, env []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, releasesign.ManifestFileName), env, 0o644); err != nil {
		t.Fatal(err)
	}
}

func (f *releaseFolder) file(t *testing.T, name string) releasesign.File {
	t.Helper()
	for _, x := range f.files {
		if x.Name == name {
			return x
		}
	}
	t.Fatalf("no file %s", name)
	return releasesign.File{}
}

// server serves the page of the folder.
func (f *releaseFolder) server(t *testing.T, public bool) *testServer {
	t.Helper()
	return newTestServer(t, func(o *Options) {
		o.Download = &Download{Releases: releases.New(f.dir), Keys: f.keys, Public: public}
	})
}

func matches(re *regexp.Regexp, body string) []string {
	var out []string
	for _, m := range re.FindAllStringSubmatch(body, -1) {
		out = append(out, m[1])
	}
	return out
}

// block returns the part of the page about one platform.
func block(t *testing.T, body, id string) string {
	t.Helper()
	i := strings.Index(body, `data-platform="`+id+`"`)
	if i < 0 {
		t.Fatalf("platform %s is not offered", id)
	}
	rest := body[i+1:]
	if j := strings.Index(rest, `data-platform="`); j >= 0 {
		return rest[:j]
	}
	return rest
}

// checkPage checks what every download page keeps from the public pages:
// no script, no third party, no brand, no Switch emulator, no date.
func checkPage(t *testing.T, name string, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: status %d", name, rec.Code)
	}
	if got := rec.Header().Get("Content-Security-Policy"); got != contentSecurityPolicy {
		t.Errorf("%s: CSP %q", name, got)
	}
	body := text(rec)
	lower := strings.ToLower(body)
	for _, banned := range append([]string{"<script", "<iframe", "style=", "download."}, forbiddenBrandWords...) {
		if strings.Contains(lower, banned) {
			t.Errorf("%s: contains %q", name, banned)
		}
	}
	if found := switchNamesIn(body); len(found) > 0 {
		t.Errorf("%s: names %v", name, found)
	}
	for _, digest := range matches(regexp.MustCompile(`data-download="sha256">([0-9a-f]{64})<`), body) {
		body = strings.ReplaceAll(body, digest, "")
	}
	if d := datePattern.FindString(html2text(body)); d != "" {
		t.Errorf("%s: shows what looks like a date: %q (INV-16)", name, d)
	}
	if n := strings.Count(rec.Body.String(), "<h1"); n != 1 {
		t.Errorf("%s: %d h1", name, n)
	}
}

// E04-REQ-108 to E04-REQ-111, E04-REQ-115, E04-REQ-116, INV-13: in the
// three languages, the version, the four platforms with their link, size,
// SHA-256 and steps, the advice to keep a copy and the SmartScreen alert.
func TestDownloadPage(t *testing.T) {
	f := newReleaseFolder(t, allPlatforms...)
	ts := f.server(t, false)
	for _, lang := range i18n.Languages {
		rec := ts.get("/" + lang + "/download")
		checkPage(t, lang, rec)
		raw, body := rec.Body.String(), text(rec)
		if !strings.Contains(raw, `<html lang="`+lang+`">`) {
			t.Errorf("%s: wrong page language", lang)
		}
		for _, want := range []string{
			ts.cat.T(lang, "download.title"),
			ts.cat.T(lang, "download.version", "version", "0.3.0"),
			ts.cat.T(lang, "download.backup_title"),
			ts.cat.T(lang, "download.backup_body"),
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: %q is missing", lang, want)
			}
		}
		if got := matches(platformPattern, raw); !slices.Equal(got, allPlatforms) {
			t.Fatalf("%s: platforms %v, want %v", lang, got, allPlatforms)
		}
		if n := len(matches(fileLinkPattern, raw)); n != len(allPlatforms) {
			t.Errorf("%s: %d file links, want %d: the Daemon alone is not offered", lang, n, len(allPlatforms))
		}
		for _, p := range platforms {
			part := block(t, body, p.ID)
			file := f.file(t, platformNames[p.ID])
			for _, want := range []string{
				`href="/v1/releases/files/` + file.Name + `"`,
				">" + file.SHA256 + "<",
				ts.cat.T(lang, "download.size", "size", readableSize(ts.cat, lang, file.Size)),
				ts.cat.T(lang, "download."+p.ID+"_action"),
			} {
				if !strings.Contains(part, want) {
					t.Errorf("%s %s: %q is missing", lang, p.ID, want)
				}
			}
			if len(p.StepKeys) < 3 {
				t.Errorf("%s: %d steps", p.ID, len(p.StepKeys))
			}
			for _, key := range p.StepKeys {
				if !strings.Contains(part, "<li>"+ts.cat.T(lang, key)+"</li>") {
					t.Errorf("%s: step %s is missing", lang, key)
				}
			}
			if got := strings.Contains(part, `data-download="smartscreen"`); got != (p.ID == "windows") {
				t.Errorf("%s %s: SmartScreen explained: %v", lang, p.ID, got)
			}
		}
		if !strings.Contains(block(t, body, "mac"), ts.cat.T(lang, "download.gatekeeper_action")) {
			t.Errorf("%s: the refusal of macOS is not explained", lang)
		}
		if !strings.Contains(block(t, body, "windows"), ts.cat.T(lang, "download.smartscreen_action")) {
			t.Errorf("%s: the SmartScreen alert is not explained", lang)
		}
		if strings.Contains(raw, `data-download="none"`) {
			t.Errorf("%s: says that nothing is available", lang)
		}
	}
	if rec := ts.get("/de/download"); rec.Code != http.StatusNotFound {
		t.Errorf("/de/download: status %d, want 404", rec.Code)
	}
}

// Every message of the page is used, so that no step is written in the
// catalogue and forgotten on the page.
func TestDownloadStepsAreAllShown(t *testing.T) {
	cat, err := i18n.Load()
	if err != nil {
		t.Fatal(err)
	}
	shown := map[string]bool{}
	for _, p := range platforms {
		for _, key := range p.StepKeys {
			if !cat.Has(key) {
				t.Errorf("%s has no message", key)
			}
			shown[key] = true
		}
	}
	for _, key := range cat.Keys() {
		if strings.HasPrefix(key, "download.") && strings.Contains(key, "_step_") && !shown[key] {
			t.Errorf("%s is shown on no page", key)
		}
	}
}

// /download leads to the language of the visitor, as /buy; the language
// links stay on the page.
func TestDownloadRootRedirects(t *testing.T) {
	ts := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/download?c=test", nil)
	req.Header.Set("Accept-Language", "es-MX,fr;q=0.5")
	rec := ts.do(req)
	if rec.Code/100 != 3 || rec.Header().Get("Location") != "/es/download?c=test" || rec.Header().Get("Vary") != "Accept-Language" {
		t.Errorf("/download: status %d, headers %v", rec.Code, rec.Header())
	}
	if body := ts.get("/fr/download?c=test").Body.String(); !strings.Contains(body, `href="/en/download?c=test"`) {
		t.Error("the language links leave the download page")
	}
}

// E04-REQ-112: a platform the manifest does not name is not offered.
func TestDownloadWithoutAPlatform(t *testing.T) {
	ts := newReleaseFolder(t, "windows", "linux", "steamdeck").server(t, false)
	for _, lang := range i18n.Languages {
		rec := ts.get("/" + lang + "/download")
		checkPage(t, lang, rec)
		if got := matches(platformPattern, rec.Body.String()); !slices.Equal(got, []string{"windows", "linux", "steamdeck"}) {
			t.Errorf("%s: platforms %v", lang, got)
		}
		if strings.Contains(strings.ToLower(text(rec)), "muos") || strings.Contains(rec.Body.String(), "muxzip") {
			t.Errorf("%s: the page mentions muOS", lang)
		}
	}
	// No Windows installer: no word about SmartScreen.
	rec := newReleaseFolder(t, "linux").server(t, false).get("/en/download")
	if strings.Contains(rec.Body.String(), `data-download="smartscreen"`) {
		t.Error("SmartScreen is explained without a Windows installer")
	}
}

// E04-REQ-113: a file absent from the folder, or without the size of the
// manifest, is not offered; the page still answers 200 and the log says
// which file.
func TestDownloadWithoutAFile(t *testing.T) {
	f := newReleaseFolder(t, allPlatforms...)
	ts := f.server(t, false)
	linux := filepath.Join(f.dir, platformNames["linux"])
	muos := filepath.Join(f.dir, platformNames["muos"])
	if err := os.Remove(linux); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(muos, 10); err != nil {
		t.Fatal(err)
	}
	rec := ts.get("/fr/download")
	checkPage(t, "two files missing", rec)
	if got := matches(platformPattern, rec.Body.String()); !slices.Equal(got, []string{"windows", "mac", "steamdeck", "android"}) {
		t.Errorf("platforms %v, want windows, mac, steamdeck and android", got)
	}
	if logs := ts.logs.String(); !strings.Contains(logs, platformNames["linux"]) || strings.Contains(logs, filepath.Base(f.dir)+string(filepath.Separator)) {
		t.Errorf("log = %s", logs)
	}

	// No file at all: the version, and no dead link.
	for _, id := range []string{"windows", "mac", "steamdeck", "android"} {
		if err := os.Remove(filepath.Join(f.dir, platformNames[id])); err != nil {
			t.Fatal(err)
		}
	}
	rec = ts.get("/fr/download")
	checkPage(t, "no file", rec)
	if !strings.Contains(text(rec), ts.cat.T("fr", "download.no_file")) || !strings.Contains(rec.Body.String(), `href="/fr#waitlist"`) ||
		len(matches(fileLinkPattern, rec.Body.String())) != 0 {
		t.Errorf("page without any file:\n%s", rec.Body.String())
	}
}

type brokenReleases struct{ err error }

func (b brokenReleases) Published(context.Context, *releasesign.KeySet) (releases.Published, error) {
	return releases.Published{}, b.err
}

// E04-REQ-114: without a manifest signed by a key of the Service, the page
// says that no version is available and leads to the waitlist; it shows
// nothing of the manifest.
func TestDownloadWithoutAVersion(t *testing.T) {
	signed := newReleaseFolder(t, allPlatforms...)
	other := newReleaseFolder(t, allPlatforms...)

	tampered := newReleaseFolder(t, allPlatforms...)
	raw, err := os.ReadFile(filepath.Join(tampered.dir, releasesign.ManifestFileName))
	if err != nil {
		t.Fatal(err)
	}
	var env map[string]string
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	// The first character of a base64 signature: another valid signature
	// that matches nothing.
	first := "A"
	if strings.HasPrefix(env["signature"], "A") {
		first = "B"
	}
	env["signature"] = first + env["signature"][1:]
	if raw, err = json.Marshal(env); err != nil {
		t.Fatal(err)
	}
	tampered.write(t, raw)

	cases := map[string]struct {
		download *Download
		code     string // logged
	}{
		"not configured":  {nil, ""},
		"no folder":       {&Download{Keys: signed.keys}, ""},
		"empty folder":    {&Download{Releases: releases.New(t.TempDir()), Keys: signed.keys}, ""},
		"wrong signature": {&Download{Releases: releases.New(tampered.dir), Keys: tampered.keys}, releasesign.CodeInvalidSignature},
		"unknown key":     {&Download{Releases: releases.New(signed.dir), Keys: other.keys}, releasesign.CodeUntrustedKey},
		"no key":          {&Download{Releases: releases.New(signed.dir), Keys: releasesign.NewKeySet()}, releasesign.CodeNoTrustedKey},
		"nil keys":        {&Download{Releases: releases.New(signed.dir)}, releasesign.CodeNoTrustedKey},
		"disk error":      {&Download{Releases: brokenReleases{errors.New("releases: read: input/output error")}, Keys: signed.keys}, "input/output error"},
	}
	for name, c := range cases {
		ts := newTestServer(t, func(o *Options) { o.Download = c.download })
		for _, lang := range i18n.Languages {
			rec := ts.get("/" + lang + "/download?c=test")
			checkPage(t, name+" "+lang, rec)
			body := text(rec)
			if !strings.Contains(body, ts.cat.T(lang, "download.none")) || !strings.Contains(body, `href="/`+lang+`?c=test#waitlist"`) {
				t.Errorf("%s %s: no word about the absence of a version, or no link to the waitlist", name, lang)
			}
			if strings.Contains(body, "/v1/releases") || strings.Contains(body, "0.3.0") || len(matches(platformPattern, body)) != 0 {
				t.Errorf("%s %s: the page shows something of the manifest", name, lang)
			}
		}
		if logs := ts.logs.String(); !strings.Contains(logs, c.code) || (c.code == "" && strings.Contains(logs, `"level":"WARN"`)) {
			t.Errorf("%s: log lacks %q, or warns about nothing: %s", name, c.code, logs)
		}
	}
	// The home page has the anchor the link leads to.
	if !strings.Contains(newTestServer(t).get("/en").Body.String(), `id="waitlist"`) {
		t.Error("the home page has no #waitlist")
	}
}

// E04-REQ-117, E04-REQ-118: not announced, the page carries noindex and no
// other page leads to it.
func TestDownloadPageIsNotAnnounced(t *testing.T) {
	f := newReleaseFolder(t, allPlatforms...)
	for name, ts := range map[string]*testServer{
		"with a version":    f.server(t, false),
		"without a version": newTestServer(t),
	} {
		for _, lang := range i18n.Languages {
			if !strings.Contains(ts.get("/"+lang+"/download").Body.String(), `<meta name="robots" content="noindex">`) {
				t.Errorf("%s, %s: no noindex", name, lang)
			}
		}
		for page, r := range renderAll(t, ts) {
			if strings.Contains(r.body, "/download") {
				t.Errorf("%s: %s leads to the download page", name, page)
			}
			if strings.Contains(r.body, "noindex") {
				t.Errorf("%s: %s carries noindex", name, page)
			}
		}
	}
}

// E04-REQ-119, E04-REQ-120: announced, the home page leads to it and it may
// be indexed.
func TestDownloadPageIsAnnounced(t *testing.T) {
	ts := newReleaseFolder(t, allPlatforms...).server(t, true)
	for _, lang := range i18n.Languages {
		home := ts.get("/" + lang + "?c=test")
		if !strings.Contains(home.Body.String(), `href="/`+lang+`/download?c=test"`) || !strings.Contains(text(home), ts.cat.T(lang, "download.cta")) {
			t.Errorf("%s: the home page does not lead to the download page", lang)
		}
		rec := ts.get("/" + lang + "/download")
		checkPage(t, lang, rec)
		if strings.Contains(rec.Body.String(), "noindex") {
			t.Errorf("%s: the announced page carries noindex", lang)
		}
	}
}

func TestReadableSize(t *testing.T) {
	cat, err := i18n.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		size       int64
		en, fr, es string
	}{
		{1, "0.1 kB", "0,1 ko", "0,1 kB"},
		{1_000, "1 kB", "1 ko", "1 kB"},
		{999_949, "999.9 kB", "999,9 ko", "999,9 kB"},
		{999_950, "1 MB", "1 Mo", "1 MB"},
		{84_321_000, "84.3 MB", "84,3 Mo", "84,3 MB"},
		{1_234_567_890, "1.2 GB", "1,2 Go", "1,2 GB"},
		{releasesign.MaxFileBytes, "2.1 GB", "2,1 Go", "2,1 GB"},
	} {
		for lang, want := range map[string]string{"en": c.en, "fr": c.fr, "es": c.es} {
			if got := readableSize(cat, lang, c.size); got != want {
				t.Errorf("readableSize(%s, %d) = %q, want %q", lang, c.size, got, want)
			}
		}
	}
}
