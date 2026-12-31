package releasesign_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/core/catalogsign"
	"github.com/roketag33/syncsave/internal/core/releasesign"
)

// newKey makes a key pair in memory: no private key is in the repository.
func newKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func wantCode(t *testing.T, name string, err error, code string) {
	t.Helper()
	if got := releasesign.CodeOf(err); got != code {
		t.Errorf("%s: code %q (%v), want %q", name, got, err, code)
	}
}

func fileOf(kind, target, name string, data []byte) releasesign.File {
	sum := sha256.Sum256(data)
	return releasesign.File{Kind: kind, Target: target, Name: name, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}
}

// manifest names two files, out of the order of their names.
func manifest() releasesign.Manifest {
	return releasesign.Manifest{
		Format: releasesign.ManifestFormat, Version: "1.2.3",
		Files: []releasesign.File{
			fileOf(releasesign.KindDesktop, releasesign.TargetWindowsAMD64, "syncsave-setup.exe", []byte("installer")),
			fileOf(releasesign.KindDaemon, releasesign.TargetLinuxAMD64, "syncsave-linux-amd64", []byte("daemon")),
		},
	}
}

// fields decodes an envelope into its four fields.
func fields(t *testing.T, env []byte) map[string]string {
	t.Helper()
	var e map[string]string
	if err := json.Unmarshal(env, &e); err != nil {
		t.Fatal(err)
	}
	return e
}

