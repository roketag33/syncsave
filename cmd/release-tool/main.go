// Command release-tool makes and checks the signed manifest of the client
// binaries (AD-24, story 4.1). sign runs in the job of release.yml that
// receives the private distribution key, a secret of the protected GitHub
// environment "release" (story 4.8). The folder that sign writes goes to the
// volume of the Service (SYNCSAVE_RELEASES_DIR), which serves it
// without a token under /v1/releases; the Daemon checks the signature, then
// the size and the SHA-256 of a binary, before it installs anything.
//
//	release-tool keygen --out FILE
//	    make an Ed25519 key pair; write the private key (PKCS#8 PEM, for its
//	    owner only: mode 0600, or on Windows a protected access list for the
//	    current user alone) to FILE, which must not exist and must be outside
//	    every Git repository; print the public key and the entry for
//	    packaging/keys/distribution.json
//	release-tool sign --key FILE --version X.Y.Z --file KIND:TARGET:PATH [--file ...] --out DIR [--catalog-keys FILE]
//	    sign the manifest of the binaries of a release; DIR, absent or
//	    empty, receives a copy of each binary and manifest.json, the signed
//	    envelope
//	release-tool verify --dir DIR [--public-key BASE64]
//	    check DIR/manifest.json with the keys embedded in this binary, or
//	    with the given public key only, then each binary it names
//
// The distribution key is another key than the one of the catalogue
// (AD-09): sign refuses a key listed among the catalogue keys embedded in
// this binary or in --catalog-keys (E04-REQ-29). Exit codes: 0 success, 1
// refusal or failure, 2 usage error. Messages name no path other than the
// ones given on the command line, and never a key.
//
// The key code is copied from cmd/catalog-tool rather than shared, so that
// catalog-tool does not move while story 4.1 is built; a common package may
// come later.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/roketag33/syncsave/internal/core/catalogsign"
	"github.com/roketag33/syncsave/internal/core/releasesign"
)

const usage = `Usage:
  release-tool keygen --out FILE
      make an Ed25519 distribution key pair; write the private key (PKCS#8
      PEM) to FILE, readable by its owner only: mode 0600, or on Windows a
      protected access list for the current user alone; FILE must not exist
      and must be outside every Git repository; print the public key and the
      entry to add to packaging/keys/distribution.json
  release-tool sign --key FILE --version X.Y.Z --file KIND:TARGET:PATH [--file ...]
                    --out DIR [--catalog-keys FILE]
      sign the manifest of the binaries of a release: KIND is daemon,
      desktop, muos or decky, TARGET is windows-amd64, linux-amd64,
      darwin-universal, linux-arm64 or linux-armv7, any other kind or target is refused; PATH
      is a binary, published under its file name; DIR,
      absent or empty, receives a copy of each binary and manifest.json, the
      signed envelope; the key must not be a key of the catalogue, embedded
      in this binary or listed in FILE of --catalog-keys
  release-tool verify --dir DIR [--public-key BASE64]
      check DIR/manifest.json with the distribution keys embedded in this
      binary, or with the given public key only, then the size and the
      SHA-256 of each binary it names

Mount DIR read-only on SYNCSAVE_RELEASES_DIR of the Service: it serves it on
GET /v1/releases/manifest and GET /v1/releases/files/{name}.
`

// pemType is the PEM block type of a PKCS#8 private key.
const pemType = "PRIVATE KEY"

// maxKeysBytes bounds the list of catalogue keys of --catalog-keys.
const maxKeysBytes = 1 << 20

// catalogKeys returns the keys of the catalogue, which sign refuses: the
// keys embedded in this binary (catalog/keys.json). Tests replace it.
var catalogKeys = catalogsign.EmbeddedKeys

// beforeWrite runs once every check of sign passed, before its first
// write. Tests replace it to change a binary between its check and its
// copy.
var beforeWrite = func() {}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "keygen":
		return keygen(args[1:], stdout, stderr)
	case "sign":
		return sign(args[1:], stdout, stderr)
	case "verify":
		return verify(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "release-tool: unknown command %q\n\n%s", args[0], usage)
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

