package romhash

import (
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
)

// Sizes of the NDS rule, those of rc_hash_nintendo_ds of rcheevos.
const (
	ndsHeaderBytes = 0x200
	ndsHashedBytes = 0x160
	ndsIconBytes   = 0xA00
	// ndsMaxCode bounds the ARM9 and ARM7 code together: more is not a DS
	// ROM.
	ndsMaxCode = 16 << 20
	// ndsMaxOffset bounds where a block may be: melonDS loads no ROM larger
	// than 1 GiB.
	ndsMaxOffset = 1 << 30
)

// ErrNotNDS: the content is not a whole Nintendo DS ROM.
var ErrNotNDS = errors.New("romhash: not a whole Nintendo DS ROM")

// superCard is the start of the 512-byte header some flash cards add;
// superCardMark is at 0xB0 of it.
var (
	superCard     = []byte{0x2E, 0x00, 0x00, 0xEA}
	superCardMark = []byte{0x44, 0x46, 0x96, 0x00}
)

// ndsBlock is a part of the ROM that the hash covers.
type ndsBlock struct {
	at, size int64
	data     []byte
}

// hashNDS hashes a Nintendo DS ROM: the first 0x160 bytes of its header,
// its ARM9 code, its ARM7 code, then 0xA00 bytes of icon and titles, padded
// with zeros when the ROM ends before. A trimmed ROM has the hash of the
// whole one. r is read once, forwards: a ROM in a .zip archive is hashed
// without being extracted. Unlike rcheevos, a ROM that ends inside its code
// fails: a copy in progress is no Game.
func hashNDS(r io.Reader) (string, int64, error) {
	head := make([]byte, ndsHeaderBytes)
	if err := readNDS(r, head); err != nil {
		return "", 0, err
	}
	var base int64
	if bytes.HasPrefix(head, superCard) && bytes.Equal(head[0xB0:0xB4], superCardMark) {
		base = ndsHeaderBytes
		if err := readNDS(r, head); err != nil {
			return "", 0, err
		}
	}
	at := func(off int) int64 { return int64(binary.LittleEndian.Uint32(head[off:])) }
	arm9 := &ndsBlock{at: at(0x20), size: at(0x2C)}
	arm7 := &ndsBlock{at: at(0x30), size: at(0x3C)}
	icon := &ndsBlock{at: at(0x68), size: ndsIconBytes}
	if arm9.size+arm7.size > ndsMaxCode || max(arm9.at, arm7.at, icon.at) > ndsMaxOffset {
		return "", 0, ErrNotNDS
	}
	blocks := []*ndsBlock{arm9, arm7, icon}
	slices.SortStableFunc(blocks, func(a, b *ndsBlock) int { return int(a.at - b.at) })
	// window holds the bytes read from start on that a later block may need.
	window, start := slices.Clone(head), int64(0)
	for _, b := range blocks {
		b.data = make([]byte, b.size)
		if b.at < start+int64(len(window)) {
			window = window[b.at-start:]
		} else {
			if err := skip(r, b.at-start-int64(len(window))); err != nil {
				if b != icon {
					return "", 0, err
				}
				window, start = nil, b.at
				continue
			}
			window = nil
		}
		start = b.at
		if missing := b.size - int64(len(window)); missing > 0 {
			more := make([]byte, missing)
			n, err := io.ReadFull(r, more)
			if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
				return "", 0, err
			}
			if err != nil && b != icon {
				return "", 0, ErrNotNDS
			}
			window = append(slices.Clone(window), more[:n]...)
		}
		copy(b.data, window)
	}
	h := md5.New()
	h.Write(head[:ndsHashedBytes])
	h.Write(arm9.data)
	h.Write(arm7.data)
	h.Write(icon.data)
	return hex.EncodeToString(h.Sum(nil)), base + ndsHashedBytes + arm9.size + arm7.size + icon.size, nil
}

// readNDS fills buf; a content that ends before is not a DS ROM.
func readNDS(r io.Reader, buf []byte) error {
	_, err := io.ReadFull(r, buf)
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return ErrNotNDS
	}
	return err
}

// skip leaves n bytes of r out, by a seek when r can: a file of a documents
// provider may be a pipe, which refuses it.
func skip(r io.Reader, n int64) error {
	if s, ok := r.(io.Seeker); ok {
		if _, err := s.Seek(n, io.SeekCurrent); err == nil {
			return nil
		}
	}
	_, err := io.CopyN(io.Discard, r, n)
	if errors.Is(err, io.EOF) {
		return ErrNotNDS
	}
	if err != nil {
		return fmt.Errorf("romhash: read the ROM: %w", err)
	}
	return nil
}