func encode(t *testing.T, e map[string]string) []byte {
	t.Helper()
	out, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSignThenCheck(t *testing.T) {
	pub, priv := newKey(t)
	m := manifest()
	env, err := releasesign.Sign(m, priv)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(env, []byte("\n")) {
		t.Error("the envelope does not end with a newline")
	}
	e := fields(t, env)
	if e["format"] != releasesign.EnvelopeFormat || e["key_id"] != releasesign.KeyID(pub) || len(e) != 4 {
		t.Errorf("envelope fields = %v", e)
	}
	c, err := releasesign.Check(env, releasesign.NewKeySet(pub))
	if err != nil {
		t.Fatal(err)
	}
	if c.KeyID != releasesign.KeyID(pub) || c.Manifest.Version != "1.2.3" || len(c.Manifest.Files) != 2 {
		t.Errorf("checked = %+v", c)
	}
	// The files are sorted by name; the raw bytes are the canonical ones.
	if c.Manifest.Files[0].Name != "syncsave-linux-amd64" || c.Manifest.Files[1].Name != "syncsave-setup.exe" {
		t.Errorf("files not sorted by name: %+v", c.Manifest.Files)
	}
	canonical, err := releasesign.Canonical(m)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(c.Raw, canonical) {
		t.Errorf("raw manifest %s, want %s", c.Raw, canonical)
	}
	want := `{"format":"syncsave-release-manifest-v1","version":"1.2.3","files":[` +
		`{"kind":"daemon","target":"linux-amd64","name":"syncsave-linux-amd64","size":6,"sha256":"` + c.Manifest.Files[0].SHA256 + `"},` +
		`{"kind":"desktop","target":"windows-amd64","name":"syncsave-setup.exe","size":9,"sha256":"` + c.Manifest.Files[1].SHA256 + `"}]}`
	if string(canonical) != want {
		t.Errorf("canonical = %s\nwant        %s", canonical, want)
	}
	// Signing twice gives the same envelope: no date, no randomness.
	again, err := releasesign.Sign(m, priv)
	if err != nil || !bytes.Equal(again, env) {
		t.Errorf("a second signature differs: %v", err)
	}
	if f, ok := c.Manifest.Lookup(releasesign.KindDaemon, releasesign.TargetLinuxAMD64); !ok || f.Name != "syncsave-linux-amd64" {
		t.Errorf("Lookup = %+v, %v", f, ok)
	}
	if _, ok := c.Manifest.Lookup(releasesign.KindDaemon, releasesign.TargetWindowsAMD64); ok {
		t.Error("Lookup found a file the manifest does not name")
	}
	if f, ok := c.Manifest.Named("syncsave-setup.exe"); !ok || f.Kind != releasesign.KindDesktop {
		t.Errorf("Named = %+v, %v", f, ok)
	}
	peeked, err := releasesign.PeekManifest(env)
	if err != nil || peeked.Version != "1.2.3" {
		t.Errorf("PeekManifest = %+v, %v", peeked, err)
	}
}

// The key id is the one of package catalogsign, so that release-tool
// recognises a key of the catalogue.
func TestKeyIDMatchesCatalogue(t *testing.T) {
	pub, _ := newKey(t)
	id := releasesign.KeyID(pub)
	if id != catalogsign.KeyID(pub) || len(id) != 16 || strings.ToLower(id) != id {
		t.Errorf("KeyID = %q, catalogsign gives %q", id, catalogsign.KeyID(pub))
	}
}

func TestOpenRefusals(t *testing.T) {
	pub, priv := newKey(t)
	other, otherPriv := newKey(t)
	keys := releasesign.NewKeySet(pub)
	env, err := releasesign.Sign(manifest(), priv)
	if err != nil {
		t.Fatal(err)
	}
	e := fields(t, env)
	raw, err := base64.StdEncoding.DecodeString(e["manifest"])
	if err != nil {
		t.Fatal(err)
	}
	with := func(key, value string) []byte {
		c := map[string]string{}
		for k, v := range e {
			c[k] = v
		}
		c[key] = value
		return encode(t, c)
	}
	byOther, err := releasesign.Sign(manifest(), otherPriv)
	if err != nil {
		t.Fatal(err)
	}
	changed := bytes.Replace(raw, []byte("1.2.3"), []byte("1.2.4"), 1)
	// A signature of the manifest bytes without the prefix: another use.
	bare := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, raw))

	cases := []struct {
		name string
		env  []byte
		keys *releasesign.KeySet
		code string
	}{
		{"empty", nil, keys, releasesign.CodeInvalidManifest},
		{"not an object", []byte(`[]`), keys, releasesign.CodeInvalidManifest},
		{"too large", append(bytes.Repeat([]byte(" "), releasesign.MaxEnvelopeBytes), env...), keys, releasesign.CodeInvalidManifest},
		{"trailing data", append(bytes.Clone(env), []byte("{}")...), keys, releasesign.CodeInvalidManifest},
		{"unknown field", with("note", "x"), keys, releasesign.CodeInvalidManifest},
		{"catalogue format", with("format", "syncsave-signed-catalog-v1"), keys, releasesign.CodeInvalidManifest},
		{"no key id", with("key_id", ""), keys, releasesign.CodeInvalidManifest},
		{"manifest not base64", with("manifest", "***"), keys, releasesign.CodeInvalidManifest},
		{"signature too short", with("signature", base64.StdEncoding.EncodeToString([]byte("short"))), keys, releasesign.CodeInvalidManifest},
		{"no trusted key", env, releasesign.NewKeySet(), releasesign.CodeNoTrustedKey},
		{"nil key set", env, nil, releasesign.CodeNoTrustedKey},
		{"unknown key", byOther, keys, releasesign.CodeUntrustedKey},
		{"key id of another trusted key", with("key_id", releasesign.KeyID(other)), releasesign.NewKeySet(pub, other), releasesign.CodeInvalidSignature},
		{"manifest changed", with("manifest", base64.StdEncoding.EncodeToString(changed)), keys, releasesign.CodeInvalidSignature},
		{"signature without the prefix", with("signature", bare), keys, releasesign.CodeInvalidSignature},
	}
	for _, c := range cases {
		_, err := releasesign.Open(c.env, c.keys)
		wantCode(t, c.name, err, c.code)
		if err != nil && strings.Contains(err.Error(), base64.StdEncoding.EncodeToString(pub)) {
			t.Errorf("%s: the error names a key: %v", c.name, err)
		}
	}
}

// A signed manifest that breaks a rule is refused after its signature.
func TestCheckRefusesInvalidManifest(t *testing.T) {
	pub, priv := newKey(t)
	keys := releasesign.NewKeySet(pub)
	signRaw := func(raw []byte) []byte { return signByHand(t, raw, priv) }
	good, err := releasesign.Canonical(manifest())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := releasesign.Check(signRaw(good), keys); err != nil {
		t.Fatalf("a manifest signed by hand is refused: %v", err)
	}
	for name, raw := range map[string]string{
		"not json":        `nope`,
		"unknown field":   strings.Replace(string(good), `"version"`, `"date":"2026-12-09","version"`, 1),
		"version with v":  strings.Replace(string(good), `"1.2.3"`, `"v1.2.3"`, 1),
		"pre-release":     strings.Replace(string(good), `"1.2.3"`, `"1.2.3-dev"`, 1),
		"no files":        `{"format":"syncsave-release-manifest-v1","version":"1.2.3","files":[]}`,
		"catalogue doc":   `{"format":"syncsave-catalog-v1","version":"1.2.3","files":[]}`,
		"trailing object": string(good) + `{}`,
	} {
		_, err := releasesign.Check(signRaw([]byte(raw)), keys)
		wantCode(t, name, err, releasesign.CodeInvalidManifest)
		if _, err := releasesign.PeekManifest(signRaw([]byte(raw))); releasesign.CodeOf(err) != releasesign.CodeInvalidManifest {
			t.Errorf("%s: PeekManifest = %v", name, err)
		}
	}
}

