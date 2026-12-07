package version

import (
	"encoding/binary"
	"fmt"
	"io"
)

// Bounds of the reader of an archive.
const (
	tarBlock = 512
	// maxPAXBytes bounds the data of the PAX extended header of a member:
	// one "path" record for the longest valid path ("4113 path=files/<4096
	// bytes>\n" takes 4113 bytes, 9 blocks).
	maxPAXBytes = 9 * tarBlock
	// maxHeaderBytes bounds the tar bytes read to reach the next member or
	// the end of the archive: the padding of the previous member, an
	// optional PAX extended header (its block and its data) and the USTAR
	// header (or the two zero blocks of the end).
	maxHeaderBytes = (tarBlock - 1) + tarBlock + maxPAXBytes + tarBlock

	// zstd frame layout (RFC 8878).
	zstdFrameMagic     = 0xFD2FB528
	zstdSkippableMagic = 0x184D2A50 // to 0x184D2A5F
	zstdMaxBlockSize   = 128 << 10
	// guardSlack is how far the compressed input may run ahead of the tar
	// bytes handed out: frame headers, the block the decoder reads before it
	// hands out its content, and the content not read yet. A valid stream
	// stays far below it; zstd never expands data by more than a few bytes
	// per 128 KiB block.
	guardSlack = 1 << 20
)

var (
	errOverBudget = fmt.Errorf("%w: the archive holds more than its manifest declares", ErrMismatch)
	errSkippable  = fmt.Errorf("%w: skippable zstd frames are not allowed", ErrMismatch)
	errNotZstd    = fmt.Errorf("%w: not a zstd frame", ErrMismatch)
	errZstdHeader = fmt.Errorf("%w: invalid zstd frame or block header", ErrMismatch)
	errZstdRatio  = fmt.Errorf("%w: the compressed stream is much larger than its content", ErrMismatch)
	errTrailing   = fmt.Errorf("%w: unexpected data after the archive", ErrMismatch)
	errUnfinished = fmt.Errorf("%w: the zstd stream ends inside a frame", ErrMismatch)
)

// budgetReader reads the tar stream from the decoder and fails once more
// than left bytes are asked for. VerifyArchive sets left before each part
// of the stream (a header, a member content, the end), so an archive cannot
// make it decompress more than its manifest declares. archive/tar never
// asks for more bytes than the part it reads needs.
type budgetReader struct {
	r     io.Reader
	left  int64
	total int64 // bytes handed out so far
}

func (b *budgetReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if int64(len(p)) > b.left+1 {
		p = p[:b.left+1]
	}
	n, err := b.r.Read(p)
	b.total += int64(n)
	if int64(n) > b.left {
		b.left = 0
		return 0, errOverBudget
	}
	b.left -= int64(n)
	return n, err
}

// zeroOnly accepts zero bytes only: what may follow the end of the tar
// archive (record padding).
type zeroOnly struct{}

func (zeroOnly) Write(p []byte) (int, error) {
	for _, c := range p {
		if c != 0 {
			return 0, errTrailing
		}
	}
	return len(p), nil
}

type frameState int

const (
	stMagic frameState = iota
	stDescriptor
	stHeader
	stBlockHeader
	stBlockBody
	stChecksum
)

// zstdGuard passes the compressed archive to the zstd decoder and checks
// its frame structure on the way, without decoding anything:
//   - standard zstd frames only: a skippable frame fails before its magic
//     number is complete, so it never reaches the decoder (which would skip
//     up to 4 GiB of input per frame for no output, and print a line on
//     standard error for each one);
//   - reserved bits clear, block types raw, RLE or compressed, blocks of at
//     most 128 KiB;
//   - the compressed bytes read stay within guardSlack plus 9/8 of the tar
//     bytes handed out, so empty frames cannot keep the decoder busy.
type zstdGuard struct {
	r        io.Reader
	produced func() int64
	read     int64
	err      error

	state    frameState
	buf      [4]byte // magic number or block header being collected
	nbuf     int
	skip     int64 // bytes left in the current header, block or checksum
	checksum bool
	last     bool
	frames   int
}

