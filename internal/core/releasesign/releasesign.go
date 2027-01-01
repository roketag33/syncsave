// Package releasesign signs and checks the manifest of the client binaries
// (AD-24, story 4.1). The founder signs a manifest that names, for one
// version, each binary by its kind, target, name, size and SHA-256; the
// Service publishes it as it is; the Daemon checks it before any update.
// A manifest travels in an envelope that keeps its exact bytes in base64
// and an Ed25519 signature over them:
//
//	{"format": "syncsave-signed-release-v1", "key_id": "<16 hex>",
//	 "manifest": "<base64 of the manifest JSON>", "signature": "<base64, 64 bytes>"}
//
// The signed message is "syncsave-signed-release-v1\n" followed by the bytes
// of the manifest: the prefix differs from the one of the catalogue
// (internal/core/catalogsign), so that a signature never counts for the
// other use. The key is another key too: cmd/release-tool refuses a key of
// the catalogue. The signature is checked before anything of the manifest
// is read. A refusal is an *Error with a stable code, which never holds a
// path nor a key.
//
// Versions are ordered by the version of the manifest only, never by a
// date of a device nor of a file (INV-16). The trusted public keys are
// embedded in the binaries (packaging/keys/distribution.json); the private
// key stays on the workstation of the founder. The contract is
// contracts/distribution/manifest.md.
package releasesign

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/roketag33/syncsave/packaging/keys"
)

// Formats of the envelope, of the manifest and of the list of trusted keys.
const (
	EnvelopeFormat = "syncsave-signed-release-v1"
	ManifestFormat = "syncsave-release-manifest-v1"
	KeysFormat     = "syncsave-release-keys-v1"
)

// Bounds of a manifest.
const (
	// MaxEnvelopeBytes bounds an envelope: 1 MiB.
	MaxEnvelopeBytes = 1 << 20
	// MaxFiles bounds the files of a manifest.
	MaxFiles = 64
	// MaxFileBytes bounds the size of one file: 2 GiB.
	MaxFileBytes int64 = 2 << 30
)

// ManifestFileName is the name of the envelope in a published folder, next
// to the files it names: no file of a manifest may take it.
const ManifestFileName = "manifest.json"

// messagePrefix starts every signed message (domain separation).
const messagePrefix = EnvelopeFormat + "\n"

// Kinds of file.
const (
	// KindDaemon is the Daemon alone.
	KindDaemon = "daemon"
	// KindDesktop is the installer of the application and of the Daemon:
	// NSIS on windows-amd64, AppImage on linux-amd64, disk image on
	// darwin-universal.
	KindDesktop = "desktop"
	// KindMuOS is the .muxzip package of the muOS console (story 6.4): the
	// application folder with the Daemon, on linux-arm64.
	KindMuOS = "muos"
	// KindDecky is the .zip of the Decky plugin of the Steam Deck (story
	// 4.7), on linux-amd64: a player installs it by hand from the download
	// page, no Daemon installs it.
	KindDecky = "decky"
	// KindAndroid is the APK of the Android application (story 10.7), signed
	// by its Android key besides this manifest; it installs itself.
	KindAndroid = "android"
)

// Targets of a file.
const (
	TargetWindowsAMD64 = "windows-amd64"
	TargetLinuxAMD64   = "linux-amd64"
	TargetLinuxARM64   = "linux-arm64"
	TargetLinuxARMv7   = "linux-armv7"
	TargetAndroidARM64 = "android-arm64"
	// TargetDarwinUniversal is a Mac, whatever its chip: one file for both.
	TargetDarwinUniversal = "darwin-universal"
)

// The kinds and targets this source knows. Only signing is limited to them
// (ValidateKnown): a reader accepts any well-formed one, so that a Daemon
// already installed still reads the manifest of a later version that names
// a file for a new platform (E04-REQ-122).
var (
	kinds   = []string{KindDaemon, KindDesktop, KindMuOS, KindDecky, KindAndroid}
	targets = []string{TargetWindowsAMD64, TargetLinuxAMD64, TargetLinuxARM64, TargetLinuxARMv7, TargetAndroidARM64, TargetDarwinUniversal}
)