func TestValidate(t *testing.T) {
	if err := manifest().Validate(); err != nil {
		t.Fatalf("valid manifest refused: %v", err)
	}
	edit := func(f func(m *releasesign.Manifest)) releasesign.Manifest {
		m := manifest()
		m.Files = append([]releasesign.File(nil), m.Files...)
		f(&m)
		return m
	}
	many := make([]releasesign.File, releasesign.MaxFiles+1)
	cases := map[string]releasesign.Manifest{
		"format":         edit(func(m *releasesign.Manifest) { m.Format = "syncsave-catalog-v1" }),
		"version 1.2":    edit(func(m *releasesign.Manifest) { m.Version = "1.2" }),
		"leading zero":   edit(func(m *releasesign.Manifest) { m.Version = "1.02.3" }),
		"build metadata": edit(func(m *releasesign.Manifest) { m.Version = "1.2.3+abc" }),
		"no file":        edit(func(m *releasesign.Manifest) { m.Files = nil }),
		"too many files": edit(func(m *releasesign.Manifest) { m.Files = many }),
		"path in name":   edit(func(m *releasesign.Manifest) { m.Files[0].Name = "../syncsave" }),
		"slash in name":  edit(func(m *releasesign.Manifest) { m.Files[0].Name = "bin/syncsave" }),
		"envelope name":  edit(func(m *releasesign.Manifest) { m.Files[0].Name = releasesign.ManifestFileName }),
		"dot first":      edit(func(m *releasesign.Manifest) { m.Files[0].Name = ".hidden" }),
		"long name":      edit(func(m *releasesign.Manifest) { m.Files[0].Name = strings.Repeat("a", 129) }),
		"empty file":     edit(func(m *releasesign.Manifest) { m.Files[0].Size = 0 }),
		"too large":      edit(func(m *releasesign.Manifest) { m.Files[0].Size = releasesign.MaxFileBytes + 1 }),
		"upper digest":   edit(func(m *releasesign.Manifest) { m.Files[0].SHA256 = strings.ToUpper(m.Files[0].SHA256) }),
		"short digest":   edit(func(m *releasesign.Manifest) { m.Files[0].SHA256 = m.Files[0].SHA256[:63] }),
		"same name":      edit(func(m *releasesign.Manifest) { m.Files[1].Name = m.Files[0].Name }),
		"same pair": edit(func(m *releasesign.Manifest) {
			m.Files[1].Kind, m.Files[1].Target = m.Files[0].Kind, m.Files[0].Target
		}),
	}
	for name, m := range cases {
		if err := m.Validate(); err == nil {
			t.Errorf("%s: manifest accepted", name)
		}
		if _, err := releasesign.Canonical(m); err == nil {
			t.Errorf("%s: Canonical accepted it", name)
		}
	}
	_, priv := newKey(t)
	if _, err := releasesign.Sign(cases["path in name"], priv); err == nil {
		t.Error("Sign accepted an invalid manifest")
	}
	if _, err := releasesign.Sign(manifest(), priv[:10]); err == nil {
		t.Error("Sign accepted a short private key")
	}
	if !releasesign.ValidFileName(strings.Repeat("a", 128)) || !releasesign.ValidFileName("SyncSave_0.1.0-x64-setup.exe") {
		t.Error("a valid file name is refused")
	}
}

// TestValidateMuOS: story 6.4, E06-REQ-67. The muOS package is a kind of
// its own, beside the Daemon of the same target.
func TestValidateMuOS(t *testing.T) {
	m := manifest()
	m.Files = append(m.Files,
		fileOf(releasesign.KindMuOS, releasesign.TargetLinuxARM64, "SyncSave-1.2.3-arm64.muxzip", []byte("package")),
		fileOf(releasesign.KindDaemon, releasesign.TargetLinuxARM64, "syncsave-linux-arm64", []byte("daemon arm64")))
	if err := m.Validate(); err != nil {
		t.Fatalf("manifest with a muOS package refused: %v", err)
	}
	if f, ok := m.Lookup(releasesign.KindMuOS, releasesign.TargetLinuxARM64); !ok || f.Name != "SyncSave-1.2.3-arm64.muxzip" {
		t.Errorf("Lookup(muos) = %+v, %v", f, ok)
	}
	m.Files = append(m.Files, fileOf(releasesign.KindMuOS, releasesign.TargetLinuxARM64, "other.muxzip", []byte("x")))
	if err := m.Validate(); err == nil {
		t.Error("two muOS packages for linux-arm64 accepted")
	}
}

