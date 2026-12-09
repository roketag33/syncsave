package credentials_test

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/server/credentials"
)

const (
	playerA = "0193a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"
	playerB = "0193a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5c"
)

func newKey(t *testing.T) []byte {
	t.Helper()
	key := make([]byte, credentials.KeySize)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	return key
}

func newSealer(t *testing.T) *credentials.Sealer {
	t.Helper()
	s, err := credentials.NewSealer(newKey(t))
	if err != nil {
		t.Fatalf("NewSealer: %v", err)
	}
	return s
}

// E08-REQ-06: a value sealed for a Player opens with the same key and the
// same Player, and the sealed bytes do not hold the plaintext.
func TestSealOpenRoundTrip(t *testing.T) {
	s := newSealer(t)
	for _, plain := range []string{"x", "app-password-éàü-€", strings.Repeat("p", 1024)} {
		sealed, err := s.Seal([]byte(plain), []byte(playerA))
		if err != nil {
			t.Fatalf("Seal: %v", err)
		}
		if want := 12 + len(plain) + 16; len(sealed) != want {
			t.Errorf("sealed %d bytes, want %d (nonce, ciphertext, tag)", len(sealed), want)
		}
		if len(plain) > 1 && bytes.Contains(sealed, []byte(plain)) {
			t.Errorf("the sealed value holds the plaintext %q", plain)
		}
		got, err := s.Open(sealed, []byte(playerA))
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		if string(got) != plain {
			t.Errorf("Open = %q, want %q", got, plain)
		}
	}
}

// The additional data binds a sealed value to its Player.
func TestOpenWithAnotherPlayerFails(t *testing.T) {
	s := newSealer(t)
	sealed, err := s.Seal([]byte("secret"), []byte(playerA))
	if err != nil {
		t.Fatal(err)
	}
	for _, aad := range [][]byte{[]byte(playerB), nil, []byte("")} {
		if _, err := s.Open(sealed, aad); !errors.Is(err, credentials.ErrUnseal) {
			t.Errorf("Open with aad %q: err = %v, want ErrUnseal", aad, err)
		}
	}
}

// Another key does not open a sealed value.
func TestOpenWithAnotherKeyFails(t *testing.T) {
	sealed, err := newSealer(t).Seal([]byte("secret"), []byte(playerA))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newSealer(t).Open(sealed, []byte(playerA)); !errors.Is(err, credentials.ErrUnseal) {
		t.Errorf("Open with another key: err = %v, want ErrUnseal", err)
	}
}

// Any altered byte, nonce and tag included, and any cut value, fail to
// open; the error never holds the plaintext.
func TestOpenTamperedFails(t *testing.T) {
	s := newSealer(t)
	const plain = "secret-application-password"
	sealed, err := s.Seal([]byte(plain), []byte(playerA))
	if err != nil {
		t.Fatal(err)
	}
	for i := range sealed {
		altered := bytes.Clone(sealed)
		altered[i] ^= 0x01
		_, err := s.Open(altered, []byte(playerA))
		if !errors.Is(err, credentials.ErrUnseal) {
			t.Fatalf("byte %d altered: err = %v, want ErrUnseal", i, err)
		}
		if strings.Contains(err.Error(), plain) {
			t.Fatalf("the error %q holds the plaintext", err)
		}
	}
	for _, cut := range [][]byte{nil, sealed[:11], sealed[:12], sealed[:27], sealed[:len(sealed)-1]} {
		if _, err := s.Open(cut, []byte(playerA)); !errors.Is(err, credentials.ErrUnseal) {
			t.Errorf("cut to %d bytes: err = %v, want ErrUnseal", len(cut), err)
		}
	}
	extended := append(bytes.Clone(sealed), 0)
	if _, err := s.Open(extended, []byte(playerA)); !errors.Is(err, credentials.ErrUnseal) {
		t.Errorf("extended by a byte: err = %v, want ErrUnseal", err)
	}
}

// Two seals of the same value differ (random nonce), and both open.
func TestSealIsRandomized(t *testing.T) {
	s := newSealer(t)
	a, err := s.Seal([]byte("same"), []byte(playerA))
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Seal([]byte("same"), []byte(playerA))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(a, b) {
		t.Fatal("two seals of the same value are equal")
	}
	if bytes.Equal(a[:12], b[:12]) {
		t.Error("two seals share their nonce")
	}
	for _, sealed := range [][]byte{a, b} {
		if got, err := s.Open(sealed, []byte(playerA)); err != nil || string(got) != "same" {
			t.Errorf("Open = %q, %v", got, err)
		}
	}
}