// Stable codes of a refusal, exposed as they are by the Daemon.
const (
	// CodeInvalidManifest: the envelope or the manifest is too large, is not
	// one strict JSON object, has another format, holds invalid base64, or
	// breaks a rule of the manifest.
	CodeInvalidManifest = "update_invalid_manifest"
	// CodeNoTrustedKey: the set of trusted keys is empty.
	CodeNoTrustedKey = "update_no_trusted_key"
	// CodeUntrustedKey: key_id names no trusted key.
	CodeUntrustedKey = "update_untrusted_key"
	// CodeInvalidSignature: the signature does not match the manifest.
	CodeInvalidSignature = "update_invalid_signature"
	// CodeSizeMismatch: a binary does not have the size of the manifest.
	CodeSizeMismatch = "update_size_mismatch"
	// CodeDigestMismatch: a binary does not have the SHA-256 of the manifest.
	CodeDigestMismatch = "update_digest_mismatch"
)

// Error is a refusal. Code is stable; Detail names no path and no key.
type Error struct {
	Code   string
	Detail string
}

func (e *Error) Error() string {
	if e.Detail == "" {
		return e.Code
	}
	return e.Code + ": " + e.Detail
}

func refuse(code, format string, args ...any) *Error {
	return &Error{Code: code, Detail: fmt.Sprintf(format, args...)}
}

// CodeOf returns the code of a refusal, "" when err is not one.
func CodeOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// KeyID names a public key: the first 16 lower-case hex digits of the
// SHA-256 of its 32 raw bytes, as catalogsign.KeyID does, so that a key of
// the catalogue is recognised by its id.
func KeyID(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:])[:16]
}

// KeySet is a set of trusted public keys, by key id. Several keys may be
// trusted at once (rotation); removing a key revokes its manifests.
type KeySet struct {
	keys map[string]ed25519.PublicKey
}

// NewKeySet returns the set of the given keys; a key that is not 32 bytes
// long is left out. No key gives an empty set, which trusts nothing.
func NewKeySet(pubs ...ed25519.PublicKey) *KeySet {
	s := &KeySet{keys: map[string]ed25519.PublicKey{}}
	for _, p := range pubs {
		if len(p) == ed25519.PublicKeySize {
			s.keys[KeyID(p)] = slices.Clone(p)
		}
	}
	return s
}

// Len returns the number of keys; 0 for a nil set.
func (s *KeySet) Len() int {
	if s == nil {
		return 0
	}
	return len(s.keys)
}

