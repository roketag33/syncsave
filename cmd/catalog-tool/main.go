// Command catalog-tool makes and checks the signed catalogues of Adapters
// (E03, AD-09). The private key is a secret of the protected GitHub
// environment "catalog" (AD-24); publication goes through `syncsave-server admin
// publish-catalog` (AD-19: administration by the command line only).
//
//	catalog-tool keygen --out FILE
//	    make an Ed25519 key pair; write the private key (PKCS#8 PEM, for its
//	    owner only: mode 0600, or on Windows a protected access list for the
//	    current user alone) to FILE, which must not exist and must be outside
//	    every Git repository; print the public key and the entry for
//	    catalog/keys.json
//	catalog-tool sign --key FILE --in CATALOG --out OUT|-
//	    validate CATALOG (schema, then the rules of the Core), then write its
//	    signed envelope to OUT (or standard output)
//	catalog-tool verify --in FILE|- [--public-key BASE64]
//	    check a signed envelope with the keys embedded in this binary, or
//	    with the given public key only
//
// A catalogue that carries game_names must ask min_daemon_version
// adapters.GameNamesMinDaemon or newer: an older Daemon refuses it as a
// whole with invalid_catalog, not daemon_too_old. sign and verify refuse
// such a catalogue (game_names_need_newer_daemon). Likewise for a
// translation strategy, a key family or alt_save_layout that only a newer
// Daemon reads (adapters.CheckFeaturesDaemon, feature_needs_newer_daemon).
//
// Exit codes: 0 success, 1 refusal or failure, 2 usage error. Messages name
// no path other than the ones given on the command line.
package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/roketag33/syncsave/contracts"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/catalogsign"
)

const usage = `Usage:
  catalog-tool keygen --out FILE
      make an Ed25519 key pair; write the private key (PKCS#8 PEM) to FILE,
      readable by its owner only: mode 0600, or on Windows a protected access
      list for the current user alone; FILE must not exist and must be
      outside every Git repository; print the public key and the entry to
      add to catalog/keys.json
  catalog-tool sign --key FILE --in CATALOG --out OUT|-
      validate CATALOG against the schema and the rules of the Core, then
      write its signed envelope to OUT (- for standard output)
  catalog-tool verify --in FILE|- [--public-key BASE64]
      check a signed envelope with the keys embedded in this binary, or with
      the given public key only

A catalogue that carries game_names must set min_daemon_version to ` + adapters.GameNamesMinDaemon + ` or
newer: an older Daemon refuses it whole (invalid_catalog); sign and verify
refuse it otherwise. The same holds for a translation strategy, a key family
or alt_save_layout read only by a newer Daemon (feature_needs_newer_daemon).

Publish a signed catalogue with: syncsave-server admin publish-catalog --file FILE
`

// codeSchemaViolation: the catalogue does not match
// contracts/catalog/adapter.schema.json.
const codeSchemaViolation = "schema_violation"

// codeGameNamesNeedNewerDaemon: the catalogue carries game_names while its
// min_daemon_version is older than adapters.GameNamesMinDaemon.
const codeGameNamesNeedNewerDaemon = "game_names_need_newer_daemon"

// codeFeatureNeedsNewerDaemon: the catalogue uses a translation strategy, a
// key family or a field (alt_save_layout) that a Daemon reads only from a
// version newer than its min_daemon_version (adapters.CheckFeaturesDaemon).
const codeFeatureNeedsNewerDaemon = "feature_needs_newer_daemon"

// pemType is the PEM block type of a PKCS#8 private key.
const pemType = "PRIVATE KEY"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "keygen":
		return keygen(args[1:], stdout, stderr)
	case "sign":
		return sign(args[1:], stdin, stdout, stderr)
	case "verify":
		return verify(args[1:], stdin, stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "catalog-tool: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}

// parseFlags parses the flags of a command that takes no positional
// argument.
func parseFlags(fs *flag.FlagSet, args []string, stderr io.Writer) (int, bool) {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0, false
		}
		return 2, false
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "%s: unexpected argument %q\n\n%s", fs.Name(), fs.Arg(0), usage)
		return 2, false
	}
	return 0, true
}