func TestNewSealerNeeds32Bytes(t *testing.T) {
	for _, n := range []int{0, 1, 16, 24, 31, 33, 64} {
		if _, err := credentials.NewSealer(make([]byte, n)); !errors.Is(err, credentials.ErrInvalidKey) {
			t.Errorf("%d-byte key: err = %v, want ErrInvalidKey", n, err)
		}
	}
	if _, err := credentials.NewSealer(make([]byte, 32)); err != nil {
		t.Errorf("32-byte key: %v", err)
	}
}

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "storage-key")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// The key file holds the standard base64 of 32 bytes; spaces and line ends
// around it are ignored, and the key opens what it sealed.
func TestLoadKeyFile(t *testing.T) {
	key := newKey(t)
	encoded := base64.StdEncoding.EncodeToString(key)
	for name, content := range map[string]string{
		"bare":     encoded,
		"newline":  encoded + "\n",
		"crlf":     encoded + "\r\n",
		"spaces":   "  \t" + encoded + "  \n\n",
		"trailing": "\n" + encoded + " ",
	} {
		got, err := credentials.LoadKeyFile(writeFile(t, content))
		if err != nil {
			t.Fatalf("%s: LoadKeyFile: %v", name, err)
		}
		if !bytes.Equal(got, key) {
			t.Errorf("%s: key differs", name)
		}
	}

	got, err := credentials.LoadKeyFile(writeFile(t, encoded+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := credentials.NewSealer(got)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := newSealerFrom(t, key).Seal([]byte("secret"), []byte(playerA))
	if err != nil {
		t.Fatal(err)
	}
	if plain, err := s.Open(sealed, []byte(playerA)); err != nil || string(plain) != "secret" {
		t.Errorf("the loaded key does not open a value sealed with the same key: %q, %v", plain, err)
	}
}

func newSealerFrom(t *testing.T, key []byte) *credentials.Sealer {
	t.Helper()
	s, err := credentials.NewSealer(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// A key file of another length, not in standard base64, empty or missing
// is refused, and the error never quotes the content of the file.
func TestLoadKeyFileRefusals(t *testing.T) {
	short := base64.StdEncoding.EncodeToString(newKey(t)[:16])
	long := base64.StdEncoding.EncodeToString(append(newKey(t), 0x42))
	urlSafe := strings.NewReplacer("+", "-", "/", "_").Replace(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0xfb, 0xff}, 16)))
	for name, content := range map[string]string{
		"16 bytes":       short,
		"33 bytes":       long,
		"not base64":     "not-base64-MARKER-of-the-key-file!!",
		"url-safe":       urlSafe,
		"empty":          "",
		"spaces only":    "  \n\t ",
		"two keys":       base64.StdEncoding.EncodeToString(newKey(t)) + "\n" + base64.StdEncoding.EncodeToString(newKey(t)),
		"inner spaces":   "MARKERMARKER MARKERMARKER MARKERMARKER MARKERMA=",
		"unpadded 32":    strings.TrimRight(base64.StdEncoding.EncodeToString(newKey(t)), "="),
		"hex not base64": strings.Repeat("ab", 32) + "zz",
	} {
		_, err := credentials.LoadKeyFile(writeFile(t, content))
		if !errors.Is(err, credentials.ErrInvalidKey) {
			t.Errorf("%s: err = %v, want ErrInvalidKey", name, err)
			continue
		}
		msg := err.Error()
		if trimmed := strings.TrimSpace(content); trimmed != "" && strings.Contains(msg, trimmed) {
			t.Errorf("%s: the error %q quotes the content of the file", name, msg)
		}
		if strings.Contains(msg, "MARKER") {
			t.Errorf("%s: the error %q quotes a part of the file", name, msg)
		}
	}

	_, err := credentials.LoadKeyFile(filepath.Join(t.TempDir(), "missing"))
	if err == nil || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing file: err = %v, want a not-exist error", err)
	}
}