// IDs returns the key ids of the set, sorted.
func (s *KeySet) IDs() []string {
	if s == nil {
		return nil
	}
	ids := make([]string, 0, len(s.keys))
	for id := range s.keys {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func (s *KeySet) lookup(id string) (ed25519.PublicKey, bool) {
	if s == nil {
		return nil, false
	}
	k, ok := s.keys[id]
	return k, ok
}

// keysFile is the JSON form of packaging/keys/distribution.json.
type keysFile struct {
	Format string     `json:"format"`
	Keys   []keyEntry `json:"keys"`
}

// keyEntry is a trusted public key; Note is free text for the maintainer.
type keyEntry struct {
	KeyID     string `json:"key_id"`
	PublicKey string `json:"public_key"`
	Note      string `json:"note,omitempty"`
}

// ParseKeys reads a list of trusted keys (format syncsave-release-keys-v1).
// It refuses an unknown field, a key that is not 32 bytes of strict
// base64, a key_id that does not match its key, and a key listed twice.
func ParseKeys(data []byte) (*KeySet, error) {
	var f keysFile
	if err := decodeStrict(data, &f); err != nil {
		return nil, fmt.Errorf("distribution keys: %w", err)
	}
	if f.Format != KeysFormat {
		return nil, fmt.Errorf("distribution keys: format %q, want %q", f.Format, KeysFormat)
	}
	s := NewKeySet()
	for i, k := range f.Keys {
		raw, err := base64.StdEncoding.Strict().DecodeString(k.PublicKey)
		if err != nil || len(raw) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("distribution keys: key %d is not 32 bytes of base64", i)
		}
		pub := ed25519.PublicKey(raw)
		if id := KeyID(pub); id != k.KeyID {
			return nil, fmt.Errorf("distribution keys: key %d has key_id %q, its key gives %q", i, k.KeyID, id)
		}
		if _, dup := s.keys[k.KeyID]; dup {
			return nil, fmt.Errorf("distribution keys: key %q is listed twice", k.KeyID)
		}
		s.keys[k.KeyID] = pub
	}
	return s, nil
}

// EmbeddedKeys returns the trusted keys embedded in the binary
// (packaging/keys/distribution.json). An empty list gives an empty set: the
// Daemon then asks the Service nothing and refuses every remote update
// (E04-REQ-34).
func EmbeddedKeys() (*KeySet, error) { return ParseKeys(keys.Distribution()) }

// File is a binary named by a manifest.
type File struct {
	// Kind is KindDaemon, KindDesktop, KindMuOS, KindDecky or KindAndroid, or
	// a kind made after this binary, which ignores it.
	Kind string `json:"kind"`
	// Target is one of the targets, such as linux-amd64, or a target made
	// after this binary, which ignores it.
	Target string `json:"target"`
	// Name is the name of the file, served under /v1/releases/files/{name}.
	Name string `json:"name"`
	// Size is its size in bytes, from 1 byte to MaxFileBytes.
	Size int64 `json:"size"`
	// SHA256 is the SHA-256 of its bytes, 64 lower-case hex digits.
	SHA256 string `json:"sha256"`
}

// Manifest is the signed list of the binaries of one version. It holds no
// date: only Version orders the releases (INV-16).
type Manifest struct {
	Format  string `json:"format"`
	Version string `json:"version"`
	Files   []File `json:"files"`
}

var (
	// releaseVersion is a strict X.Y.Z: no prefix, no leading zero.
	releaseVersion = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	filePattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	// labelPattern is the form of a kind and of a target (E04-REQ-123).
	labelPattern  = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	digestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// ValidReleaseVersion reports whether v is a strict X.Y.Z version, the only
// form a manifest takes.
func ValidReleaseVersion(v string) bool {
	if !releaseVersion.MatchString(v) {
		return false
	}
	_, err := ParseVersion(v)
	return err == nil
}

// ValidFileName reports whether name may name a file of a manifest: 1 to
// 128 letters, digits, '.', '_' or '-', starting with a letter or a digit,
// and not the name of the envelope itself.
func ValidFileName(name string) bool {
	return filePattern.MatchString(name) && name != ManifestFileName
}

// Validate checks a manifest as a reader does: its format, a strict X.Y.Z
// version, 1 to MaxFiles files whose kind and target are well-formed (1 to
// 32 lower-case letters, digits or '-', starting with a letter), valid and
// unique names, one file at most per kind and target, sizes from 1 byte to
// MaxFileBytes and SHA-256 digests in lower-case hex. A kind or a target
// this binary does not know is accepted and its file ignored, as no Daemon
// looks it up (E04-REQ-122); the other rules hold for such a file too.
func (m Manifest) Validate() error {
	if m.Format != ManifestFormat {
		return fmt.Errorf("format %q, want %q", m.Format, ManifestFormat)
	}
	if !ValidReleaseVersion(m.Version) {
		return fmt.Errorf("version %q is not X.Y.Z", m.Version)
	}
	if len(m.Files) == 0 || len(m.Files) > MaxFiles {
		return fmt.Errorf("%d files, want 1 to %d", len(m.Files), MaxFiles)
	}
	names := map[string]bool{}
	pairs := map[[2]string]bool{}
	for i, f := range m.Files {
		switch {
		case !labelPattern.MatchString(f.Kind):
			return fmt.Errorf("file %d: invalid kind %q", i, f.Kind)
		case !labelPattern.MatchString(f.Target):
			return fmt.Errorf("file %d: invalid target %q", i, f.Target)
		case !ValidFileName(f.Name):
			return fmt.Errorf("file %d: invalid name %q", i, f.Name)
		case f.Size < 1 || f.Size > MaxFileBytes:
			return fmt.Errorf("file %d: size %d, want 1 to %d bytes", i, f.Size, MaxFileBytes)
		case !digestPattern.MatchString(f.SHA256):
			return fmt.Errorf("file %d: sha256 is not 64 lower-case hex digits", i)
		case names[f.Name]:
			return fmt.Errorf("file %d: name %q is listed twice", i, f.Name)
		case pairs[[2]string{f.Kind, f.Target}]:
			return fmt.Errorf("file %d: a second %s file for %s", i, f.Kind, f.Target)
		}
		names[f.Name] = true
		pairs[[2]string{f.Kind, f.Target}] = true
	}
	return nil
}

// ValidateKnown checks a manifest before it is signed: Validate, and only
// kinds and targets this source knows, so that a typing mistake is never
// published (E04-REQ-124).
func (m Manifest) ValidateKnown() error {
	if err := m.Validate(); err != nil {
		return err
	}
	for i, f := range m.Files {
		if !slices.Contains(kinds, f.Kind) {
			return fmt.Errorf("file %d: unknown kind %q", i, f.Kind)
		}
		if !slices.Contains(targets, f.Target) {
			return fmt.Errorf("file %d: unknown target %q", i, f.Target)
		}
	}
	return nil
}

// Lookup returns the file of a kind and a target.
func (m Manifest) Lookup(kind, target string) (File, bool) {
	for _, f := range m.Files {
		if f.Kind == kind && f.Target == target {
			return f, true
		}
	}
	return File{}, false
}

// Named returns the file of a name.
func (m Manifest) Named(name string) (File, bool) {
	for _, f := range m.Files {
		if f.Name == name {
			return f, true
		}
	}
	return File{}, false
}

// Canonical returns the canonical bytes of a manifest to sign: compact JSON,
// fields in the order format, version, files, the files sorted by name,
// each with kind, target, name, size, sha256. It refuses what ValidateKnown
// refuses.
func Canonical(m Manifest) ([]byte, error) {
	if err := m.ValidateKnown(); err != nil {
		return nil, err
	}
	c := Manifest{Format: m.Format, Version: m.Version, Files: slices.Clone(m.Files)}
	slices.SortFunc(c.Files, func(a, b File) int { return strings.Compare(a.Name, b.Name) })
	return json.Marshal(c)
}

// ParseManifest reads the bytes of a manifest strictly (one JSON object, no
// unknown field) and validates it. Call it on bytes whose signature was
// verified: Check does both.
func ParseManifest(raw []byte) (Manifest, error) {
	var m Manifest
	if err := decodeStrict(raw, &m); err != nil {
		return Manifest{}, err
	}
	if err := m.Validate(); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// envelope is the JSON form of a signed manifest.
type envelope struct {
	Format    string `json:"format"`
	KeyID     string `json:"key_id"`
	Manifest  string `json:"manifest"`
	Signature string `json:"signature"`
}

func message(manifest []byte) []byte {
	return append([]byte(messagePrefix), manifest...)
}

// Sign returns the envelope of m in its canonical form, signed by priv:
// indented JSON ending with a newline.
func Sign(m Manifest, priv ed25519.PrivateKey) ([]byte, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return nil, errors.New("releasesign: the private key is not an Ed25519 key")
	}
	pub, ok := priv.Public().(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("releasesign: the private key has no Ed25519 public key")
	}
	raw, err := Canonical(m)
	if err != nil {
		return nil, fmt.Errorf("releasesign: invalid manifest: %w", err)
	}
	env := envelope{
		Format:    EnvelopeFormat,
		KeyID:     KeyID(pub),
		Manifest:  base64.StdEncoding.EncodeToString(raw),
		Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(priv, message(raw))),
	}
	out, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return nil, err
	}
	out = append(out, '\n')
	if len(out) > MaxEnvelopeBytes {
		return nil, fmt.Errorf("releasesign: the envelope would be larger than %d bytes", MaxEnvelopeBytes)
	}
	return out, nil
}

