package licence

import (
	"bytes"
	"crypto/ed25519"
	_ "embed"
	"encoding/base64"
	"fmt"
	"slices"
)

// KeysFormat is the format of the list of trusted licence keys.
const KeysFormat = "syncsave-licence-keys-v1"

// keysJSON is the list of trusted public keys embedded in the binaries. It
// is empty until the key pair of production exists (E04, AD-24): a Daemon
// without a trusted key does not check the licence and leaves the decision
// to the Service. Only public keys go here; the private key lives in a
// Docker secret on roketlab, never in the repository nor in an image. The
// licence keys are another root of trust than the catalogue keys.
//
//go:embed keys.json
var keysJSON []byte

// KeySet is a set of trusted public keys, by key id.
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
	return sortedKeys(s.keys)
}

func (s *KeySet) lookup(id string) (ed25519.PublicKey, bool) {
	if s == nil {
		return nil, false
	}
	k, ok := s.keys[id]
	return k, ok
}

// keysFile is the JSON form of keys.json.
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

// ParseKeys reads a list of trusted keys (format syncsave-licence-keys-v1).
// It refuses an unknown field, a key that is not 32 bytes of strict
// base64, a key_id that does not match its key, and a key listed twice.
func ParseKeys(data []byte) (*KeySet, error) {
	var f keysFile
	if err := decodeStrict(data, &f); err != nil {
		return nil, fmt.Errorf("trusted licence keys: %w", err)
	}
	if f.Format != KeysFormat {
		return nil, fmt.Errorf("trusted licence keys: format %q, want %q", f.Format, KeysFormat)
	}
	s := NewKeySet()
	for i, k := range f.Keys {
		raw, err := base64.StdEncoding.Strict().DecodeString(k.PublicKey)
		if err != nil || len(raw) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("trusted licence keys: key %d is not 32 bytes of base64", i)
		}
		pub := ed25519.PublicKey(raw)
		if id := KeyID(pub); id != k.KeyID {
			return nil, fmt.Errorf("trusted licence keys: key %d has key_id %q, its key gives %q", i, k.KeyID, id)
		}
		if _, dup := s.keys[k.KeyID]; dup {
			return nil, fmt.Errorf("trusted licence keys: key %q is listed twice", k.KeyID)
		}
		s.keys[k.KeyID] = pub
	}
	return s, nil
}

// EmbeddedKeys returns the trusted licence keys embedded in the binary. An
// empty list gives an empty set.
func EmbeddedKeys() (*KeySet, error) { return ParseKeys(bytes.Clone(keysJSON)) }