// keyEntry is an entry of packaging/keys/distribution.json.
type keyEntry struct {
	KeyID     string `json:"key_id"`
	PublicKey string `json:"public_key"`
	Note      string `json:"note"`
}

// keygen makes a distribution key pair (E04-REQ-28).
func keygen(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("release-tool keygen", flag.ContinueOnError)
	flags.SetOutput(stderr)
	out := flags.String("out", "", "file of the private key: must not exist, outside every Git repository")
	if code, ok := parseFlags(flags, args, stderr); !ok {
		return code
	}
	if *out == "" {
		fmt.Fprintf(stderr, "release-tool keygen: --out is required\n\n%s", usage)
		return 2
	}
	fail := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "release-tool keygen: "+format+"\n", a...)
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
		KeyID:     releasesign.KeyID(pub),
		PublicKey: base64.StdEncoding.EncodeToString(pub),
		Note:      "distribution signing key",
	})
	if err != nil {
		return fail("%v", err)
	}
	fmt.Fprintf(stdout, "Private key written to %s. Keep it off every repository and off roketlab.\n", *out)
	fmt.Fprintf(stdout, "key_id: %s\npublic_key: %s\n", releasesign.KeyID(pub), base64.StdEncoding.EncodeToString(pub))
	fmt.Fprintln(stdout, "Entry to add to the keys list of packaging/keys/distribution.json:")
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

// fileFlags collects the repeated --file values of sign.
type fileFlags []string

func (l *fileFlags) String() string { return strings.Join(*l, ", ") }

func (l *fileFlags) Set(v string) error {
	*l = append(*l, v)
	return nil
}

// fileSpec is one --file value: KIND:TARGET:PATH.
type fileSpec struct {
	kind, target, path string
}

// splitFileFlag splits a --file value at its first two colons only, so
// that a Windows path keeps its own (daemon:windows-amd64:C:\out\syncsave.exe).
func splitFileFlag(v string) (fileSpec, bool) {
	parts := strings.SplitN(v, ":", 3)
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return fileSpec{}, false
	}
	return fileSpec{kind: parts[0], target: parts[1], path: parts[2]}, true
}

