package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/catalogtest"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/catalogsign"
)

type result struct {
	code           int
	stdout, stderr string
}

func runTool(stdin string, args ...string) result {
	var stdout, stderr bytes.Buffer
	code := run(args, strings.NewReader(stdin), &stdout, &stderr)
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
	r := runTool("", "keygen", "--out", out)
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

// E03-REQ-01: keygen writes a PKCS#8 PEM private key readable by its owner
// only, and prints its public key, its key id and the entry of
// catalog/keys.json.
func TestKeygenWritesKeyAndPrintsPublicKey(t *testing.T) {
	out := filepath.Join(keyDir(t), "k.pem")
	r := runTool("", "keygen", "--out", out)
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
	if !strings.Contains(r.stdout, "key_id: "+catalogsign.KeyID(pub)) || !strings.Contains(r.stdout, "public_key: "+b64) {
		t.Errorf("stdout lacks the key id or the public key:\n%s", r.stdout)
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
	// The printed entry is a valid entry of catalog/keys.json.
	var entry string
	for _, line := range strings.Split(r.stdout, "\n") {
		if strings.HasPrefix(line, "{") {
			entry = line
		}
	}
	keys, err := catalogsign.ParseKeys([]byte(`{"format": "` + catalogsign.KeysFormat + `", "keys": [` + entry + `]}`))
	if err != nil || keys.Len() != 1 {
		t.Errorf("printed entry %q: %v", entry, err)
	}
}

// E03-REQ-02: no key is written inside a Git repository or worktree.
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
			r := runTool("", "keygen", "--out", out)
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
		r := runTool("", "keygen", "--out", filepath.Join(link, "k.pem"))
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
	if r := runTool("", "keygen", "--out", out); r.code != 1 || !strings.Contains(r.stderr, "already exists") {
		t.Errorf("existing file: code %d, stderr %s", r.code, r.stderr)
	}
	if raw, _ := os.ReadFile(out); string(raw) != "keep me" {
		t.Errorf("the existing file was changed: %q", raw)
	}
	missing := filepath.Join(dir, "nope", "k.pem")
	if r := runTool("", "keygen", "--out", missing); r.code != 1 {
		t.Errorf("missing folder: code %d", r.code)
	}
	if r := runTool("", "keygen"); r.code != 2 {
		t.Errorf("no --out: code %d", r.code)
	}
}

// writeCatalog writes a catalogue file and returns its path.
func writeCatalog(t *testing.T, dir, name string, cat []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, cat, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// E03-REQ-03: a catalogue signed by sign is accepted by verify with its
// public key; sign writes to standard output with -.
func TestSignThenVerify(t *testing.T) {
	dir := keyDir(t)
	keyFile := filepath.Join(dir, "k.pem")
	pub := keygenAt(t, keyFile)
	b64 := base64.StdEncoding.EncodeToString(pub)
	in := writeCatalog(t, dir, "catalog.json", catalogtest.Catalog(t, 2, catalogtest.AddSampleFork))
	env := filepath.Join(dir, "signed.json")
	if r := runTool("", "sign", "--key", keyFile, "--in", in, "--out", env); r.code != 0 {
		t.Fatalf("sign: code %d, stderr %s", r.code, r.stderr)
	}
	r := runTool("", "verify", "--in", env, "--public-key", b64)
	if r.code != 0 {
		t.Fatalf("verify: code %d, stderr %s", r.code, r.stderr)
	}
	embedded, err := adapters.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	// The embedded Adapters and the sample fork.
	count := "adapters: " + strconv.Itoa(len(embedded.Adapters)+1)
	for _, want := range []string{"catalog_version: 2", "format_version: 0", "key_id: " + catalogsign.KeyID(pub), count} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("verify output lacks %q:\n%s", want, r.stdout)
		}
	}
	raw, err := os.ReadFile(env)
	if err != nil {
		t.Fatal(err)
	}
	// Standard input and output.
	if r := runTool(string(raw), "verify", "--in", "-", "--public-key", b64); r.code != 0 {
		t.Errorf("verify from stdin: code %d, stderr %s", r.code, r.stderr)
	}
	cat, _ := os.ReadFile(in)
	r = runTool(string(cat), "sign", "--key", keyFile, "--in", "-", "--out", "-")
	if r.code != 0 {
		t.Fatalf("sign to stdout: code %d, stderr %s", r.code, r.stderr)
	}
	if _, err := catalogsign.Check([]byte(r.stdout), catalogsign.NewKeySet(pub), ""); err != nil {
		t.Errorf("envelope on stdout: %v", err)
	}
	// The embedded keys do not hold this test key.
	if r := runTool("", "verify", "--in", env); r.code != 1 ||
		!(strings.Contains(r.stderr, catalogsign.CodeNoTrustedKey) || strings.Contains(r.stderr, catalogsign.CodeUntrustedKey)) {
		t.Errorf("verify with the embedded keys: code %d, stderr %s", r.code, r.stderr)
	}
	if r := runTool("", "verify", "--in", env, "--public-key", "short"); r.code != 2 {
		t.Errorf("bad --public-key: code %d", r.code)
	}
}