// decodeEnvelope reads the envelope without checking its signature: size,
// strict JSON, format, key id present, strict base64.
func decodeEnvelope(env []byte) (e envelope, manifest, sig []byte, err error) {
	if len(env) > MaxEnvelopeBytes {
		return e, nil, nil, refuse(CodeInvalidManifest, "the envelope is larger than %d bytes", MaxEnvelopeBytes)
	}
	if err := decodeStrict(env, &e); err != nil {
		return e, nil, nil, refuse(CodeInvalidManifest, "envelope: %v", err)
	}
	if e.Format != EnvelopeFormat {
		return e, nil, nil, refuse(CodeInvalidManifest, "envelope format %q, want %q", e.Format, EnvelopeFormat)
	}
	if e.KeyID == "" {
		return e, nil, nil, refuse(CodeInvalidManifest, "the envelope names no key_id")
	}
	manifest, err = base64.StdEncoding.Strict().DecodeString(e.Manifest)
	if err != nil || len(manifest) == 0 {
		return e, nil, nil, refuse(CodeInvalidManifest, "manifest is not non-empty strict base64")
	}
	sig, err = base64.StdEncoding.Strict().DecodeString(e.Signature)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return e, nil, nil, refuse(CodeInvalidManifest, "signature is not %d bytes of strict base64", ed25519.SignatureSize)
	}
	return e, manifest, sig, nil
}

