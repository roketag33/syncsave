// Package credentials seals the storage credentials of the Players
// (E08-REQ-06). The Service keeps the application password of the storage
// of a Player only sealed with AES-256-GCM under a key of 32 bytes read from
// a file (a Docker secret, SYNCSAVE_STORAGE_KEY_FILE), and opens it only to
// give it back to the Devices of that Player: it serves the storage alone,
// never the Service (INV-20).
//
// A sealed value is a random 12-byte nonce followed by the GCM ciphertext
// and its 16-byte tag. The additional data, chosen by the caller, binds it
// to its Player and its storage (the API uses player_id|kind|url|username),
// so that a value copied to another Player or another storage does not
// open.
//
// No error of this package holds a key, a plaintext or the content of the
// key file.
package credentials

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
)

// KeySize is the size in bytes of a key: AES-256.
const KeySize = 32

// nonceSize is the size of the random nonce at the head of a sealed value,
// the standard GCM nonce.
const nonceSize = 12

// Errors of the package; their text never holds a secret.
var (
	// ErrInvalidKey: the key is not KeySize bytes, or the key file does
	// not hold exactly KeySize bytes in standard base64.
	ErrInvalidKey = errors.New("credentials: the key must be 32 bytes, written in standard base64 in the key file")
	// ErrUnseal: a sealed value does not open with this key and this
	// additional data: another key, another Player, or altered bytes.
	ErrUnseal = errors.New("credentials: the sealed value does not open with this key")
)

// LoadKeyFile reads a key file: the standard base64 (with padding) of
// exactly KeySize bytes; spaces and line ends around it are ignored. Its
// errors name the cause, never the content of the file.
func LoadKeyFile(path string) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("credentials: read the key file: %w", err)
	}
	defer clear(raw)
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return nil, fmt.Errorf("%w: the key file is empty", ErrInvalidKey)
	}
	key, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		// The decoder error is not wrapped: only the cause is told.
		return nil, fmt.Errorf("%w: the key file does not hold standard base64", ErrInvalidKey)
	}
	if len(key) != KeySize {
		clear(key)
		return nil, fmt.Errorf("%w: the key file holds %d bytes", ErrInvalidKey, len(key))
	}
	return key, nil
}

// Sealer seals and opens values with one AES-256-GCM key. It is safe for
// concurrent use.
type Sealer struct {
	aead cipher.AEAD
}

// NewSealer returns a Sealer for a key of KeySize bytes. The key is not
// kept: the caller may clear it afterwards.
func NewSealer(key []byte) (*Sealer, error) {
	if len(key) != KeySize {
		return nil, ErrInvalidKey
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, ErrInvalidKey
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("credentials: prepare AES-GCM: %w", err)
	}
	return &Sealer{aead: aead}, nil
}

// Seal returns a random 12-byte nonce followed by the GCM ciphertext of
// plain with aad as additional data. Two seals of the same value differ.
func (s *Sealer) Seal(plain, aad []byte) ([]byte, error) {
	out := make([]byte, nonceSize, nonceSize+len(plain)+s.aead.Overhead())
	if _, err := rand.Read(out); err != nil {
		return nil, fmt.Errorf("credentials: draw a nonce: %w", err)
	}
	return s.aead.Seal(out, out[:nonceSize], plain, aad), nil
}

// Open returns the plaintext of a value made by Seal with the same key and
// the same aad, or ErrUnseal.
func (s *Sealer) Open(sealed, aad []byte) ([]byte, error) {
	if len(sealed) < nonceSize+s.aead.Overhead() {
		return nil, ErrUnseal
	}
	plain, err := s.aead.Open(nil, sealed[:nonceSize], sealed[nonceSize:], aad)
	if err != nil {
		return nil, ErrUnseal
	}
	return plain, nil
}
