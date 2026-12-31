package romhash

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"path"
	"path/filepath"
	"strings"
)

// Identities of the consoles whose games are not read whole by RulePlain: the
// Nintendo 64, whose dumps come in three byte orders, and those of discs.

// ErrNotN64: the content does not start as a Nintendo 64 ROM does.
var ErrNotN64 = errors.New("romhash: not a Nintendo 64 ROM")

// n64Reader gives the bytes of a Nintendo 64 ROM in the order of the console,
// whatever the one of its file, which its first byte tells (rcheevos): .z64
// as it is, .v64 swapped by two, .n64 by four; a disk of the 64DD as it is.
func n64Reader(r io.Reader) (io.Reader, error) {
	br := bufio.NewReader(r)
	first, err := br.Peek(1)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, ErrNotN64
		}
		return nil, err
	}
	switch first[0] {
	case 0x80, 0xe8, 0x22:
		return br, nil
	case 0x37:
		return &swapReader{r: br, width: 2}, nil
	case 0x40:
		return &swapReader{r: br, width: 4}, nil
	}
	return nil, ErrNotN64
}

// swapReader reverses each group of width bytes of r. A last group that is
// not whole is given as it is.
type swapReader struct {
	r     io.Reader
	width int
	buf   [4]byte
	left  []byte
}

func (s *swapReader) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		if len(s.left) == 0 {
			got, err := io.ReadFull(s.r, s.buf[:s.width])
			if got == s.width {
				for i, j := 0, got-1; i < j; i, j = i+1, j-1 {
					s.buf[i], s.buf[j] = s.buf[j], s.buf[i]
				}
			}
			s.left = s.buf[:got]
			if got == 0 {
				if n > 0 && errors.Is(err, io.EOF) {
					return n, nil
				}
				return n, err
			}
		}
		c := copy(p[n:], s.left)
		n, s.left = n+c, s.left[c:]
	}
	return n, nil
}

// NameHash is the identity of a game under RuleName: the hash of the name of
// its ROM without its extension, letter case aside, in the form of the hash
// of a content.
//
// A disc is a set of files, or an image compressed in one of several ways: the
// same game has another content on each device, so its content does not name
// it. Its file name does: two devices of a player hold the same dump, or
// copies of it. Two different games under one name meet in a Conflict, which
// keeps both (INV-4).
//
// The characters that Windows refuses in a file name count as "_", which the
// emulators write there in their place: a file named after the title of a game
// has not the same name on every system.
func NameHash(base string) string {
	base = strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`<>:"|?*/\`, r) {
			return '_'
		}
		return r
	}, base)
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(base))))
	return hex.EncodeToString(sum[:16])
}

// nameOf returns the name of the ROM at p, or of the entry of its archive,
// without its extension.
func nameOf(p string) string {
	name := filepath.Base(p)
	if _, entry, ok := SplitArchive(p); ok {
		name = path.Base(entry)
	}
	return strings.TrimSuffix(name, path.Ext(name))
}