// sign signs the manifest of a release and writes the release folder
// (E04-REQ-28, E04-REQ-29). Every check happens before the first write; a
// refusal writes nothing, and a failure while writing removes what this
// command wrote.
func sign(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("release-tool sign", flag.ContinueOnError)
	flags.SetOutput(stderr)
	keyFile := flags.String("key", "", "private distribution key made by keygen (PKCS#8 PEM)")
	version := flags.String("version", "", "version of the release: X.Y.Z")
	var files fileFlags
	flags.Var(&files, "file", "binary of the release, KIND:TARGET:PATH; repeat it for each binary")
	out := flags.String("out", "", "folder of the release: absent or empty")
	catalogKeysFile := flags.String("catalog-keys", "", "list of catalogue keys (syncsave-catalog-keys-v1) that the key must not be in")
	if code, ok := parseFlags(flags, args, stderr); !ok {
		return code
	}
	if *keyFile == "" || *version == "" || len(files) == 0 || *out == "" {
		fmt.Fprintf(stderr, "release-tool sign: --key, --version, --file and --out are required\n\n%s", usage)
		return 2
	}
	specs := make([]fileSpec, 0, len(files))
	for _, v := range files {
		spec, ok := splitFileFlag(v)
		if !ok {
			fmt.Fprintf(stderr, "release-tool sign: --file %q is not KIND:TARGET:PATH\n\n%s", v, usage)
			return 2
		}
		specs = append(specs, spec)
	}
	fail := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "release-tool sign: "+format+"; nothing was written\n", a...)
		return 1
	}

	priv, err := readPrivateKey(*keyFile)
	if err != nil {
		return fail("%v", err)
	}
	pub, ok := priv.Public().(ed25519.PublicKey)
	if !ok {
		return fail("the key is not an Ed25519 key")
	}
	keyID := releasesign.KeyID(pub)
	// The distribution key is never a key of the catalogue (AD-09,
	// E04-REQ-29): a leak of one must not let anyone sign for the other.
	// catalogsign.KeyID and releasesign.KeyID compute the same id.
	embedded, err := catalogKeys()
	if err != nil {
		return fail("cannot read the catalogue keys embedded in this binary: %v", err)
	}
	if slices.Contains(embedded.IDs(), keyID) {
		return fail("this key (key_id %s) is a key of the catalogue embedded in this binary: sign releases with a distinct key made by release-tool keygen", keyID)
	}
	if *catalogKeysFile != "" {
		raw, err := readAtMost(*catalogKeysFile, maxKeysBytes+1)
		if err != nil {
			return fail("cannot read %s: %v", *catalogKeysFile, cause(err))
		}
		if len(raw) > maxKeysBytes {
			return fail("%s is larger than %d bytes", *catalogKeysFile, maxKeysBytes)
		}
		listed, err := catalogsign.ParseKeys(raw)
		if err != nil {
			return fail("%s: %v", *catalogKeysFile, err)
		}
		if slices.Contains(listed.IDs(), keyID) {
			return fail("this key (key_id %s) is listed among the catalogue keys of --catalog-keys: sign releases with a distinct key made by release-tool keygen", keyID)
		}
	}

	if !releasesign.ValidReleaseVersion(*version) {
		return fail("version %q is not X.Y.Z (digits only, no prefix, no leading zero)", *version)
	}

	// Kinds, targets and names are checked before any binary is read: the
	// sizes and digests of this first manifest are placeholders.
	m := releasesign.Manifest{Format: releasesign.ManifestFormat, Version: *version}
	for _, s := range specs {
		m.Files = append(m.Files, releasesign.File{
			Kind: s.kind, Target: s.target, Name: filepath.Base(s.path),
			Size: 1, SHA256: strings.Repeat("0", 64),
		})
	}
	if err := m.ValidateKnown(); err != nil {
		return fail("invalid manifest: %v", err)
	}
	// Two names that differ by case only would be one file on a
	// case-insensitive file system.
	folded := map[string]string{}
	for _, f := range m.Files {
		key := strings.ToLower(f.Name)
		if other, dup := folded[key]; dup {
			return fail("the names %q and %q differ by case only", other, f.Name)
		}
		folded[key] = f.Name
	}
	sources := map[string]string{}
	for i, s := range specs {
		size, digest, err := digestFile(s.path)
		if err != nil {
			return fail("%v", err)
		}
		m.Files[i].Size, m.Files[i].SHA256 = size, digest
		sources[m.Files[i].Name] = s.path
	}
	if err := m.ValidateKnown(); err != nil {
		return fail("invalid manifest: %v", err)
	}
	env, err := releasesign.Sign(m, priv)
	if err != nil {
		return fail("%v", err)
	}
	// The envelope opens with its own key before anything is written.
	checked, err := releasesign.Check(env, releasesign.NewKeySet(pub))
	if err != nil {
		return fail("the envelope does not check: %v", err)
	}

	create := false
	switch fi, err := os.Stat(*out); {
	case err == nil && !fi.IsDir():
		return fail("%s exists and is not a folder", *out)
	case err == nil:
		entries, err := os.ReadDir(*out)
		if err != nil {
			return fail("cannot read %s: %v", *out, cause(err))
		}
		if len(entries) > 0 {
			return fail("%s is not empty: sign into a new or empty folder", *out)
		}
	case errors.Is(err, fs.ErrNotExist):
		if pfi, err := os.Stat(filepath.Dir(filepath.Clean(*out))); err != nil || !pfi.IsDir() {
			return fail("the folder of %s does not exist", *out)
		}
		create = true
	default:
		return fail("cannot check %s: %v", *out, cause(err))
	}

	beforeWrite()
	if create {
		if err := os.Mkdir(*out, 0o755); err != nil {
			return fail("cannot create %s: %v", *out, cause(err))
		}
	}
	var written []string
	undo := func(format string, a ...any) int {
		for i := len(written) - 1; i >= 0; i-- {
			_ = os.Remove(written[i])
		}
		if create {
			_ = os.Remove(*out)
		}
		fmt.Fprintf(stderr, "release-tool sign: "+format+"; nothing was kept\n", a...)
		return 1
	}
	for _, f := range checked.Manifest.Files {
		dst := filepath.Join(*out, f.Name)
		created, err := copyChecked(sources[f.Name], dst, f)
		if created {
			written = append(written, dst)
		}
		if err != nil {
			return undo("%v", err)
		}
	}
	// The envelope comes last: a folder with a manifest.json is complete.
	if err := writeAtomic(filepath.Join(*out, releasesign.ManifestFileName), env); err != nil {
		return undo("cannot write the manifest into %s: %v", *out, cause(err))
	}

	fmt.Fprintf(stdout, "Signed release %s with key %s into %s.\n", checked.Manifest.Version, checked.KeyID, *out)
	printRelease(stdout, checked)
	fmt.Fprintf(stdout, "Copy the content of %s into the releases volume of the Service, mounted read-only on SYNCSAVE_RELEASES_DIR.\n", *out)
	return 0
}

