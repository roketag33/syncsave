package romhash

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// md5abc is the MD5 of "abc" (RFC 1321, appendix A.5).
const md5abc = "900150983cd24fb0d6963f7d28e17f72"

func md5Hex(b []byte) string {
	sum := md5.Sum(b)
	return hex.EncodeToString(sum[:])
}

// E03-REQ-39: the reference values of the rcheevos rules, on synthetic
// ROMs of a few bytes.
func TestSumReferenceValues(t *testing.T) {
	nes := append([]byte("NES\x1a"), make([]byte, 12)...)
	nes = append(nes, "abc"...)
	fds := append([]byte("FDS\x1a"), make([]byte, 12)...)
	fds = append(fds, "abc"...)
	cases := []struct {
		name, rule string
		data       []byte
		want       string
	}{
		{"NES with an iNES header", RuleNES, nes, md5abc},
		{"FDS with its header", RuleNES, fds, md5abc},
		{"NES without a header", RuleNES, []byte("abc"), md5abc},
		{"NES of 16 bytes without a header", RuleNES, []byte("0123456789abcdef"), md5Hex([]byte("0123456789abcdef"))},
		{"GB", RulePlain, []byte("abc"), md5abc},
		{"SNES without a header", RuleSNES, []byte("abc"), md5abc},
		{"empty", RulePlain, nil, md5Hex(nil)},
	}
	for _, c := range cases {
		if got := Sum(c.rule, c.data); got != c.want {
			t.Errorf("%s: Sum = %s, want %s", c.name, got, c.want)
		}
	}
	if len(md5abc) != 32 || strings.ToLower(md5abc) != md5abc {
		t.Fatal("the hash must be 32 lower-case hex digits")
	}
}

// E03-REQ-39: a SNES ROM of 512 + n*8192 bytes loses its copier header; the
// same bytes under the plain rule keep it.
func TestSNESHeaderSkipped(t *testing.T) {
	body := bytes.Repeat([]byte("synthetic"), 8192/9+1)[:8192]
	rom := append(make([]byte, 512), body...)
	if got, want := Sum(RuleSNES, rom), md5Hex(body); got != want {
		t.Errorf("SNES with a header: %s, want the MD5 of the body %s", got, want)
	}
	if got := Sum(RuleSNES, body); got != md5Hex(body) {
		t.Errorf("SNES without a header: %s", got)
	}
	if got := Sum(RulePlain, rom); got != md5Hex(rom) {
		t.Errorf("plain: %s, want the MD5 of the whole file", got)
	}
	// Same through a file.
	path := filepath.Join(t.TempDir(), "Invented Game (USA).sfc")
	if err := os.WriteFile(path, rom, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := File(RuleSNES, path)
	if err != nil || got != md5Hex(body) {
		t.Errorf("File: %s, %v", got, err)
	}
}

// zeros reads n zero bytes, then tail.
func zeros(n int64, tail string) io.Reader {
	return io.MultiReader(io.LimitReader(zeroReader{}, n), strings.NewReader(tail))
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// rcheevos hashes at most 64 MiB: what follows is ignored. The reader is
// synthetic: no file of 64 MiB is written.
func TestCapAt64MiB(t *testing.T) {
	want := md5.New()
	if _, err := io.Copy(want, io.LimitReader(zeroReader{}, MaxBytes)); err != nil {
		t.Fatal(err)
	}
	wantHex := hex.EncodeToString(want.Sum(nil))
	got, err := hashReader(RulePlain, zeros(MaxBytes, "beyond the cap"), MaxBytes+14)
	if err != nil || got != wantHex {
		t.Errorf("plain over 64 MiB: %s, %v; want %s", got, err, wantHex)
	}
	// Without a header, the first 16 bytes of a NES ROM count in the cap.
	got, err = hashReader(RuleNES, zeros(MaxBytes, "x"), MaxBytes+1)
	if err != nil || got != wantHex {
		t.Errorf("NES over 64 MiB: %s, %v; want %s", got, err, wantHex)
	}
}

func TestUnknownRule(t *testing.T) {
	if Valid("n64") || !Valid(RulePlain) || !Valid(RuleNES) || !Valid(RuleSNES) {
		t.Error("Valid does not know the rules")
	}
	if got := Sum("n64", []byte("abc")); got != "" {
		t.Errorf("Sum with an unknown rule = %q", got)
	}
	path := filepath.Join(t.TempDir(), "rom.bin")
	if err := os.WriteFile(path, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := File("n64", path); !errors.Is(err, ErrUnknownRule) {
		t.Errorf("File with an unknown rule: %v", err)
	}
	if _, err := File(RulePlain, filepath.Join(t.TempDir(), "absent.gb")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("absent ROM: %v", err)
	}
	if _, err := File(RulePlain, t.TempDir()); err == nil {
		t.Error("a folder is not a ROM")
	}
}
