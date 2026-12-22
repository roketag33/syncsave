// Package catalogsign signs and checks the catalogues of Adapters sent by the
// Service (AD-09, E03). A catalogue travels in an envelope that keeps its
// exact bytes in base64 and an Ed25519 signature over them:
//
//	{"format": "syncsave-signed-catalog-v1", "key_id": "<16 hex>",
//	 "catalog": "<base64 of the catalogue JSON>", "signature": "<base64, 64 bytes>"}
//
// The signed message is "syncsave-signed-catalog-v1\n" followed by the bytes
// of the catalogue: the prefix separates it from any other use of an Ed25519
// key (the key of the binaries, AD-24, is another key). The signature is
// checked before anything of the catalogue is read (E03-REQ-08); then the
// format version, the version of the Daemon and the whole catalogue are
// checked by package adapters, the same rules as the embedded catalogue
// (INV-2). A refusal is an *Error with a stable code.
//
// The trusted public keys are embedded in the binaries (catalog/keys.json);
// the private key is a secret of a protected GitHub environment (AD-24),
// never in the repository, on roketlab nor in a binary. The contract is
// contracts/catalog/signed-catalog.md.
package catalogsign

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
	"slices"

	"github.com/roketag33/syncsave/catalog"
	"github.com/roketag33/syncsave/internal/core/adapters"
)

// Formats of the envelope and of the list of trusted keys.
const (
	EnvelopeFormat = "syncsave-signed-catalog-v1"
	KeysFormat     = "syncsave-catalog-keys-v1"
)

// MaxEnvelopeBytes bounds an envelope: 8 MiB.
const MaxEnvelopeBytes = 8 << 20

// messagePrefix starts every signed message (domain separation).
const messagePrefix = EnvelopeFormat + "\n"

// Stable codes of a refusal.
const (
	// CodeInvalidEnvelope: the envelope is too large, is not one strict JSON
	// object, has another format, or holds invalid base64.
	CodeInvalidEnvelope = "invalid_envelope"
	// CodeNoTrustedKey: the set of trusted keys is empty.
	CodeNoTrustedKey = "no_trusted_key"
	// CodeUntrustedKey: key_id names no trusted key.
	CodeUntrustedKey = "untrusted_key"
	// CodeInvalidSignature: the signature does not match the catalogue.
	CodeInvalidSignature = "invalid_signature"
	// CodeUnsupportedFormat: the catalogue has a format_version this Core
	// does not read.
	CodeUnsupportedFormat = "unsupported_catalog_format"
	// CodeDaemonTooOld: the catalogue needs a newer Daemon.
	CodeDaemonTooOld = "daemon_too_old"
	// CodeInvalidCatalog: the catalogue breaks a rule of package adapters
	// (schema, deny list, unknown key family or strategy...).
	CodeInvalidCatalog = "invalid_catalog"
)

// Error is a refusal of an envelope.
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
// SHA-256 of its 32 raw bytes.
func KeyID(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:])[:16]
}

// KeySet is a set of trusted public keys, by key id. Several keys may be
// trusted at once (rotation); removing a key revokes its catalogues.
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

// keysFile is the JSON form of catalog/keys.json.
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

// ParseKeys reads a list of trusted keys (format syncsave-catalog-keys-v1).
// It refuses an unknown field, a key that is not 32 bytes of strict
// base64, a key_id that does not match its key, and a key listed twice.
func ParseKeys(data []byte) (*KeySet, error) {
	var f keysFile
	if err := decodeStrict(data, &f); err != nil {
		return nil, fmt.Errorf("trusted keys: %w", err)
	}
	if f.Format != KeysFormat {
		return nil, fmt.Errorf("trusted keys: format %q, want %q", f.Format, KeysFormat)
	}
	s := NewKeySet()
	for i, k := range f.Keys {
		raw, err := base64.StdEncoding.Strict().DecodeString(k.PublicKey)
		if err != nil || len(raw) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("trusted keys: key %d is not 32 bytes of base64", i)
		}
		pub := ed25519.PublicKey(raw)
		if id := KeyID(pub); id != k.KeyID {
			return nil, fmt.Errorf("trusted keys: key %d has key_id %q, its key gives %q", i, k.KeyID, id)
		}
		if _, dup := s.keys[k.KeyID]; dup {
			return nil, fmt.Errorf("trusted keys: key %q is listed twice", k.KeyID)
		}
		s.keys[k.KeyID] = pub
	}
	return s, nil
}

// EmbeddedKeys returns the trusted keys embedded in the binary
// (catalog/keys.json). An empty list gives an empty set: every received
// catalogue is then refused with no_trusted_key.
func EmbeddedKeys() (*KeySet, error) { return ParseKeys(catalog.TrustedKeys()) }

// envelope is the JSON form of a signed catalogue.
type envelope struct {
	Format    string `json:"format"`
	KeyID     string `json:"key_id"`
	Catalog   string `json:"catalog"`
	Signature string `json:"signature"`
}