// printRelease prints the version, the key id and one line per file.
func printRelease(w io.Writer, c *releasesign.Checked) {
	fmt.Fprintf(w, "version: %s\nkey_id: %s\n", c.Manifest.Version, c.KeyID)
	for _, f := range c.Manifest.Files {
		fmt.Fprintf(w, "file: %s %s %s %d %s\n", f.Kind, f.Target, f.Name, f.Size, f.SHA256)
	}
}

// digestFile reads a binary to sign: a regular file of 1 byte to
// releasesign.MaxFileBytes, whose size and SHA-256 it returns.
func digestFile(name string) (int64, string, error) {
	f, err := os.Open(name)
	if err != nil {
		return 0, "", fmt.Errorf("cannot read %s: %v", name, cause(err))
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return 0, "", fmt.Errorf("cannot read %s: %v", name, cause(err))
	}
	if !fi.Mode().IsRegular() {
		return 0, "", fmt.Errorf("%s is not a regular file", name)
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, releasesign.MaxFileBytes+1))
	if err != nil {
		return 0, "", fmt.Errorf("cannot read %s: %v", name, cause(err))
	}
	switch {
	case n == 0:
		return 0, "", fmt.Errorf("%s is empty", name)
	case n > releasesign.MaxFileBytes:
		return 0, "", fmt.Errorf("%s is larger than %d bytes", name, releasesign.MaxFileBytes)
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

// copyChecked copies the binary src to dst, which must not exist. The bytes
// read must still be those of f, so a binary changed since it was hashed is
// refused, and the bytes written, read back, must be those of f too.
// created reports whether dst was created: the caller removes it when
// anything fails.
func copyChecked(src, dst string, f releasesign.File) (created bool, err error) {
	in, err := os.Open(src)
	if err != nil {
		return false, fmt.Errorf("cannot read %s: %v", src, cause(err))
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return false, fmt.Errorf("cannot create %s: %v", f.Name, cause(err))
	}
	err = releasesign.Verify(in, f, out)
	if code := releasesign.CodeOf(err); code != "" {
		err = fmt.Errorf("%s changed since it was read (%s)", src, code)
	} else if err != nil {
		err = fmt.Errorf("cannot copy %s: %v", src, cause(err))
	}
	if err == nil {
		if serr := out.Sync(); serr != nil {
			err = fmt.Errorf("cannot write %s: %v", f.Name, cause(serr))
		}
	}
	if cerr := out.Close(); err == nil && cerr != nil {
		err = fmt.Errorf("cannot write %s: %v", f.Name, cause(cerr))
	}
	if err != nil {
		return true, err
	}
	back, err := os.Open(dst)
	if err != nil {
		return true, fmt.Errorf("cannot read back %s: %v", f.Name, cause(err))
	}
	defer back.Close()
	if err := releasesign.Verify(back, f, nil); err != nil {
		return true, fmt.Errorf("the copy of %s does not match the manifest: %v", src, cause(err))
	}
	return true, nil
}

// verify checks a release folder (E04-REQ-28): the signature of its
// manifest, then the size and the SHA-256 of each binary it names.
func verify(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("release-tool verify", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("dir", "", "folder of a release written by sign")
	pubFlag := flags.String("public-key", "", "trust only this public key (base64, 32 bytes) instead of the embedded keys")
	if code, ok := parseFlags(flags, args, stderr); !ok {
		return code
	}
	if *dir == "" {
		fmt.Fprintf(stderr, "release-tool verify: --dir is required\n\n%s", usage)
		return 2
	}
	var keys *releasesign.KeySet
	if *pubFlag != "" {
		raw, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSpace(*pubFlag))
		if err != nil || len(raw) != ed25519.PublicKeySize {
			fmt.Fprintln(stderr, "release-tool verify: --public-key must be 32 bytes in base64")
			return 2
		}
		keys = releasesign.NewKeySet(ed25519.PublicKey(raw))
	} else {
		k, err := releasesign.EmbeddedKeys()
		if err != nil {
			fmt.Fprintf(stderr, "release-tool verify: %v\n", err)
			return 1
		}
		keys = k
	}
	refuse := func(code, detail string) int {
		fmt.Fprintf(stderr, "release-tool verify: %s: %s\n", code, detail)
		return 1
	}
	failure := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "release-tool verify: "+format+"\n", a...)
		return 1
	}
	// One byte more than the bound, so that Check refuses a larger envelope.
	env, err := readAtMost(filepath.Join(*dir, releasesign.ManifestFileName), releasesign.MaxEnvelopeBytes+1)
	if err != nil {
		return failure("cannot read %s in %s: %v", releasesign.ManifestFileName, *dir, cause(err))
	}
	checked, err := releasesign.Check(env, keys)
	if err != nil {
		return refuse(refusal(err))
	}
	for _, f := range checked.Manifest.Files {
		if err := checkFile(*dir, f); err != nil {
			var e *releasesign.Error
			if errors.As(err, &e) {
				return refuse(e.Code, f.Name+": "+e.Detail)
			}
			return failure("%v", err)
		}
	}
	printRelease(stdout, checked)
	return 0
}