// Opened is an envelope whose signature matched a trusted key.
type Opened struct {
	KeyID    string
	Manifest []byte
}

// Open checks an envelope and returns the manifest bytes it signs. In
// order: size, strict JSON (one object, no unknown field), format, strict
// base64, a trusted key, the Ed25519 signature. Nothing of the manifest is
// read before the signature matched.
func Open(env []byte, keys *KeySet) (Opened, error) {
	e, manifest, sig, err := decodeEnvelope(env)
	if err != nil {
		return Opened{}, err
	}
	if keys.Len() == 0 {
		return Opened{}, refuse(CodeNoTrustedKey, "this binary trusts no distribution key")
	}
	pub, ok := keys.lookup(e.KeyID)
	if !ok {
		return Opened{}, refuse(CodeUntrustedKey, "the key of the envelope is not trusted")
	}
	if !ed25519.Verify(pub, message(manifest), sig) {
		return Opened{}, refuse(CodeInvalidSignature, "the signature does not match the manifest")
	}
	return Opened{KeyID: e.KeyID, Manifest: manifest}, nil
}

// Checked is an envelope whose manifest may be used.
type Checked struct {
	KeyID string
	// Raw holds the exact bytes of the manifest.
	Raw      []byte
	Manifest Manifest
}

// Check opens an envelope, then reads and validates its manifest
// (update_invalid_manifest).
func Check(env []byte, keys *KeySet) (*Checked, error) {
	opened, err := Open(env, keys)
	if err != nil {
		return nil, err
	}
	m, err := ParseManifest(opened.Manifest)
	if err != nil {
		return nil, refuse(CodeInvalidManifest, "%v", err)
	}
	return &Checked{KeyID: opened.KeyID, Raw: opened.Manifest, Manifest: m}, nil
}

// PeekManifest reads the manifest of an envelope WITHOUT checking its
// signature. The Service uses it only to know which file names it may
// serve; nothing read here may be trusted: the Daemon checks the signature
// and every file itself.
func PeekManifest(env []byte) (Manifest, error) {
	_, manifest, _, err := decodeEnvelope(env)
	if err != nil {
		return Manifest{}, err
	}
	m, err := ParseManifest(manifest)
	if err != nil {
		return Manifest{}, refuse(CodeInvalidManifest, "%v", err)
	}
	return m, nil
}