func message(cat []byte) []byte {
	return append([]byte(messagePrefix), cat...)
}

// Sign returns the envelope of the catalogue bytes catalogJSON, signed by
// priv: indented JSON ending with a newline. It does not judge the
// catalogue: catalog-tool validates it first.
func Sign(catalogJSON []byte, priv ed25519.PrivateKey) ([]byte, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return nil, errors.New("catalogsign: the private key is not an Ed25519 key")
	}
	if len(catalogJSON) == 0 {
		return nil, errors.New("catalogsign: empty catalogue")
	}
	pub, ok := priv.Public().(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("catalogsign: the private key has no Ed25519 public key")
	}
	env := envelope{
		Format:    EnvelopeFormat,
		KeyID:     KeyID(pub),
		Catalog:   base64.StdEncoding.EncodeToString(catalogJSON),
		Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(priv, message(catalogJSON))),
	}
	out, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return nil, err
	}
	out = append(out, '\n')
	if len(out) > MaxEnvelopeBytes {
		return nil, fmt.Errorf("catalogsign: the envelope would be larger than %d bytes", MaxEnvelopeBytes)
	}
	return out, nil
}

// Opened is an envelope whose signature matched a trusted key.
type Opened struct {
	KeyID   string
	Catalog []byte
}

// Open checks an envelope and returns the catalogue bytes it signs. In
// order: size, strict JSON (one object, no unknown field), format, strict
// base64, a trusted key, the Ed25519 signature. Nothing of the catalogue is
// read before the signature matched.
func Open(env []byte, keys *KeySet) (Opened, error) {
	if len(env) > MaxEnvelopeBytes {
		return Opened{}, refuse(CodeInvalidEnvelope, "the envelope is larger than %d bytes", MaxEnvelopeBytes)
	}
	var e envelope
	if err := decodeStrict(env, &e); err != nil {
		return Opened{}, refuse(CodeInvalidEnvelope, "%v", err)
	}
	if e.Format != EnvelopeFormat {
		return Opened{}, refuse(CodeInvalidEnvelope, "format %q, want %q", e.Format, EnvelopeFormat)
	}
	if e.KeyID == "" {
		return Opened{}, refuse(CodeInvalidEnvelope, "no key_id")
	}
	cat, err := base64.StdEncoding.Strict().DecodeString(e.Catalog)
	if err != nil || len(cat) == 0 {
		return Opened{}, refuse(CodeInvalidEnvelope, "catalog is not non-empty strict base64")
	}
	sig, err := base64.StdEncoding.Strict().DecodeString(e.Signature)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return Opened{}, refuse(CodeInvalidEnvelope, "signature is not %d bytes of strict base64", ed25519.SignatureSize)
	}
	if keys.Len() == 0 {
		return Opened{}, refuse(CodeNoTrustedKey, "this binary trusts no catalogue key")
	}
	pub, ok := keys.lookup(e.KeyID)
	if !ok {
		return Opened{}, refuse(CodeUntrustedKey, "key %q is not trusted", e.KeyID)
	}
	if !ed25519.Verify(pub, message(cat), sig) {
		return Opened{}, refuse(CodeInvalidSignature, "the signature of key %q does not match the catalogue", e.KeyID)
	}
	return Opened{KeyID: e.KeyID, Catalog: cat}, nil
}

// Checked is an envelope whose catalogue may be used.
type Checked struct {
	KeyID string
	// Raw holds the exact bytes of the catalogue.
	Raw     []byte
	Catalog *adapters.Catalog
}

// Check opens an envelope, then checks its catalogue: the format version
// (unsupported_catalog_format), the version of the Daemon when
// daemonVersion is not empty (daemon_too_old), then every rule of
// adapters.Parse (invalid_catalog).
func Check(env []byte, keys *KeySet, daemonVersion string) (*Checked, error) {
	opened, err := Open(env, keys)
	if err != nil {
		return nil, err
	}
	h, err := adapters.ReadHeader(opened.Catalog)
	if err != nil {
		return nil, refuse(CodeInvalidCatalog, "%v", err)
	}
	if h.FormatVersion != adapters.FormatVersion {
		return nil, refuse(CodeUnsupportedFormat, "format_version %d is not read by this binary (it reads %d)", h.FormatVersion, adapters.FormatVersion)
	}
	if daemonVersion != "" && !adapters.SupportsDaemon(h.MinDaemonVersion, daemonVersion) {
		return nil, refuse(CodeDaemonTooOld, "catalogue %d needs a Daemon %s or newer, this one is %s", h.CatalogVersion, h.MinDaemonVersion, daemonVersion)
	}
	c, err := adapters.Parse(opened.Catalog)
	if err != nil {
		return nil, refuse(CodeInvalidCatalog, "%v", err)
	}
	return &Checked{KeyID: opened.KeyID, Raw: opened.Catalog, Catalog: c}, nil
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