// E03-REQ-04: one byte changed after signature is refused.
func TestVerifyRefusesAModifiedByte(t *testing.T) {
	dir := keyDir(t)
	pub, priv := catalogtest.NewKey(t)
	env := catalogtest.Sign(t, catalogtest.Catalog(t, 2), priv)
	in := writeCatalog(t, dir, "tampered.json", catalogtest.Tamper(env))
	r := runTool("", "verify", "--in", in, "--public-key", base64.StdEncoding.EncodeToString(pub))
	if r.code != 1 || !strings.HasPrefix(r.stderr, "catalog-tool verify: "+catalogsign.CodeInvalidSignature+": ") {
		t.Errorf("code %d, stderr %s", r.code, r.stderr)
	}
}

// E03-REQ-04: a signed catalogue out of the schema is refused.
func TestVerifyRefusesOutOfSchema(t *testing.T) {
	dir := keyDir(t)
	pub, priv := catalogtest.NewKey(t)
	// The Core reads a null list of compatible families; the schema does not
	// accept it.
	cat := catalogtest.Catalog(t, 2, func(m map[string]any) { m["compatible_format_families"] = nil })
	in := writeCatalog(t, dir, "signed.json", catalogtest.Sign(t, cat, priv))
	r := runTool("", "verify", "--in", in, "--public-key", base64.StdEncoding.EncodeToString(pub))
	if r.code != 1 || !strings.HasPrefix(r.stderr, "catalog-tool verify: "+codeSchemaViolation+": ") {
		t.Errorf("code %d, stderr %s", r.code, r.stderr)
	}
}

// INV-2: a well signed catalogue whose Adapter reaches nand/system or a
// keys folder is refused.
func TestVerifyRefusesDeniedTargets(t *testing.T) {
	dir := keyDir(t)
	pub, priv := catalogtest.NewKey(t)
	for name, edit := range map[string]func(map[string]any){
		"layout": catalogtest.Edit("eden", func(a map[string]any) { a["save_layout"] = "nand/system/save/{profile}/{title_id}" }),
		"root":   catalogtest.Edit("eden", func(a map[string]any) { a["roots"] = map[string]any{"windows": []any{"{APPDATA}/eden/keys"}} }),
	} {
		in := writeCatalog(t, dir, name+".json", catalogtest.Sign(t, catalogtest.Catalog(t, 2, edit), priv))
		r := runTool("", "verify", "--in", in, "--public-key", base64.StdEncoding.EncodeToString(pub))
		if r.code != 1 || !strings.Contains(r.stderr, catalogsign.CodeInvalidCatalog) {
			t.Errorf("%s: code %d, stderr %s", name, r.code, r.stderr)
		}
	}
}

