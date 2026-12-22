package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/core/catalogsign"
	"github.com/roketag33/syncsave/internal/core/releasesign"
)

type result struct {
	code           int
	stdout, stderr string
}

func runTool(args ...string) result {
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return result{code, stdout.String(), stderr.String()}
}

// keyDir returns a temporary folder outside every Git repository. The
// temporary folder of the test runners is outside the checkout; a test
// that runs where it is not skips rather than writing a key there.
func keyDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if insideGitRepository(dir) {
		t.Skip("the temporary folder is inside a Git repository")
	}
	return dir
}

var publicKeyLine = regexp.MustCompile(`(?m)^public_key: (\S+)$`)

// keygenAt runs keygen and returns the public key it printed.
func keygenAt(t *testing.T, out string) ed25519.PublicKey {
	t.Helper()
	r := runTool("keygen", "--out", out)
	if r.code != 0 {
		t.Fatalf("keygen: code %d, stderr %s", r.code, r.stderr)
	}
	m := publicKeyLine.FindStringSubmatch(r.stdout)
	if m == nil {
		t.Fatalf("keygen printed no public key:\n%s", r.stdout)
	}
	raw, err := base64.StdEncoding.DecodeString(m[1])
	if err != nil || len(raw) != ed25519.PublicKeySize {
		t.Fatalf("public key %q", m[1])
	}
	return raw
}

// newKey makes a key pair in memory and writes its private key, as keygen
// does, to a temporary folder outside every Git repository.
func newKey(t *testing.T) (ed25519.PublicKey, string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(keyDir(t), "k.pem")
	if err := os.WriteFile(name, pem.EncodeToMemory(&pem.Block{Type: pemType, Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return pub, name
}

// binary is a fake binary of a release.
type binary struct {
	kind, target, name string
	content            []byte
}

// binaries returns the binaries of the tests: their names sort in another
// order than the one given, so that the canonical order is exercised.
func binaries() []binary {
	return []binary{
		{"daemon", "linux-amd64", "syncsave-0.3.0-linux-amd64", []byte("daemon for linux, version 0.3.0\n")},
		{"desktop", "windows-amd64", "SyncSave_0.3.0_x64-setup.exe", []byte("installer for windows\x00\x01\x02\xff")},
	}
}

// writeFile writes a file, making its folder.
func writeFile(t *testing.T, name string, content []byte) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, content, 0o644); err != nil {
		t.Fatal(err)
	}
	return name
}

// fileArgs writes the binaries into dir/build and returns their --file
// arguments.
func fileArgs(t *testing.T, dir string, bins []binary) []string {
	t.Helper()
	var args []string
	for _, b := range bins {
		p := writeFile(t, filepath.Join(dir, "build", b.name), b.content)
		args = append(args, "--file", b.kind+":"+b.target+":"+p)
	}
	return args
}

// signArgs returns the arguments of sign.
func signArgs(key, version, out string, files []string, extra ...string) []string {
	args := append([]string{"sign", "--key", key, "--version", version, "--out", out}, files...)
	return append(args, extra...)
}

// entries returns the names in a folder.
func entries(t *testing.T, dir string) []string {
	t.Helper()
	list, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range list {
		names = append(names, e.Name())
	}
	return names
}

// absent fails the test when name exists.
func absent(t *testing.T, name, what string) {
	t.Helper()
	if _, err := os.Lstat(name); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s: something is left at %s (%v)", what, name, err)
	}
}

