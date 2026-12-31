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
	"io/fs"

	"github.com/roketag33/syncsave/internal/core/savefs"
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
	// RuleNDS hashes the header, the code and the icon of a Nintendo DS ROM
	// (nds.go).
	RuleNDS = "nds"
	// RuleN64 hashes the whole content in the byte order of the Nintendo 64
	// (disc.go).
	RuleN64 = "n64"
	// RuleName hashes the name of the ROM, not its content: for the consoles
	// whose games are discs (disc.go).
	RuleName = "name"
)

// MaxBytes bounds the content hashed, after a header: rcheevos reads at most
// MAX_BUFFER_SIZE (64 MiB) of a cartridge.
const MaxBytes = 64 << 20

// MinBytes is the least content, after a header, of a ROM that File hashes
// (follow-up review of story 3.5): a smaller ROM is treated as not found.
const MinBytes = 1 << 10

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
	case RulePlain, RuleNES, RuleSNES, RuleNDS, RuleN64, RuleName:
		return true
	}
	return false
}

// Sum returns the hash of a ROM content by rule, as 32 lower-case hex
// digits; "" when the rule is unknown or needs more than a content.
func Sum(rule string, data []byte) string {
	sum, err := hashReader(rule, bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return ""
	}
	return sum
}

// File returns the hash of the ROM at path by rule. The ROM must be a
// regular file; it is opened read-only and never written. A path of
// ArchivePath that names no file hashes the entry of its .zip archive. A
// ROM of which less than MinBytes is left after its header fails with
// ErrEmpty: every empty ROM would otherwise be the same Game, and no
// cartridge of the MVP is that small (a stub or a truncated copy).
func File(rule, path string) (string, error) { return FileOn(savefs.Host{}, rule, path) }

// FileOn is File through a driver: on Android, the folders the player
// authorised (story 10.4).
func FileOn(fsys savefs.FS, rule, path string) (string, error) {
	if !Valid(rule) {
		return "", fmt.Errorf("%w: %q", ErrUnknownRule, rule)
	}
	if rule == RuleName {
		return NameHash(nameOf(path)), nil
	}
	f, err := fsys.Open(path)
	if err != nil {
		if archive, entry, ok := SplitArchive(path); ok && errors.Is(err, fs.ErrNotExist) {
			return hashZip(fsys, rule, archive, entry)
		}
		return "", err
	}
	defer f.Close()
	info, err := statOf(fsys, f, path)
	if err != nil {
		return "", err
	}
	return hashFile(rule, f, info.Size())
}

// statOf describes the open file f of path, which must be a regular file. A
// documents provider may give a pipe: the listing of its folder then tells
// what it is.
func statOf(fsys savefs.FS, f io.Reader, path string) (fs.FileInfo, error) {
	if s, ok := f.(interface{ Stat() (fs.FileInfo, error) }); ok {
		info, err := s.Stat()
		if err != nil {
			return nil, err
		}
		if info.Mode().IsRegular() {
			return info, nil
		}
	}
	info, err := fsys.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("romhash: %s is not a regular file", info.Name())
	}
	return info, nil
}

// hashFile hashes the ROM read from r by rule; ErrEmpty when less than
// MinBytes is left after its header.
func hashFile(rule string, r io.Reader, size int64) (string, error) {
	sum, body, err := hashBody(rule, r, size)
	if err != nil {
		return "", err
	}
	if body < MinBytes {
		return "", ErrEmpty
	}
	return sum, nil
}

// hashReader hashes r, whose total size is size, by rule.
func hashReader(rule string, r io.Reader, size int64) (string, error) {
	sum, _, err := hashBody(rule, r, size)
	return sum, err
}

// hashBody hashes r, whose total size is size, by rule, and counts the
// bytes hashed.
func hashBody(rule string, r io.Reader, size int64) (string, int64, error) {
	if rule == RuleNDS {
		return hashNDS(r)
	}
	h := md5.New()
	limit := int64(MaxBytes)
	var body int64
	switch rule {
	case RulePlain:
	case RuleN64:
		swapped, err := n64Reader(r)
		if err != nil {
			return "", 0, err
		}
		r = swapped
	case RuleNES:
		head := make([]byte, nesHeaderBytes)
		n, err := io.ReadFull(r, head)
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
			return "", 0, err
		}
		head = head[:n]
		if n < nesHeaderBytes || !(bytes.HasPrefix(head, []byte("NES\x1a")) || bytes.HasPrefix(head, []byte("FDS\x1a"))) {
			// No header: these bytes are content.
			h.Write(head)
			limit -= int64(n)
			body += int64(n)
		}
	case RuleSNES:
		if size%snesUnit == snesHeaderBytes {
			if _, err := io.CopyN(io.Discard, r, snesHeaderBytes); err != nil {
				return "", 0, err
			}
		}
	default:
		return "", 0, fmt.Errorf("%w: %q", ErrUnknownRule, rule)
	}
	n, err := io.Copy(h, io.LimitReader(r, limit))
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), body + n, nil
}