// E03-REQ-04: sign refuses an invalid catalogue and writes nothing.
func TestSignRefusesAnInvalidCatalogue(t *testing.T) {
	dir := keyDir(t)
	keyFile := filepath.Join(dir, "k.pem")
	keygenAt(t, keyFile)
	cases := map[string]struct {
		cat  []byte
		code string
	}{
		"out of schema":   {catalogtest.Catalog(t, 2, catalogtest.Edit("eden", func(a map[string]any) { a["translation_strategy"] = "magic" })), codeSchemaViolation},
		"null families":   {catalogtest.Catalog(t, 2, func(m map[string]any) { m["compatible_format_families"] = nil }), codeSchemaViolation},
		"denied layout":   {catalogtest.Catalog(t, 2, catalogtest.Edit("eden", func(a map[string]any) { a["save_layout"] = "x/nand/system/{profile}/{title_id}" })), catalogsign.CodeInvalidCatalog},
		"duplicate id":    {catalogtest.Catalog(t, 2, catalogtest.Edit("lichii", func(a map[string]any) { a["id"] = "eden" })), catalogsign.CodeInvalidCatalog},
		"not json at all": {[]byte("catalogue"), codeSchemaViolation},
	}
	for name, c := range cases {
		in := writeCatalog(t, dir, "in.json", c.cat)
		out := filepath.Join(dir, "out.json")
		r := runTool("", "sign", "--key", keyFile, "--in", in, "--out", out)
		if r.code != 1 || !strings.Contains(r.stderr, c.code) {
			t.Errorf("%s: code %d, stderr %s", name, r.code, r.stderr)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Errorf("%s: an envelope was written", name)
		}
	}
	if r := runTool("", "sign", "--key", filepath.Join(dir, "none.pem"), "--in", "x", "--out", "-"); r.code != 1 {
		t.Errorf("missing key: code %d", r.code)
	}
	if r := runTool("", "sign", "--in", "x"); r.code != 2 {
		t.Errorf("missing flags: code %d", r.code)
	}
}

func TestUsage(t *testing.T) {
	if r := runTool(""); r.code != 2 || !strings.Contains(r.stderr, "keygen") {
		t.Errorf("no command: %+v", r)
	}
	if r := runTool("", "help"); r.code != 0 || !strings.Contains(r.stdout, "publish-catalog") {
		t.Errorf("help: %+v", r)
	}
	if r := runTool("", "publish"); r.code != 2 {
		t.Errorf("unknown command: %+v", r)
	}
}