// keyEntry is an entry of catalog/keys.json.
type keyEntry struct {
	KeyID     string `json:"key_id"`
	PublicKey string `json:"public_key"`
	Note      string `json:"note"`
}

// keygen makes a key pair (E03-REQ-01, E03-REQ-02).
func keygen(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("catalog-tool keygen", flag.ContinueOnError)
	flags.SetOutput(stderr)
	out := flags.String("out", "", "file of the private key: must not exist, outside every Git repository")
	if code, ok := parseFlags(flags, args, stderr); !ok {
		return code
	}
	if *out == "" {
		fmt.Fprintf(stderr, "catalog-tool keygen: --out is required\n\n%s", usage)
		return 2
	}
	fail := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "catalog-tool keygen: "+format+"\n", a...)
		return 1
	}
	path, err := filepath.Abs(*out)
	if err != nil {
		return fail("%s is not a valid path", *out)
	}
	dir := filepath.Dir(path)
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return fail("the folder of %s does not exist: nothing was written", *out)
	}
	if _, err := os.Lstat(path); err == nil {
		return fail("%s already exists: nothing was written", *out)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fail("cannot check %s: nothing was written", *out)
	}
	// The private key never enters a repository, SyncSave's or another one.
	// Assumption, to be confirmed by the user: any Git repository or worktree is refused.
	// The folder is judged as written and once its symbolic links and junctions
	// are resolved, so a link cannot lead the key into a repository.
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return fail("cannot resolve the folder of %s: nothing was written", *out)
	}
	if insideGitRepository(dir) || insideGitRepository(resolved) {
		return fail("%s is inside a Git repository or worktree: keep the private key out of every repository; nothing was written", *out)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return fail("cannot make a key: %v", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return fail("cannot encode the key: %v", err)
	}
	block := pem.EncodeToMemory(&pem.Block{Type: pemType, Bytes: der})
	if err := writeNew(path, block); err != nil {
		return fail("cannot write %s: %v; nothing was written", *out, cause(err))
	}
	entry, err := json.Marshal(keyEntry{
		KeyID:     catalogsign.KeyID(pub),
		PublicKey: base64.StdEncoding.EncodeToString(pub),
		Note:      "catalogue signing key",
	})
	if err != nil {
		return fail("%v", err)
	}
	fmt.Fprintf(stdout, "Private key written to %s. Keep it off every repository and off roketlab.\n", *out)
	fmt.Fprintf(stdout, "key_id: %s\npublic_key: %s\n", catalogsign.KeyID(pub), base64.StdEncoding.EncodeToString(pub))
	fmt.Fprintln(stdout, "Entry to add to the keys list of catalog/keys.json:")
	fmt.Fprintf(stdout, "%s\n", entry)
	return 0
}

// insideGitRepository reports whether dir or one of its parents holds a
// ".git" entry: a folder (repository) or a file (worktree, submodule).
func insideGitRepository(dir string) bool {
	for d := dir; ; {
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			return true
		}
		parent := filepath.Dir(d)
		if parent == d {
			return false
		}
		d = parent
	}
}

// writeNew creates path, which must not exist, readable by its owner only
// (createPrivate: mode 0600, or a DACL for the current user alone on
// Windows). When anything fails, the file is removed: the key is never left
// half written nor readable by other accounts.
func writeNew(path string, data []byte) error {
	f, err := createPrivate(path)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}