// checkFile checks that the file f of a release folder holds exactly the
// bytes the manifest names. A refusal is a *releasesign.Error.
func checkFile(dir string, f releasesign.File) error {
	fh, err := os.Open(filepath.Join(dir, f.Name))
	if err != nil {
		return fmt.Errorf("cannot read %s in %s: %v", f.Name, dir, cause(err))
	}
	defer fh.Close()
	fi, err := fh.Stat()
	if err != nil {
		return fmt.Errorf("cannot read %s in %s: %v", f.Name, dir, cause(err))
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%s in %s is not a regular file", f.Name, dir)
	}
	if err := releasesign.Verify(fh, f, nil); err != nil {
		if releasesign.CodeOf(err) != "" {
			return err
		}
		return fmt.Errorf("cannot read %s in %s: %v", f.Name, dir, cause(err))
	}
	return nil
}

func refusal(err error) (string, string) {
	var e *releasesign.Error
	if errors.As(err, &e) {
		return e.Code, e.Detail
	}
	return releasesign.CodeInvalidManifest, err.Error()
}

// readPrivateKey reads a PKCS#8 PEM Ed25519 private key.
func readPrivateKey(name string) (ed25519.PrivateKey, error) {
	raw, err := os.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("cannot read the key %s: %v", name, cause(err))
	}
	block, _ := pem.Decode(raw)
	if block == nil || block.Type != pemType {
		return nil, fmt.Errorf("%s is not a PEM private key made by release-tool keygen", name)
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

// readAtMost reads at most limit bytes of a file. Its errors keep the path:
// callers drop it with cause.
func readAtMost(name string, limit int64) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, limit))
}

// writeAtomic writes data to name through a temporary sibling and a rename.
func writeAtomic(name string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(name), ".release-tool-*")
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
	// An envelope is public: readable by everyone, like the binaries.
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
