// Package romhash computes the hash that identifies the Game of a ROM
// (AD-08, E03-REQ-39): the MD5 of its content, after the rules rcheevos
// applies to the cartridge systems of the MVP, reimplemented in Go (AD-02:
// rcheevos, written in C, is not linked). The hash depends on the content
// only, never on a name or a date (INV-6). A ROM is only read, never copied
// nor sent (INV-2).
package romhash

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
)

// Rules, as an Adapter names them (rom_hash).
const (
	// RulePlain hashes the whole content.
	RulePlain = "plain"
	// RuleNES skips the 16-byte iNES or FDS header when the content starts
	// with one.
	RuleNES = "nes"
	// RuleSNES skips the 512-byte copier header when the size is 512 more
	// than a multiple of 8 KiB.
	RuleSNES = "snes"
)

// MaxBytes bounds the content hashed, after a header: rcheevos reads at most
// MAX_BUFFER_SIZE (64 MiB) of a cartridge.
const MaxBytes = 64 << 20

// ErrUnknownRule: the rule is none of the Rule constants.
var ErrUnknownRule = errors.New("romhash: unknown rule")

// Header sizes and the size unit of a SNES ROM.
const (
	nesHeaderBytes  = 16
	snesHeaderBytes = 512
	snesUnit        = 8192
)

// Valid reports whether rule is one of the Rule constants.
func Valid(rule string) bool {
	switch rule {
	case RulePlain, RuleNES, RuleSNES:
		return true
	}
	return false
}

// Sum returns the hash of a ROM content by rule, as 32 lower-case hex
// digits; "" when the rule is unknown.
func Sum(rule string, data []byte) string {
	sum, err := hashReader(rule, bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return ""
	}
	return sum
}

// File returns the hash of the ROM at path by rule. The ROM must be a
// regular file; it is opened read-only and never written.
func File(rule, path string) (string, error) {
	if !Valid(rule) {
		return "", fmt.Errorf("%w: %q", ErrUnknownRule, rule)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("romhash: %s is not a regular file", info.Name())
	}
	return hashReader(rule, f, info.Size())
}

// hashReader hashes r, whose total size is size, by rule.
func hashReader(rule string, r io.Reader, size int64) (string, error) {
	h := md5.New()
	limit := int64(MaxBytes)
	switch rule {
	case RulePlain:
	case RuleNES:
		head := make([]byte, nesHeaderBytes)
		n, err := io.ReadFull(r, head)
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
			return "", err
		}
		head = head[:n]
		if n < nesHeaderBytes || !(bytes.HasPrefix(head, []byte("NES\x1a")) || bytes.HasPrefix(head, []byte("FDS\x1a"))) {
			// No header: these bytes are content.
			h.Write(head)
			limit -= int64(n)
		}
	case RuleSNES:
		if size%snesUnit == snesHeaderBytes {
			if _, err := io.CopyN(io.Discard, r, snesHeaderBytes); err != nil {
				return "", err
			}
		}
	default:
		return "", fmt.Errorf("%w: %q", ErrUnknownRule, rule)
	}
	if _, err := io.Copy(h, io.LimitReader(r, limit)); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