// sign validates and signs a catalogue (E03-REQ-03, E03-REQ-04).
func sign(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("catalog-tool sign", flag.ContinueOnError)
	flags.SetOutput(stderr)
	keyFile := flags.String("key", "", "private key made by keygen (PKCS#8 PEM)")
	in := flags.String("in", "", "catalogue to sign (- for standard input)")
	out := flags.String("out", "", "file of the envelope (- for standard output)")
	if code, ok := parseFlags(flags, args, stderr); !ok {
		return code
	}
	if *keyFile == "" || *in == "" || *out == "" {
		fmt.Fprintf(stderr, "catalog-tool sign: --key, --in and --out are required\n\n%s", usage)
		return 2
	}
	fail := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "catalog-tool sign: "+format+"\n", a...)
		return 1
	}
	priv, err := readPrivateKey(*keyFile)
	if err != nil {
		return fail("%v", err)
	}
	cat, err := readInput(*in, stdin)
	if err != nil {
		return fail("%v", err)
	}
	c, verr := validateCatalog(cat)
	if verr != nil {
		return fail("%s: %s; nothing was written", verr.Code, verr.Detail)
	}
	env, err := catalogsign.Sign(cat, priv)
	if err != nil {
		return fail("%v", err)
	}
	// The envelope opens with its own key before it is written.
	pub := priv.Public().(ed25519.PublicKey)
	if _, err := catalogsign.Check(env, catalogsign.NewKeySet(pub), ""); err != nil {
		return fail("the envelope does not check: %v", err)
	}
	summary := fmt.Sprintf("Signed catalogue %d (%d adapters) with key %s.\n", c.CatalogVersion, len(c.Adapters), catalogsign.KeyID(pub))
	if *out == "-" {
		if _, err := stdout.Write(env); err != nil {
			return fail("cannot write the envelope: %v", err)
		}
		fmt.Fprint(stderr, summary)
		return 0
	}
	if err := writeAtomic(*out, env); err != nil {
		return fail("cannot write %s: %v", *out, cause(err))
	}
	fmt.Fprint(stdout, summary)
	return 0
}

// verify checks a signed envelope (E03-REQ-03, E03-REQ-04, INV-2).
func verify(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("catalog-tool verify", flag.ContinueOnError)
	flags.SetOutput(stderr)
	in := flags.String("in", "", "envelope to check (- for standard input)")
	pubFlag := flags.String("public-key", "", "trust only this public key (base64, 32 bytes) instead of the embedded keys")
	if code, ok := parseFlags(flags, args, stderr); !ok {
		return code
	}
	if *in == "" {
		fmt.Fprintf(stderr, "catalog-tool verify: --in is required\n\n%s", usage)
		return 2
	}
	var keys *catalogsign.KeySet
	if *pubFlag != "" {
		raw, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSpace(*pubFlag))
		if err != nil || len(raw) != ed25519.PublicKeySize {
			fmt.Fprintln(stderr, "catalog-tool verify: --public-key must be 32 bytes in base64")
			return 2
		}
		keys = catalogsign.NewKeySet(ed25519.PublicKey(raw))
	} else {
		k, err := catalogsign.EmbeddedKeys()
		if err != nil {
			fmt.Fprintf(stderr, "catalog-tool verify: %v\n", err)
			return 1
		}
		keys = k
	}
	refuse := func(code, detail string) int {
		fmt.Fprintf(stderr, "catalog-tool verify: %s: %s\n", code, detail)
		return 1
	}
	env, err := readInput(*in, stdin)
	if err != nil {
		fmt.Fprintf(stderr, "catalog-tool verify: %v\n", err)
		return 1
	}
	opened, err := catalogsign.Open(env, keys)
	if err != nil {
		return refuse(refusal(err))
	}
	if err := schemaCheck(opened.Catalog); err != nil {
		return refuse(codeSchemaViolation, err.Error())
	}
	checked, err := catalogsign.Check(env, keys, "")
	if err != nil {
		return refuse(refusal(err))
	}
	c := checked.Catalog
	if err := c.CheckGameNamesDaemon(); err != nil {
		return refuse(codeGameNamesNeedNewerDaemon, err.Error())
	}
	if err := c.CheckFeaturesDaemon(); err != nil {
		return refuse(codeFeatureNeedsNewerDaemon, err.Error())
	}
	fmt.Fprintf(stdout, "catalog_version: %d\nformat_version: %d\nmin_daemon_version: %s\nkey_id: %s\nadapters: %d\n",
		c.CatalogVersion, c.FormatVersion, c.MinDaemonVersion, checked.KeyID, len(c.Adapters))
	return 0
}