func TestVerify(t *testing.T) {
	data := []byte("the binary of a release")
	f := fileOf(releasesign.KindDaemon, releasesign.TargetLinuxAMD64, "syncsave", data)
	var out bytes.Buffer
	if err := releasesign.Verify(bytes.NewReader(data), f, &out); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), data) {
		t.Errorf("written %q", out.Bytes())
	}
	if err := releasesign.Verify(bytes.NewReader(data), f, nil); err != nil {
		t.Errorf("without a writer: %v", err)
	}
	changed := bytes.Clone(data)
	changed[0] ^= 1
	wantCode(t, "one byte changed", releasesign.Verify(bytes.NewReader(changed), f, nil), releasesign.CodeDigestMismatch)
	wantCode(t, "truncated", releasesign.Verify(bytes.NewReader(data[:len(data)-1]), f, nil), releasesign.CodeSizeMismatch)
	// A longer stream is read up to one byte past the size, no further.
	long := &countingReader{r: bytes.NewReader(append(bytes.Clone(data), bytes.Repeat([]byte("x"), 4096)...))}
	wantCode(t, "longer", releasesign.Verify(long, f, nil), releasesign.CodeSizeMismatch)
	if long.n > f.Size+1 {
		t.Errorf("read %d bytes, want at most %d", long.n, f.Size+1)
	}
	readErr := errors.New("connection reset")
	if err := releasesign.Verify(failingReader{readErr}, f, nil); !errors.Is(err, readErr) {
		t.Errorf("a read error gives %v", err)
	}
}