// The catalogue of the tests matches what verify prints.
func TestCatalogueOfTheTestsIsValid(t *testing.T) {
	embedded, perr := adapters.Embedded()
	if perr != nil {
		t.Fatal(perr)
	}
	if c, err := validateCatalog(catalogtest.Catalog(t, 2, catalogtest.AddSampleFork)); err != nil || len(c.Adapters) != len(embedded.Adapters)+1 {
		t.Fatalf("validateCatalog: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(catalogtest.Catalog(t, 4), &m); err != nil || m["catalog_version"].(float64) != 4 {
		t.Errorf("catalogtest.Catalog: %v %v", m["catalog_version"], err)
	}
}

// withGameNames adds a name of an invented TitleID and sets
// min_daemon_version.
func withGameNames(minDaemon string) func(map[string]any) {
	return func(m map[string]any) {
		m["min_daemon_version"] = minDaemon
		m["game_names"] = map[string]any{adapters.KeyFamilySwitchTitleID: map[string]any{"0400000000CD2000": "Synthetic Kart"}}
	}
}

// A catalogue that carries game_names with a min_daemon_version older than
// the Daemons that read them is refused by sign and by verify: those older
// Daemons would refuse it as invalid, not as too old. At that version or
// later, it is signed and verified.
func TestGameNamesNeedANewerDaemon(t *testing.T) {
	dir := keyDir(t)
	keyFile := filepath.Join(dir, "k.pem")
	pub := keygenAt(t, keyFile)
	b64 := base64.StdEncoding.EncodeToString(pub)

	old := writeCatalog(t, dir, "old.json", catalogtest.Catalog(t, 2, withGameNames("0.0.9")))
	out := filepath.Join(dir, "old-signed.json")
	r := runTool("", "sign", "--key", keyFile, "--in", old, "--out", out)
	if r.code != 1 || !strings.Contains(r.stderr, codeGameNamesNeedNewerDaemon) || !strings.Contains(r.stderr, adapters.GameNamesMinDaemon) {
		t.Errorf("sign: code %d, stderr %s", r.code, r.stderr)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Error("sign wrote an envelope")
	}
	// The same catalogue signed by another tool.
	otherPub, priv := catalogtest.NewKey(t)
	signed := writeCatalog(t, dir, "signed-old.json", catalogtest.Sign(t, catalogtest.Catalog(t, 2, withGameNames("0.0.9")), priv))
	r = runTool("", "verify", "--in", signed, "--public-key", base64.StdEncoding.EncodeToString(otherPub))
	if r.code != 1 || !strings.HasPrefix(r.stderr, "catalog-tool verify: "+codeGameNamesNeedNewerDaemon+": ") {
		t.Errorf("verify: code %d, stderr %s", r.code, r.stderr)
	}

	// The sources of covers of the embedded catalogue ask a newer Daemon than
	// game_names do (AD-27).
	const enough = "0.5.0"
	fresh := writeCatalog(t, dir, "fresh.json", catalogtest.Catalog(t, 2, withGameNames(enough)))
	env := filepath.Join(dir, "fresh-signed.json")
	if r := runTool("", "sign", "--key", keyFile, "--in", fresh, "--out", env); r.code != 0 {
		t.Fatalf("sign at %s: code %d, stderr %s", enough, r.code, r.stderr)
	}
	if r := runTool("", "verify", "--in", env, "--public-key", b64); r.code != 0 {
		t.Errorf("verify at %s: code %d, stderr %s", enough, r.code, r.stderr)
	}
	if help := runTool("", "help").stdout; !strings.Contains(help, "game_names") {
		t.Errorf("help does not tell about game_names:\n%s", help)
	}
}

// Story 3.6: a catalogue that uses a strategy, a key family or
// alt_save_layout read only by a newer Daemon than its min_daemon_version
// is refused by sign and by verify (feature_needs_newer_daemon). The
// embedded catalogue already uses retroarch_rom, so the catalogue of the
// tests at 0.0.9 is refused even without game_names.
func TestFeaturesNeedANewerDaemon(t *testing.T) {
	dir := keyDir(t)
	keyFile := filepath.Join(dir, "k.pem")
	keygenAt(t, keyFile)

	old := func(m map[string]any) { m["min_daemon_version"] = "0.0.9" }
	plain := writeCatalog(t, dir, "plain.json", catalogtest.Catalog(t, 2, old))
	out := filepath.Join(dir, "plain-signed.json")
	r := runTool("", "sign", "--key", keyFile, "--in", plain, "--out", out)
	if r.code != 1 || !strings.Contains(r.stderr, codeFeatureNeedsNewerDaemon) || !strings.Contains(r.stderr, "0.1.0") {
		t.Errorf("sign: code %d, stderr %s", r.code, r.stderr)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Error("sign wrote an envelope")
	}
	otherPub, priv := catalogtest.NewKey(t)
	signed := writeCatalog(t, dir, "signed-plain.json", catalogtest.Sign(t, catalogtest.Catalog(t, 2, old), priv))
	r = runTool("", "verify", "--in", signed, "--public-key", base64.StdEncoding.EncodeToString(otherPub))
	if r.code != 1 || !strings.HasPrefix(r.stderr, "catalog-tool verify: "+codeFeatureNeedsNewerDaemon+": ") {
		t.Errorf("verify: code %d, stderr %s", r.code, r.stderr)
	}
	// With game_names too, the code of game_names comes first.
	both := writeCatalog(t, dir, "both.json", catalogtest.Catalog(t, 2, withGameNames("0.0.9")))
	if r := runTool("", "sign", "--key", keyFile, "--in", both, "--out", "-"); r.code != 1 || !strings.Contains(r.stderr, codeGameNamesNeedNewerDaemon) {
		t.Errorf("sign with game_names: code %d, stderr %s", r.code, r.stderr)
	}
	// At 0.2.0 the catalogue of the tests, with the strategies of stories 3.6
	// and 3.7, is signed; at 0.1.0 melonds_sav refuses it.
	first := writeCatalog(t, dir, "first.json", catalogtest.Catalog(t, 2, func(m map[string]any) { m["min_daemon_version"] = "0.1.0" }))
	if r := runTool("", "sign", "--key", keyFile, "--in", first, "--out", "-"); r.code != 1 || !strings.Contains(r.stderr, "melonds_sav") {
		t.Errorf("sign at 0.1.0: code %d, stderr %s", r.code, r.stderr)
	}
	sourced := writeCatalog(t, dir, "sourced.json", catalogtest.Catalog(t, 2, func(m map[string]any) { m["min_daemon_version"] = "0.4.0" }))
	if r := runTool("", "sign", "--key", keyFile, "--in", sourced, "--out", "-"); r.code != 1 || !strings.Contains(r.stderr, "cover_sources") {
		t.Errorf("sign with cover_sources at 0.4.0: code %d, stderr %s", r.code, r.stderr)
	}
	// Without it every source is cut, and the versions published read it.
	fresh := writeCatalog(t, dir, "fresh.json", catalogtest.Catalog(t, 2, func(m map[string]any) {
		m["min_daemon_version"] = "0.2.0"
		delete(m, "cover_sources")
	}))
	if r := runTool("", "sign", "--key", keyFile, "--in", fresh, "--out", "-"); r.code != 0 {
		t.Errorf("sign at 0.2.0: code %d, stderr %s", r.code, r.stderr)
	}
	// Story 3.4: a catalogue whose only Adapter is a port asks a Daemon that
	// reads port_folder.
	portOnly := func(version string) func(m map[string]any) {
		return func(m map[string]any) {
			m["min_daemon_version"] = version
			var kept []any
			for _, a := range m["adapters"].([]any) {
				if a.(map[string]any)["id"] == "ship-of-harkinian" {
					kept = append(kept, a)
				}
			}
			m["adapters"] = kept
			delete(m, "compatible_format_families")
			delete(m, "android_apps")
			delete(m, "cover_sources")
		}
	}
	port := writeCatalog(t, dir, "port.json", catalogtest.Catalog(t, 2, portOnly("0.0.9")))
	if r := runTool("", "sign", "--key", keyFile, "--in", port, "--out", "-"); r.code != 1 ||
		!strings.Contains(r.stderr, codeFeatureNeedsNewerDaemon) || !strings.Contains(r.stderr, "port_folder") {
		t.Errorf("sign of a port at 0.0.9: code %d, stderr %s", r.code, r.stderr)
	}
	portFresh := writeCatalog(t, dir, "port-fresh.json", catalogtest.Catalog(t, 2, portOnly("0.1.0")))
	if r := runTool("", "sign", "--key", keyFile, "--in", portFresh, "--out", "-"); r.code != 0 {
		t.Errorf("sign of a port at 0.1.0: code %d, stderr %s", r.code, r.stderr)
	}
	if help := runTool("", "help").stdout; !strings.Contains(help, codeFeatureNeedsNewerDaemon) {
		t.Errorf("help does not tell about %s:\n%s", codeFeatureNeedsNewerDaemon, help)
	}
}