func refusal(err error) (string, string) {
	var e *catalogsign.Error
	if errors.As(err, &e) {
		return e.Code, e.Detail
	}
	return catalogsign.CodeInvalidEnvelope, err.Error()
}

// validateCatalog checks a catalogue before it is signed: the schema of the
// contract, then every rule of the Core.
func validateCatalog(cat []byte) (*adapters.Catalog, *catalogsign.Error) {
	if err := schemaCheck(cat); err != nil {
		return nil, &catalogsign.Error{Code: codeSchemaViolation, Detail: err.Error()}
	}
	c, err := adapters.Parse(cat)
	if err != nil {
		return nil, &catalogsign.Error{Code: catalogsign.CodeInvalidCatalog, Detail: err.Error()}
	}
	if err := c.CheckGameNamesDaemon(); err != nil {
		return nil, &catalogsign.Error{Code: codeGameNamesNeedNewerDaemon, Detail: err.Error()}
	}
	if err := c.CheckFeaturesDaemon(); err != nil {
		return nil, &catalogsign.Error{Code: codeFeatureNeedsNewerDaemon, Detail: err.Error()}
	}
	return c, nil
}

// schemaCheck validates a catalogue against the embedded schema of
// contracts/catalog/adapter.schema.json.
func schemaCheck(cat []byte) error {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(contracts.AdapterSchema()))
	if err != nil {
		return fmt.Errorf("embedded schema: %w", err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(contracts.AdapterSchemaName, doc); err != nil {
		return fmt.Errorf("embedded schema: %w", err)
	}
	sch, err := c.Compile(contracts.AdapterSchemaName)
	if err != nil {
		return fmt.Errorf("embedded schema: %w", err)
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(cat))
	if err != nil {
		return fmt.Errorf("the catalogue is not JSON: %w", err)
	}
	return sch.Validate(inst)
}

// readPrivateKey reads a PKCS#8 PEM Ed25519 private key.
func readPrivateKey(name string) (ed25519.PrivateKey, error) {
	raw, err := os.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("cannot read the key %s: %v", name, cause(err))
	}
	block, _ := pem.Decode(raw)
	if block == nil || block.Type != pemType {
		return nil, fmt.Errorf("%s is not a PEM private key made by catalog-tool keygen", name)
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%s is not a PKCS#8 private key", name)
	}
	priv, ok := key.(ed25519.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("%s is not an Ed25519 key", name)
	}
	return priv, nil
}

// readInput reads a file, or standard input for "-", up to
// catalogsign.MaxEnvelopeBytes.
func readInput(name string, stdin io.Reader) ([]byte, error) {
	var r io.Reader
	if name == "-" {
		r = stdin
	} else {
		f, err := os.Open(name)
		if err != nil {
			return nil, fmt.Errorf("cannot read %s: %v", name, cause(err))
		}
		defer f.Close()
		r = f
	}
	data, err := io.ReadAll(io.LimitReader(r, catalogsign.MaxEnvelopeBytes+1))
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %v", name, cause(err))
	}
	if len(data) > catalogsign.MaxEnvelopeBytes {
		return nil, fmt.Errorf("%s is larger than %d bytes", name, catalogsign.MaxEnvelopeBytes)
	}
	return data, nil
}

// writeAtomic writes data to name through a temporary sibling and a rename.
func writeAtomic(name string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(name), ".catalog-tool-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// An envelope is public: readable by everyone, like the catalogue.
	_ = os.Chmod(tmpName, 0o644)
	if err := os.Rename(tmpName, name); err != nil {
		return err
	}
	ok = true
	return nil
}

// cause drops the paths that an *fs.PathError or an *os.LinkError repeats.
func cause(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	var le *os.LinkError
	if errors.As(err, &le) {
		return le.Err
	}
	return err
}