type countingReader struct {
	r *bytes.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

type failingReader struct{ err error }

func (f failingReader) Read([]byte) (int, error) { return 0, f.err }

// INV-16: versions are ordered by semantic version precedence only.
func TestCompareVersions(t *testing.T) {
	ordered := []string{
		"0.1.0-0", "0.1.0-1", "0.1.0-alpha", "0.1.0-alpha.1", "0.1.0-alpha.beta", "0.1.0-beta",
		"0.1.0-beta.2", "0.1.0-beta.11", "0.1.0-dev", "0.1.0-rc.1", "0.1.0", "0.1.1", "0.2.0", "0.10.0", "1.0.0", "10.0.0",
	}
	for i := range ordered {
		for j := range ordered {
			c, err := releasesign.CompareStrings(ordered[i], ordered[j])
			if err != nil {
				t.Fatal(err)
			}
			want := 0
			switch {
			case i < j:
				want = -1
			case i > j:
				want = 1
			}
			if c != want {
				t.Errorf("Compare(%s, %s) = %d, want %d", ordered[i], ordered[j], c, want)
			}
		}
	}
	if c, err := releasesign.CompareStrings("0.1.0+build.5", "0.1.0+other"); err != nil || c != 0 {
		t.Errorf("build metadata counted: %d, %v", c, err)
	}
	for _, bad := range []string{"", "dev", "1", "1.2", "1.2.3.4", "v1.2.3", "01.2.3", "1.2.3-", "1.2.3-01", "1.2.3-a..b", "1.2.3+", "1.2.3-é", "1.-2.3", " 1.2.3"} {
		if _, err := releasesign.ParseVersion(bad); err == nil {
			t.Errorf("ParseVersion(%q) accepted", bad)
		}
	}
	if v, err := releasesign.ParseVersion("1.2.3-rc.1+abc"); err != nil || v.Major != 1 || v.Minor != 2 || v.Patch != 3 || len(v.Pre) != 2 {
		t.Errorf("ParseVersion = %+v, %v", v, err)
	}
	for v, want := range map[string]bool{"0.1.0": true, "10.20.30": true, "0.1.0-dev": false, "0.1.0+b": false, "0.01.0": false} {
		if got := releasesign.ValidReleaseVersion(v); got != want {
			t.Errorf("ValidReleaseVersion(%q) = %v, want %v", v, got, want)
		}
	}
}

func TestParseKeys(t *testing.T) {
	pub, _ := newKey(t)
	other, _ := newKey(t)
	entry := func(p ed25519.PublicKey) string {
		return `{"key_id":"` + releasesign.KeyID(p) + `","public_key":"` + base64.StdEncoding.EncodeToString(p) + `","note":"test"}`
	}
	doc := func(entries ...string) []byte {
		return []byte(`{"format":"syncsave-release-keys-v1","keys":[` + strings.Join(entries, ",") + `]}`)
	}
	s, err := releasesign.ParseKeys(doc(entry(pub), entry(other)))
	if err != nil {
		t.Fatal(err)
	}
	if s.Len() != 2 || len(s.IDs()) != 2 || s.IDs()[0] > s.IDs()[1] {
		t.Errorf("IDs = %v", s.IDs())
	}
	if s, err := releasesign.ParseKeys(doc()); err != nil || s.Len() != 0 {
		t.Errorf("an empty list gives %v, %v", s, err)
	}
	wrongID := `{"key_id":"` + releasesign.KeyID(other) + `","public_key":"` + base64.StdEncoding.EncodeToString(pub) + `"}`
	for name, data := range map[string][]byte{
		"catalogue format": []byte(`{"format":"syncsave-catalog-keys-v1","keys":[]}`),
		"unknown field":    []byte(`{"format":"syncsave-release-keys-v1","keys":[],"x":1}`),
		"short key":        doc(`{"key_id":"0000000000000000","public_key":"AAAA"}`),
		"wrong key id":     doc(wrongID),
		"listed twice":     doc(entry(pub), entry(pub)),
		"not an object":    []byte(`[]`),
	} {
		if _, err := releasesign.ParseKeys(data); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	var nilSet *releasesign.KeySet
	if nilSet.Len() != 0 || nilSet.IDs() != nil {
		t.Error("a nil set is not empty")
	}
	if releasesign.NewKeySet(pub[:10]).Len() != 0 {
		t.Error("a short key was kept")
	}
}

// E04-REQ-34: the keys embedded in the repository parse; none is a key of
// the catalogue.
func TestEmbeddedKeys(t *testing.T) {
	dist, err := releasesign.EmbeddedKeys()
	if err != nil {
		t.Fatal(err)
	}
	cat, err := catalogsign.EmbeddedKeys()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range dist.IDs() {
		for _, c := range cat.IDs() {
			if id == c {
				t.Errorf("key %s is trusted for both the distribution and the catalogue", id)
			}
		}
	}
}

// signByHand signs the bytes of a manifest as they are, without the checks
// of Sign: what a later release-tool, which knows more kinds, publishes.
func signByHand(t *testing.T, raw []byte, priv ed25519.PrivateKey) []byte {
	t.Helper()
	msg := append([]byte(releasesign.EnvelopeFormat+"\n"), raw...)
	return encode(t, map[string]string{
		"format": releasesign.EnvelopeFormat, "key_id": releasesign.KeyID(priv.Public().(ed25519.PublicKey)),
		"manifest":  base64.StdEncoding.EncodeToString(raw),
		"signature": base64.StdEncoding.EncodeToString(ed25519.Sign(priv, msg)),
	})
}

// with returns the manifest of this test with one more file.
func with(f releasesign.File) releasesign.Manifest {
	m := manifest()
	m.Files = append(m.Files, f)
	return m
}

func checkByHand(t *testing.T, m releasesign.Manifest) (*releasesign.Checked, error) {
	t.Helper()
	pub, priv := newKey(t)
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	env := signByHand(t, raw, priv)
	c, err := releasesign.Check(env, releasesign.NewKeySet(pub))
	// The Service reads the names it may serve with the same rules.
	if _, perr := releasesign.PeekManifest(env); (perr == nil) != (err == nil) {
		t.Errorf("Check = %v, PeekManifest = %v", err, perr)
	}
	return c, err
}

// E04-REQ-121: the Decky plugin is a kind of its own.
func TestDeckyKind(t *testing.T) {
	pub, priv := newKey(t)
	env, err := releasesign.Sign(with(fileOf(releasesign.KindDecky, releasesign.TargetLinuxAMD64, "SyncSave-1.2.3-decky.zip", []byte("plugin"))), priv)
	if err != nil {
		t.Fatal(err)
	}
	c, err := releasesign.Check(env, releasesign.NewKeySet(pub))
	if err != nil {
		t.Fatal(err)
	}
	if f, ok := c.Manifest.Lookup("decky", "linux-amd64"); !ok || f.Name != "SyncSave-1.2.3-decky.zip" {
		t.Errorf("Lookup(decky) = %+v, %v", f, ok)
	}
}

// E04-REQ-122: a reader accepts a well-formed kind or target it does not
// know, and still finds the files it knows. E04-REQ-124: signing refuses it.
func TestUnknownKindAndTarget(t *testing.T) {
	_, priv := newKey(t)
	long := "a" + strings.Repeat("9", 31)
	for name, f := range map[string]releasesign.File{
		"kind and target": fileOf("ios", "ios-arm64", "SyncSave-1.2.3.ipa", []byte("ipa")),
		"kind":            fileOf("flatpak", releasesign.TargetLinuxAMD64, "SyncSave.flatpak", []byte("x")),
		"target":          fileOf(releasesign.KindDaemon, "darwin-arm64", "syncsave-darwin", []byte("x")),
		"one letter":      fileOf("a", "b", "x", []byte("x")),
		"32 characters":   fileOf(long, long, "y", []byte("x")),
		"trailing hyphen": fileOf("a-", "b-", "z", []byte("x")),
	} {
		m := with(f)
		c, err := checkByHand(t, m)
		if err != nil {
			t.Errorf("%s: refused: %v", name, err)
			continue
		}
		if got, ok := c.Manifest.Lookup(releasesign.KindDaemon, releasesign.TargetLinuxAMD64); !ok || got.Name != "syncsave-linux-amd64" {
			t.Errorf("%s: the known file is lost: %+v", name, got)
		}
		if got, ok := c.Manifest.Named(f.Name); !ok || got.Kind != f.Kind {
			t.Errorf("%s: the Service cannot serve %s", name, f.Name)
		}
		if _, err := releasesign.Sign(m, priv); err == nil {
			t.Errorf("%s: Sign accepted it", name)
		}
	}
	// The other rules hold for an ignored file too.
	ipa := func() releasesign.File { return fileOf("ios", "ios-arm64", "a.ipa", []byte("x")) }
	for name, edit := range map[string]func(f *releasesign.File){
		"name":          func(f *releasesign.File) { f.Name = "../a.ipa" },
		"name in use":   func(f *releasesign.File) { f.Name = "syncsave-linux-amd64" },
		"size":          func(f *releasesign.File) { f.Size = 0 },
		"size too much": func(f *releasesign.File) { f.Size = releasesign.MaxFileBytes + 1 },
		"sha256":        func(f *releasesign.File) { f.SHA256 = "00" },
	} {
		f := ipa()
		edit(&f)
		_, err := checkByHand(t, with(f))
		wantCode(t, name, err, releasesign.CodeInvalidManifest)
	}
	twice := with(ipa())
	second := ipa()
	second.Name = "b.ipa"
	twice.Files = append(twice.Files, second)
	_, err := checkByHand(t, twice)
	wantCode(t, "same unknown pair twice", err, releasesign.CodeInvalidManifest)
}

// E04-REQ-123: a kind or a target that is not well-formed refuses the
// manifest.
func TestMalformedKindOrTarget(t *testing.T) {
	for name, label := range map[string]string{
		"empty":          "",
		"upper case":     "Android",
		"33 characters":  strings.Repeat("a", 33),
		"digit first":    "3ds",
		"hyphen first":   "-android",
		"underscore":     "android_arm64",
		"space":          "android arm64",
		"slash":          "android/arm64",
		"accent":         "\u00e9cran",
		"trailing break": "android\n",
	} {
		_, err := checkByHand(t, with(fileOf(label, releasesign.TargetLinuxAMD64, "x", []byte("x"))))
		wantCode(t, "kind "+name, err, releasesign.CodeInvalidManifest)
		_, err = checkByHand(t, with(fileOf(releasesign.KindDaemon, label, "x", []byte("x"))))
		wantCode(t, "target "+name, err, releasesign.CodeInvalidManifest)
	}
}

// E10-REQ-64: the APK of the Android application is a file of a release.
func TestAndroidFileIsSigned(t *testing.T) {
	pub, priv := newKey(t)
	apk := fileOf(releasesign.KindAndroid, releasesign.TargetAndroidARM64, "SyncSave-1.2.3-android.apk", []byte("apk"))
	env, err := releasesign.Sign(with(apk), priv)
	if err != nil {
		t.Fatal(err)
	}
	c, err := releasesign.Check(env, releasesign.NewKeySet(pub))
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := c.Manifest.Lookup("android", "android-arm64"); !ok || got != apk {
		t.Errorf("android file: %+v", got)
	}
}