func (g *zstdGuard) Read(p []byte) (int, error) {
	if g.err != nil {
		return 0, g.err
	}
	if len(p) == 0 {
		return 0, nil
	}
	out := g.produced()
	allowed := guardSlack + out + out/8 - g.read
	if allowed <= 0 {
		g.err = errZstdRatio
		return 0, g.err
	}
	if int64(len(p)) > allowed {
		p = p[:allowed]
	}
	n, err := g.r.Read(p)
	g.read += int64(n)
	if serr := g.scan(p[:n]); serr != nil {
		// The bytes of this read are withheld: the decoder never sees a
		// complete skippable magic number.
		g.err = serr
		return 0, serr
	}
	return n, err
}

// ended reports whether the stream stopped between two frames, after at
// least one.
func (g *zstdGuard) ended() bool {
	return g.err == nil && g.state == stMagic && g.nbuf == 0 && g.frames > 0
}

func (g *zstdGuard) scan(b []byte) error {
	for len(b) > 0 {
		switch g.state {
		case stMagic, stBlockHeader:
			want := 4
			if g.state == stBlockHeader {
				want = 3
			}
			k := copy(g.buf[g.nbuf:want], b)
			g.nbuf += k
			b = b[k:]
			if g.nbuf < want {
				return nil
			}
			g.nbuf = 0
			var err error
			if g.state == stMagic {
				err = g.magic(binary.LittleEndian.Uint32(g.buf[:]))
			} else {
				err = g.blockHeader(uint32(g.buf[0]) | uint32(g.buf[1])<<8 | uint32(g.buf[2])<<16)
			}
			if err != nil {
				return err
			}
		case stDescriptor:
			if err := g.descriptor(b[0]); err != nil {
				return err
			}
			b = b[1:]
		default: // stHeader, stBlockBody, stChecksum
			k := min(int64(len(b)), g.skip)
			g.skip -= k
			b = b[k:]
			g.settle()
		}
	}
	return nil
}

func (g *zstdGuard) magic(m uint32) error {
	switch {
	case m&0xFFFFFFF0 == zstdSkippableMagic:
		return errSkippable
	case m != zstdFrameMagic:
		return errNotZstd
	}
	g.state = stDescriptor
	return nil
}

// descriptor reads the Frame_Header_Descriptor and skips the rest of the
// frame header: window descriptor, dictionary id, frame content size.
func (g *zstdGuard) descriptor(d byte) error {
	if d&0x08 != 0 { // reserved bit
		return errZstdHeader
	}
	single := d&0x20 != 0
	g.checksum = d&0x04 != 0
	n := [4]int64{0, 1, 2, 4}[d&0x03]
	if !single {
		n++ // Window_Descriptor
	}
	switch d >> 6 {
	case 0:
		if single {
			n++
		}
	case 1:
		n += 2
	case 2:
		n += 4
	case 3:
		n += 8
	}
	g.state, g.skip = stHeader, n
	g.settle()
	return nil
}

func (g *zstdGuard) blockHeader(h uint32) error {
	g.last = h&1 == 1
	size := int64(h >> 3)
	if size > zstdMaxBlockSize {
		return errZstdHeader
	}
	switch (h >> 1) & 3 {
	case 0, 2: // raw, compressed: size bytes follow
		g.skip = size
	case 1: // RLE: one byte, repeated size times
		g.skip = 1
	default: // reserved
		return errZstdHeader
	}
	g.state = stBlockBody
	g.settle()
	return nil
}

// settle moves past the parts whose bytes are all read.
func (g *zstdGuard) settle() {
	for g.skip == 0 {
		switch g.state {
		case stHeader:
			g.state = stBlockHeader
		case stBlockBody:
			switch {
			case !g.last:
				g.state = stBlockHeader
			case g.checksum:
				g.state, g.skip = stChecksum, 4
			default:
				g.state = stMagic
				g.frames++
			}
		case stChecksum:
			g.state = stMagic
			g.frames++
		default:
			return
		}
	}
}