// writeCatalogKeys writes a list of catalogue keys (catalogsign format) and
// returns its path.
func writeCatalogKeys(t *testing.T, name string, pubs ...ed25519.PublicKey) string {
	t.Helper()
	type entry struct {
		KeyID     string `json:"key_id"`
		PublicKey string `json:"public_key"`
	}
	doc := struct {
		Format string  `json:"format"`
		Keys   []entry `json:"keys"`
	}{Format: catalogsign.KeysFormat, Keys: []entry{}}
	for _, p := range pubs {
		doc.Keys = append(doc.Keys, entry{KeyID: catalogsign.KeyID(p), PublicKey: base64.StdEncoding.EncodeToString(p)})
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return writeFile(t, name, raw)
}

// E04-REQ-28: keygen writes a PKCS#8 PEM private key readable by its owner
// only, and prints its key id, its public key and the entry of
// packaging/keys/distribution.json.
func TestKeygenWritesKeyAndPrintsEntry(t *testing.T) {
	out := filepath.Join(keyDir(t), "k.pem")
	r := runTool("keygen", "--out", out)
	if r.code != 0 {
		t.Fatalf("code %d, stderr %s", r.code, r.stderr)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(raw)
	if block == nil || block.Type != "PRIVATE KEY" {
		t.Fatalf("not a PEM private key:\n%s", raw)
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	priv, ok := key.(ed25519.PrivateKey)
	if !ok {
		t.Fatalf("key of type %T", key)
	}
	pub := priv.Public().(ed25519.PublicKey)
	b64 := base64.StdEncoding.EncodeToString(pub)
	// The CI reads these two lines: their prefixes are a contract.
	if !regexp.MustCompile(`(?m)^key_id: `+releasesign.KeyID(pub)+`$`).MatchString(r.stdout) ||
		!regexp.MustCompile(`(?m)^public_key: `+regexp.QuoteMeta(b64)+`$`).MatchString(r.stdout) {
		t.Errorf("stdout lacks the key id or the public key lines:\n%s", r.stdout)
	}
	if strings.Contains(r.stdout, base64.StdEncoding.EncodeToString(priv.Seed())) || strings.Contains(r.stdout, "PRIVATE KEY") {
		t.Error("the private key reached the output")
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(out)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("mode %v, want 0600", fi.Mode().Perm())
		}
	}
	// The printed entry, on one line, is a valid entry of
	// packaging/keys/distribution.json.
	var entry string
	for _, line := range strings.Split(r.stdout, "\n") {
		if strings.HasPrefix(line, "{") {
			entry = line
		}
	}
	if !strings.Contains(entry, "distribution signing key") {
		t.Errorf("entry %q has no note", entry)
	}
	keys, err := releasesign.ParseKeys([]byte(`{"format": "` + releasesign.KeysFormat + `", "keys": [` + entry + `]}`))
	if err != nil || keys.Len() != 1 || keys.IDs()[0] != releasesign.KeyID(pub) {
		t.Errorf("printed entry %q: %v", entry, err)
	}
}

// E04-REQ-28: no key is written inside a Git repository or worktree.
func TestKeygenRefusesARepositoryPath(t *testing.T) {
	for _, gitEntry := range []string{"folder", "file"} {
		root := keyDir(t)
		git := filepath.Join(root, ".git")
		var err error
		if gitEntry == "folder" {
			err = os.Mkdir(git, 0o755)
		} else {
			err = os.WriteFile(git, []byte("gitdir: elsewhere\n"), 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
		sub := filepath.Join(root, "a", "b")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, dir := range []string{root, sub} {
			out := filepath.Join(dir, "k.pem")
			r := runTool("keygen", "--out", out)
			if r.code != 1 || !strings.Contains(r.stderr, "Git repository") {
				t.Errorf(".git %s, key in %s: code %d, stderr %s", gitEntry, dir, r.code, r.stderr)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Errorf(".git %s: a key was written in %s", gitEntry, dir)
			}
		}
	}

	// A folder outside every repository, reached through a symbolic link that
	// points into a repository, is refused too.
	t.Run("symbolic link", func(t *testing.T) {
		repo := keyDir(t)
		if err := os.Mkdir(filepath.Join(repo, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(repo, "keys-here")
		if err := os.Mkdir(target, 0o755); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(keyDir(t), "link")
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("cannot make a symbolic link here: %v", err)
		}
		r := runTool("keygen", "--out", filepath.Join(link, "k.pem"))
		if r.code != 1 || !strings.Contains(r.stderr, "Git repository") {
			t.Errorf("key through a link into a repository: code %d, stderr %s", r.code, r.stderr)
		}
		if _, err := os.Stat(filepath.Join(target, "k.pem")); !os.IsNotExist(err) {
			t.Error("a key was written in the repository through the link")
		}
	})
}

func TestKeygenRefusesAnExistingFile(t *testing.T) {
	dir := keyDir(t)
	out := filepath.Join(dir, "k.pem")
	if err := os.WriteFile(out, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := runTool("keygen", "--out", out); r.code != 1 || !strings.Contains(r.stderr, "already exists") {
		t.Errorf("existing file: code %d, stderr %s", r.code, r.stderr)
	}
	if raw, _ := os.ReadFile(out); string(raw) != "keep me" {
		t.Errorf("the existing file was changed: %q", raw)
	}
	missing := filepath.Join(dir, "nope", "k.pem")
	if r := runTool("keygen", "--out", missing); r.code != 1 {
		t.Errorf("missing folder: code %d", r.code)
	}
	if r := runTool("keygen"); r.code != 2 {
		t.Errorf("no --out: code %d", r.code)
	}
}

// E04-REQ-28: sign writes a release folder whose envelope opens with the
// public key and whose binaries match the manifest; verify accepts it with
// that public key.
func TestSignThenVerify(t *testing.T) {
	dir := keyDir(t)
	keyFile := filepath.Join(dir, "k.pem")
	pub := keygenAt(t, keyFile)
	b64 := base64.StdEncoding.EncodeToString(pub)
	bins := binaries()
	files := fileArgs(t, dir, bins)
	out := filepath.Join(dir, "release")

	r := runTool(signArgs(keyFile, "0.3.0", out, files)...)
	if r.code != 0 {
		t.Fatalf("sign: code %d, stderr %s", r.code, r.stderr)
	}
	for _, want := range []string{"version: 0.3.0", "key_id: " + releasesign.KeyID(pub)} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("sign output lacks %q:\n%s", want, r.stdout)
		}
	}
	if strings.Contains(r.stdout, "PRIVATE KEY") || strings.Contains(r.stdout+r.stderr, keyFile) {
		t.Errorf("sign output names the private key or its file:\n%s%s", r.stdout, r.stderr)
	}

	env, err := os.ReadFile(filepath.Join(out, releasesign.ManifestFileName))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := releasesign.Check(env, releasesign.NewKeySet(pub))
	if err != nil {
		t.Fatalf("the envelope does not open with its public key: %v", err)
	}
	if checked.KeyID != releasesign.KeyID(pub) || checked.Manifest.Version != "0.3.0" || len(checked.Manifest.Files) != len(bins) {
		t.Errorf("manifest %+v, key %s", checked.Manifest, checked.KeyID)
	}
	for _, b := range bins {
		f, ok := checked.Manifest.Named(b.name)
		sum := sha256.Sum256(b.content)
		if !ok || f.Kind != b.kind || f.Target != b.target || f.Size != int64(len(b.content)) || f.SHA256 != hex.EncodeToString(sum[:]) {
			t.Errorf("%s: manifest entry %+v (found %v)", b.name, f, ok)
		}
		got, err := os.ReadFile(filepath.Join(out, b.name))
		if err != nil || !bytes.Equal(got, b.content) {
			t.Errorf("%s: the copy differs from the binary (%v)", b.name, err)
		}
		line := "file: " + b.kind + " " + b.target + " " + b.name + " "
		if !strings.Contains(r.stdout, line) {
			t.Errorf("sign output lacks %q:\n%s", line, r.stdout)
		}
	}
	// The folder holds the binaries and the envelope, nothing else.
	want := []string{releasesign.ManifestFileName}
	for _, b := range bins {
		want = append(want, b.name)
	}
	slices.Sort(want)
	if got := entries(t, out); !slices.Equal(got, want) {
		t.Errorf("release folder holds %v, want %v", got, want)
	}

	r = runTool("verify", "--dir", out, "--public-key", b64)
	if r.code != 0 {
		t.Fatalf("verify: code %d, stderr %s", r.code, r.stderr)
	}
	for _, want := range []string{"version: 0.3.0", "key_id: " + releasesign.KeyID(pub), "file: daemon linux-amd64 syncsave-0.3.0-linux-amd64 "} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("verify output lacks %q:\n%s", want, r.stdout)
		}
	}
	// The embedded keys do not hold this test key: none at all, or the key
	// the CI writes before it builds the packages.
	if r := runTool("verify", "--dir", out); r.code != 1 ||
		!(strings.Contains(r.stderr, releasesign.CodeNoTrustedKey) || strings.Contains(r.stderr, releasesign.CodeUntrustedKey)) {
		t.Errorf("verify with the embedded keys: code %d, stderr %s", r.code, r.stderr)
	}
	if r := runTool("verify", "--dir", out, "--public-key", "short"); r.code != 2 {
		t.Errorf("bad --public-key: code %d", r.code)
	}

	// A folder that exists and is empty receives the release too.
	empty := filepath.Join(dir, "empty")
	if err := os.Mkdir(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	if r := runTool(signArgs(keyFile, "0.3.1", empty, files)...); r.code != 0 {
		t.Fatalf("sign into an empty folder: code %d, stderr %s", r.code, r.stderr)
	}
	if r := runTool("verify", "--dir", empty, "--public-key", b64); r.code != 0 || !strings.Contains(r.stdout, "version: 0.3.1") {
		t.Errorf("verify of the second release: code %d, stderr %s", r.code, r.stderr)
	}
}

// Story 6.4, E06-REQ-67: the muOS package of the console enters the signed
// manifest with kind muos and target linux-arm64, its size and its
// SHA-256, beside the Daemon of the same target; verify accepts it.
func TestSignMuOSPackage(t *testing.T) {
	dir := keyDir(t)
	keyFile := filepath.Join(dir, "k.pem")
	pub := keygenAt(t, keyFile)
	bins := []binary{
		{"muos", "linux-arm64", "SyncSave-0.3.0-arm64.muxzip", []byte("PK\x03\x04 a muOS package")},
		{"daemon", "linux-arm64", "syncsave-0.3.0-linux-arm64", []byte("daemon for arm64")},
	}
	out := filepath.Join(dir, "release")
	if r := runTool(signArgs(keyFile, "0.3.0", out, fileArgs(t, dir, bins))...); r.code != 0 {
		t.Fatalf("sign: code %d, stderr %s", r.code, r.stderr)
	}
	env, err := os.ReadFile(filepath.Join(out, releasesign.ManifestFileName))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := releasesign.Check(env, releasesign.NewKeySet(pub))
	if err != nil {
		t.Fatalf("the envelope does not open with its public key: %v", err)
	}
	f, ok := checked.Manifest.Lookup(releasesign.KindMuOS, releasesign.TargetLinuxARM64)
	sum := sha256.Sum256(bins[0].content)
	if !ok || f.Name != bins[0].name || f.Size != int64(len(bins[0].content)) || f.SHA256 != hex.EncodeToString(sum[:]) {
		t.Errorf("muOS entry %+v (found %v)", f, ok)
	}
	r := runTool("verify", "--dir", out, "--public-key", base64.StdEncoding.EncodeToString(pub))
	if r.code != 0 || !strings.Contains(r.stdout, "file: muos linux-arm64 SyncSave-0.3.0-arm64.muxzip ") {
		t.Errorf("verify: code %d, stdout %s, stderr %s", r.code, r.stdout, r.stderr)
	}
}

// Story 4.7, E04-REQ-121: the Decky plugin enters the signed manifest with
// kind decky and target linux-amd64; verify accepts it.
func TestSignDeckyPlugin(t *testing.T) {
	dir := keyDir(t)
	keyFile := filepath.Join(dir, "k.pem")
	pub := keygenAt(t, keyFile)
	bins := []binary{
		{"decky", "linux-amd64", "SyncSave-0.3.0-decky.zip", []byte("PK a Decky plugin")},
		{"desktop", "linux-amd64", "SyncSave_0.3.0_amd64.AppImage", []byte("an AppImage")},
	}
	out := filepath.Join(dir, "release")
	if r := runTool(signArgs(keyFile, "0.3.0", out, fileArgs(t, dir, bins))...); r.code != 0 {
		t.Fatalf("sign: code %d, stderr %s", r.code, r.stderr)
	}
	r := runTool("verify", "--dir", out, "--public-key", base64.StdEncoding.EncodeToString(pub))
	if r.code != 0 || !strings.Contains(r.stdout, "file: decky linux-amd64 SyncSave-0.3.0-decky.zip ") {
		t.Errorf("verify: code %d, stdout %s, stderr %s", r.code, r.stdout, r.stderr)
	}
}

// E04-REQ-29: sign refuses a key of the catalogue, whether embedded in the
// binary or listed by --catalog-keys; it writes nothing and its message
// names neither the key file nor the key.
func TestSignRefusesACatalogueKey(t *testing.T) {
	dir := keyDir(t)
	pub, keyFile := newKey(t)
	files := fileArgs(t, dir, binaries())
	out := filepath.Join(dir, "release")
	empty := filepath.Join(dir, "empty")
	if err := os.Mkdir(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	refused := func(what string, r result) {
		t.Helper()
		if r.code != 1 || !strings.Contains(r.stderr, "catalogue") || !strings.Contains(r.stderr, "nothing was written") {
			t.Errorf("%s: code %d, stderr %s", what, r.code, r.stderr)
		}
		if strings.Contains(r.stderr, keyFile) || strings.Contains(r.stderr, base64.StdEncoding.EncodeToString(pub)) {
			t.Errorf("%s: the message names the key file or the key: %s", what, r.stderr)
		}
		absent(t, out, what)
		if got := entries(t, empty); len(got) != 0 {
			t.Errorf("%s: the empty folder now holds %v", what, got)
		}
	}

	old := catalogKeys
	t.Cleanup(func() { catalogKeys = old })

	// Listed among the catalogue keys embedded in the binary.
	catalogKeys = func() (*catalogsign.KeySet, error) { return catalogsign.NewKeySet(pub), nil }
	refused("embedded catalogue key", runTool(signArgs(keyFile, "0.3.0", out, files)...))
	refused("embedded catalogue key, empty folder", runTool(signArgs(keyFile, "0.3.0", empty, files)...))

	// Listed in --catalog-keys.
	catalogKeys = func() (*catalogsign.KeySet, error) { return catalogsign.NewKeySet(), nil }
	other, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	list := writeCatalogKeys(t, filepath.Join(dir, "with.json"), other, pub)
	refused("--catalog-keys", runTool(signArgs(keyFile, "0.3.0", out, files, "--catalog-keys", list)...))
	refused("--catalog-keys, empty folder", runTool(signArgs(keyFile, "0.3.0", empty, files, "--catalog-keys", list)...))

	// A list that is not a list of catalogue keys is refused.
	bad := writeFile(t, filepath.Join(dir, "bad.json"), []byte(`{"format":"`+releasesign.KeysFormat+`","keys":[]}`))
	if r := runTool(signArgs(keyFile, "0.3.0", out, files, "--catalog-keys", bad)...); r.code != 1 {
		t.Errorf("--catalog-keys in another format: code %d, stderr %s", r.code, r.stderr)
	}
	absent(t, out, "--catalog-keys in another format")
	if r := runTool(signArgs(keyFile, "0.3.0", out, files, "--catalog-keys", filepath.Join(dir, "none.json"))...); r.code != 1 {
		t.Errorf("missing --catalog-keys: code %d", r.code)
	}
	absent(t, out, "missing --catalog-keys")

	// A list without this key lets it sign.
	without := writeCatalogKeys(t, filepath.Join(dir, "without.json"), other)
	if r := runTool(signArgs(keyFile, "0.3.0", out, files, "--catalog-keys", without)...); r.code != 0 {
		t.Errorf("a key outside the catalogue keys: code %d, stderr %s", r.code, r.stderr)
	}
}

// sign writes only into a new or empty folder.
func TestSignRefusesAFolderInUse(t *testing.T) {
	dir := keyDir(t)
	_, keyFile := newKey(t)
	files := fileArgs(t, dir, binaries())

	full := filepath.Join(dir, "full")
	writeFile(t, filepath.Join(full, "keep"), []byte("keep me"))
	if r := runTool(signArgs(keyFile, "0.3.0", full, files)...); r.code != 1 || !strings.Contains(r.stderr, "not empty") {
		t.Errorf("folder not empty: code %d, stderr %s", r.code, r.stderr)
	}
	if got := entries(t, full); !slices.Equal(got, []string{"keep"}) {
		t.Errorf("the folder now holds %v", got)
	}
	if raw, _ := os.ReadFile(filepath.Join(full, "keep")); string(raw) != "keep me" {
		t.Errorf("the file of the folder was changed: %q", raw)
	}

	file := writeFile(t, filepath.Join(dir, "file"), []byte("a file"))
	if r := runTool(signArgs(keyFile, "0.3.0", file, files)...); r.code != 1 {
		t.Errorf("--out names a file: code %d, stderr %s", r.code, r.stderr)
	}
	if raw, _ := os.ReadFile(file); string(raw) != "a file" {
		t.Errorf("the file was changed: %q", raw)
	}

	orphan := filepath.Join(dir, "nope", "release")
	if r := runTool(signArgs(keyFile, "0.3.0", orphan, files)...); r.code != 1 {
		t.Errorf("missing parent folder: code %d, stderr %s", r.code, r.stderr)
	}
	absent(t, filepath.Join(dir, "nope"), "missing parent folder")
}

// sign refuses a bad version, a bad binary or an invalid manifest, and
// writes nothing.
func TestSignRefusesBadInput(t *testing.T) {
	dir := keyDir(t)
	_, keyFile := newKey(t)
	src := filepath.Join(dir, "build")
	good := writeFile(t, filepath.Join(src, "syncsave-0.3.0-linux-amd64"), []byte("daemon"))
	other := writeFile(t, filepath.Join(src, "syncsave-0.3.0-linux-amd64-bis"), []byte("other daemon"))
	empty := writeFile(t, filepath.Join(src, "empty-file"), nil)
	spaced := writeFile(t, filepath.Join(src, "bad name"), []byte("x"))
	hidden := writeFile(t, filepath.Join(src, ".hidden"), []byte("x"))
	manifest := writeFile(t, filepath.Join(src, releasesign.ManifestFileName), []byte("x"))
	lower := writeFile(t, filepath.Join(src, "a", "syncsave-linux"), []byte("x"))
	upper := writeFile(t, filepath.Join(src, "b", "SYNCSAVE-LINUX"), []byte("y"))
	daemon := "daemon:linux-amd64:"
	out := filepath.Join(dir, "release")

	cases := map[string]struct {
		version string
		files   []string
	}{
		"version with a prefix":     {"v0.3.0", []string{daemon + good}},
		"version without patch":     {"0.3", []string{daemon + good}},
		"version with a leading 0":  {"0.03.0", []string{daemon + good}},
		"pre-release version":       {"0.3.0-rc.1", []string{daemon + good}},
		"version with build":        {"0.3.0+abc", []string{daemon + good}},
		"missing binary":            {"0.3.0", []string{daemon + filepath.Join(src, "absent")}},
		"empty binary":              {"0.3.0", []string{daemon + empty}},
		"folder as binary":          {"0.3.0", []string{daemon + src}},
		"name with a space":         {"0.3.0", []string{daemon + spaced}},
		"name with a leading dot":   {"0.3.0", []string{daemon + hidden}},
		"name of the envelope":      {"0.3.0", []string{daemon + manifest}},
		"unknown kind":              {"0.3.0", []string{"tool:linux-amd64:" + good}},
		"unknown target":            {"0.3.0", []string{"daemon:darwin-arm64:" + good}},
		"well-formed unknown kind":  {"0.3.0", []string{daemon + good, "android:android-arm64:" + other}},
		"same kind and target":      {"0.3.0", []string{daemon + good, daemon + other}},
		"same name twice":           {"0.3.0", []string{daemon + good, "desktop:linux-amd64:" + good}},
		"names that differ by case": {"0.3.0", []string{daemon + lower, "desktop:linux-amd64:" + upper}},
	}
	for name, c := range cases {
		args := []string{"sign", "--key", keyFile, "--version", c.version, "--out", out}
		for _, f := range c.files {
			args = append(args, "--file", f)
		}
		r := runTool(args...)
		if r.code != 1 || !strings.Contains(r.stderr, "nothing was written") {
			t.Errorf("%s: code %d, stderr %s", name, r.code, r.stderr)
		}
		absent(t, out, name)
	}

	notKey := writeFile(t, filepath.Join(dir, "not-a-key.pem"), []byte("not a key"))
	for name, key := range map[string]string{"not a key": notKey, "missing key": filepath.Join(dir, "none.pem")} {
		if r := runTool(signArgs(key, "0.3.0", out, []string{"--file", daemon + good})...); r.code != 1 {
			t.Errorf("%s: code %d, stderr %s", name, r.code, r.stderr)
		}
		absent(t, out, name)
	}
}

// A binary changed between its check and its copy is refused, and sign
// removes every file it wrote, then the folder it made.
func TestSignRemovesWhatItWroteWhenACopyFails(t *testing.T) {
	dir := keyDir(t)
	_, keyFile := newKey(t)
	bins := binaries()
	files := fileArgs(t, dir, bins)
	// The binary copied last (copies follow the order of the names) changes:
	// the others are already written when its copy fails.
	last := bins[0]
	for _, b := range bins {
		if b.name > last.name {
			last = b
		}
	}
	source := filepath.Join(dir, "build", last.name)
	changed := bytes.Clone(last.content)
	changed[0] ^= 0x01

	old := beforeWrite
	t.Cleanup(func() { beforeWrite = old })
	beforeWrite = func() {
		if err := os.WriteFile(source, changed, 0o644); err != nil {
			t.Error(err)
		}
	}

	out := filepath.Join(dir, "release")
	r := runTool(signArgs(keyFile, "0.3.0", out, files)...)
	if r.code != 1 || !strings.Contains(r.stderr, "nothing was kept") || !strings.Contains(r.stderr, releasesign.CodeDigestMismatch) {
		t.Errorf("binary changed during the copy: code %d, stderr %s", r.code, r.stderr)
	}
	absent(t, out, "failed copy")

	// An existing empty folder stays, empty. The binary is first given back
	// its bytes, which beforeWrite changes again.
	writeFile(t, source, last.content)
	empty := filepath.Join(dir, "empty")
	if err := os.Mkdir(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	if r := runTool(signArgs(keyFile, "0.3.0", empty, files)...); r.code != 1 {
		t.Errorf("failed copy into an empty folder: code %d, stderr %s", r.code, r.stderr)
	}
	if got := entries(t, empty); len(got) != 0 {
		t.Errorf("the empty folder now holds %v", got)
	}
}

// tamperManifest changes one byte of the signed manifest: version 0.3.0
// becomes 0.4.0.
func tamperManifest(t *testing.T, env []byte) []byte {
	t.Helper()
	var m map[string]string
	if err := json.Unmarshal(env, &m); err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(m["manifest"])
	if err != nil {
		t.Fatal(err)
	}
	i := bytes.Index(raw, []byte(`"version":"0.3.0"`))
	if i < 0 {
		t.Fatalf("no version 0.3.0 in %s", raw)
	}
	raw[i+len(`"version":"0.`)] = '4'
	m["manifest"] = base64.StdEncoding.EncodeToString(raw)
	out, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(out, '\n')
}

// tamperSignature changes one byte of the signature.
func tamperSignature(t *testing.T, env []byte) []byte {
	t.Helper()
	var m map[string]string
	if err := json.Unmarshal(env, &m); err != nil {
		t.Fatal(err)
	}
	sig, err := base64.StdEncoding.DecodeString(m["signature"])
	if err != nil || len(sig) == 0 {
		t.Fatalf("signature: %v", err)
	}
	sig[len(sig)/2] ^= 0x01
	m["signature"] = base64.StdEncoding.EncodeToString(sig)
	out, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(out, '\n')
}

// E04-REQ-28, E04-REQ-32: verify refuses a changed binary, a truncated or
// longer one, and an envelope changed by one byte.
func TestVerifyRefusesAChangedRelease(t *testing.T) {
	dir := keyDir(t)
	pub, keyFile := newKey(t)
	b64 := base64.StdEncoding.EncodeToString(pub)
	bins := binaries()
	out := filepath.Join(dir, "release")
	if r := runTool(signArgs(keyFile, "0.3.0", out, fileArgs(t, dir, bins))...); r.code != 0 {
		t.Fatalf("sign: code %d, stderr %s", r.code, r.stderr)
	}
	refused := func(what, code string) {
		t.Helper()
		r := runTool("verify", "--dir", out, "--public-key", b64)
		if r.code != 1 || !strings.HasPrefix(r.stderr, "release-tool verify: "+code+": ") {
			t.Errorf("%s: code %d, stderr %s; want 1 and %s", what, r.code, r.stderr, code)
		}
	}

	target := filepath.Join(out, bins[0].name)
	orig := bins[0].content
	changed := bytes.Clone(orig)
	changed[len(changed)/2] ^= 0x01
	writeFile(t, target, changed)
	refused("one byte changed in a binary", releasesign.CodeDigestMismatch)
	r := runTool("verify", "--dir", out, "--public-key", b64)
	if !strings.Contains(r.stderr, bins[0].name) {
		t.Errorf("the refusal does not name the binary: %s", r.stderr)
	}
	writeFile(t, target, orig[:len(orig)-1])
	refused("truncated binary", releasesign.CodeSizeMismatch)
	writeFile(t, target, append(bytes.Clone(orig), 'x'))
	refused("longer binary", releasesign.CodeSizeMismatch)
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if r := runTool("verify", "--dir", out, "--public-key", b64); r.code != 1 || !strings.Contains(r.stderr, bins[0].name) {
		t.Errorf("missing binary: code %d, stderr %s", r.code, r.stderr)
	}
	writeFile(t, target, orig)
	if r := runTool("verify", "--dir", out, "--public-key", b64); r.code != 0 {
		t.Fatalf("restored release: code %d, stderr %s", r.code, r.stderr)
	}

	envPath := filepath.Join(out, releasesign.ManifestFileName)
	env, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, envPath, tamperManifest(t, env))
	refused("one byte of the manifest changed", releasesign.CodeInvalidSignature)
	writeFile(t, envPath, tamperSignature(t, env))
	refused("one byte of the signature changed", releasesign.CodeInvalidSignature)
	broken := bytes.Clone(env)
	broken[0] = '['
	writeFile(t, envPath, broken)
	refused("one byte of the envelope changed", releasesign.CodeInvalidManifest)
	writeFile(t, envPath, append(bytes.Clone(env), bytes.Repeat([]byte(" "), releasesign.MaxEnvelopeBytes)...))
	refused("envelope larger than the bound", releasesign.CodeInvalidManifest)

	writeFile(t, envPath, env)
	otherPub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if r := runTool("verify", "--dir", out, "--public-key", base64.StdEncoding.EncodeToString(otherPub)); r.code != 1 ||
		!strings.HasPrefix(r.stderr, "release-tool verify: "+releasesign.CodeUntrustedKey+": ") {
		t.Errorf("another key: code %d, stderr %s", r.code, r.stderr)
	}
	if err := os.Remove(envPath); err != nil {
		t.Fatal(err)
	}
	if r := runTool("verify", "--dir", out, "--public-key", b64); r.code != 1 {
		t.Errorf("no manifest: code %d, stderr %s", r.code, r.stderr)
	}
}

// A --file value is split at its first two colons only: a Windows path
// keeps its own.
func TestSplitFileFlag(t *testing.T) {
	for v, want := range map[string]fileSpec{
		`daemon:windows-amd64:C:\out\syncsave.exe`:     {"daemon", "windows-amd64", `C:\out\syncsave.exe`},
		"desktop:linux-amd64:/build/SyncSave.AppImage": {"desktop", "linux-amd64", "/build/SyncSave.AppImage"},
		"daemon:linux-amd64:a:b":                       {"daemon", "linux-amd64", "a:b"},
	} {
		got, ok := splitFileFlag(v)
		if !ok || got != want {
			t.Errorf("%q: %+v %v, want %+v", v, got, ok, want)
		}
	}
	for _, v := range []string{"daemon", "daemon:linux-amd64", ":linux-amd64:x", "daemon::x", "daemon:linux-amd64:"} {
		if _, ok := splitFileFlag(v); ok {
			t.Errorf("%q: accepted", v)
		}
	}
}

func TestUsage(t *testing.T) {
	if r := runTool(); r.code != 2 || !strings.Contains(r.stderr, "keygen") {
		t.Errorf("no command: %+v", r)
	}
	if r := runTool("help"); r.code != 0 || !strings.Contains(r.stdout, "SYNCSAVE_RELEASES_DIR") {
		t.Errorf("help: %+v", r)
	}
	for name, args := range map[string][]string{
		"unknown command":      {"publish"},
		"keygen without --out": {"keygen"},
		"keygen with argument": {"keygen", "--out", "k.pem", "extra"},
		"sign without flags":   {"sign"},
		"sign without --file":  {"sign", "--key", "k.pem", "--version", "0.3.0", "--out", "out"},
		"sign without --out":   {"sign", "--key", "k.pem", "--version", "0.3.0", "--file", "daemon:linux-amd64:x"},
		"--file of two parts":  {"sign", "--key", "k.pem", "--version", "0.3.0", "--out", "out", "--file", "daemon:x"},
		"--file without kind":  {"sign", "--key", "k.pem", "--version", "0.3.0", "--out", "out", "--file", ":linux-amd64:x"},
		"unknown flag":         {"sign", "--nope"},
		"verify without --dir": {"verify"},
		"verify bad key":       {"verify", "--dir", "out", "--public-key", "short"},
		"verify with argument": {"verify", "--dir", "out", "extra"},
	} {
		if r := runTool(args...); r.code != 2 {
			t.Errorf("%s: code %d, stderr %s", name, r.code, r.stderr)
		}
	}
}