// Verify reads r to its end and checks that it holds exactly the bytes of
// f: CodeSizeMismatch when it is shorter or longer than f.Size (it reads
// f.Size+1 bytes at most), CodeDigestMismatch when its SHA-256 differs.
// Every byte read is also written to w when w is not nil.
func Verify(r io.Reader, f File, w io.Writer) error {
	h := sha256.New()
	var dst io.Writer = h
	if w != nil {
		dst = io.MultiWriter(h, w)
	}
	n, err := io.Copy(dst, io.LimitReader(r, f.Size+1))
	if err != nil {
		return err
	}
	if n != f.Size {
		return refuse(CodeSizeMismatch, "%d bytes, the manifest says %d", n, f.Size)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != f.SHA256 {
		return refuse(CodeDigestMismatch, "the SHA-256 of the file differs from the manifest")
	}
	return nil
}

// Version is a semantic version X.Y.Z[-pre][+build].
type Version struct {
	Major, Minor, Patch uint64
	// Pre holds the identifiers of the pre-release, nil for a release.
	Pre []string
}

// ParseVersion reads a semantic version X.Y.Z[-pre][+build]: numbers
// without leading zero, pre-release identifiers of [0-9A-Za-z-], numeric
// ones without leading zero. The build metadata is ignored.
func ParseVersion(s string) (Version, error) {
	core := s
	if i := strings.IndexByte(core, '+'); i >= 0 {
		build := core[i+1:]
		core = core[:i]
		if !validIdentifiers(build, false) {
			return Version{}, fmt.Errorf("version %q: invalid build metadata", s)
		}
	}
	var pre string
	hasPre := false
	if i := strings.IndexByte(core, '-'); i >= 0 {
		pre, core, hasPre = core[i+1:], core[:i], true
	}
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return Version{}, fmt.Errorf("version %q is not X.Y.Z", s)
	}
	var nums [3]uint64
	for i, p := range parts {
		n, ok := number(p)
		if !ok {
			return Version{}, fmt.Errorf("version %q: %q is not a number without leading zero", s, p)
		}
		nums[i] = n
	}
	v := Version{Major: nums[0], Minor: nums[1], Patch: nums[2]}
	if hasPre {
		if !validIdentifiers(pre, true) {
			return Version{}, fmt.Errorf("version %q: invalid pre-release", s)
		}
		v.Pre = strings.Split(pre, ".")
	}
	return v, nil
}

// number reads a decimal number without sign nor leading zero.
func number(s string) (uint64, bool) {
	if s == "" || (len(s) > 1 && s[0] == '0') {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseUint(s, 10, 64)
	return n, err == nil
}

// validIdentifiers checks dot-separated identifiers of [0-9A-Za-z-]; for a
// pre-release, a numeric identifier has no leading zero.
func validIdentifiers(s string, pre bool) bool {
	if s == "" {
		return false
	}
	for _, id := range strings.Split(s, ".") {
		if id == "" {
			return false
		}
		numeric := true
		for i := 0; i < len(id); i++ {
			c := id[i]
			switch {
			case c >= '0' && c <= '9':
			case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '-':
				numeric = false
			default:
				return false
			}
		}
		if pre && numeric && len(id) > 1 && id[0] == '0' {
			return false
		}
	}
	return true
}

// Compare orders two versions by semantic version precedence: -1 when a
// comes before b, 0 when they are equal, +1 after. A pre-release comes
// before its release (0.1.0-dev < 0.1.0); the build metadata is ignored.
func Compare(a, b Version) int {
	for _, d := range [][2]uint64{{a.Major, b.Major}, {a.Minor, b.Minor}, {a.Patch, b.Patch}} {
		if d[0] != d[1] {
			if d[0] < d[1] {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(a.Pre) == 0 && len(b.Pre) == 0:
		return 0
	case len(a.Pre) == 0:
		return 1
	case len(b.Pre) == 0:
		return -1
	}
	for i := 0; i < len(a.Pre) && i < len(b.Pre); i++ {
		if c := compareIdentifier(a.Pre[i], b.Pre[i]); c != 0 {
			return c
		}
	}
	switch {
	case len(a.Pre) < len(b.Pre):
		return -1
	case len(a.Pre) > len(b.Pre):
		return 1
	}
	return 0
}

// compareIdentifier compares two pre-release identifiers: numeric ones by
// value, before alphanumeric ones, which compare in ASCII order.
func compareIdentifier(a, b string) int {
	na, aNum := number(a)
	nb, bNum := number(b)
	switch {
	case aNum && bNum:
		switch {
		case na < nb:
			return -1
		case na > nb:
			return 1
		}
		return 0
	case aNum:
		return -1
	case bNum:
		return 1
	}
	return strings.Compare(a, b)
}

// CompareStrings parses and compares two versions (see Compare).
func CompareStrings(a, b string) (int, error) {
	va, err := ParseVersion(a)
	if err != nil {
		return 0, err
	}
	vb, err := ParseVersion(b)
	if err != nil {
		return 0, err
	}
	return Compare(va, vb), nil
}

// decodeStrict decodes one JSON object without unknown fields nor trailing
// data.
func decodeStrict(data []byte, v any) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return errors.New("not a JSON object")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("unexpected data after the JSON object")
	}
	return nil
}
