// Package gameicon reads the small picture of a game in what the player
// already has: a game file, a save, the list an emulator keeps. Nothing is
// downloaded, nothing leaves the device, and no key is used: a game file whose
// picture is encrypted has none.
//
// Every content is untrusted. Each reader reads at fixed places, of a fixed
// size, and allocates by the format, never by a number the content gives; the
// sizes of a PNG, a JPEG or a TGA are checked before they are decoded.
//
// Sources of the formats, read on 2027-01-01:
//   - Nintendo DS: GBATEK (problemkaputt.de/gbatek.htm), "DS Cartridge
//     Icon/Title".
//   - Nintendo 3DS: 3dbrew.org, "NCSD", "NCCH", "ExeFS" and "SMDH".
//   - GameCube: Dolphin, Source/Core/Core/HW/GCMemcard/GCMemcard.{h,cpp}.
//   - Wii: Dolphin, Source/Core/DiscIO/WiiSaveBanner.cpp;
//     wiibrew.org, "Savegame Files".
//   - PlayStation: psx-spx.consoledev.net, "Memory Card Data Format".
//   - PSP and PlayStation 3: ICON0.PNG of the save folder (PPSSPP,
//     Core/Dialog/SavedataParam.cpp; RPCS3, Emu/Cell/Modules/cellSaveData.cpp).
//   - Wii U: meta/iconTex.tga of the save folder (Cemu,
//     src/Cafe/IOSU/legacy/iosu_acp.cpp).
//   - Switch: cache/game_list/<title id>.jpeg, which yuzu and its forks write
//     for their own list (Eden, src/qt_common/game_list/worker.cpp); Lichii keeps
//     it in cache/game_list/scan.v1 (qt_common/game_list/scan_cache.h).
package gameicon

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"

	"golang.org/x/image/webp"
)

const (
	// MaxSide bounds the sides of a picture given.
	MaxSide = 256
	// MaxFile bounds a picture read whole (PNG, JPEG, TGA).
	MaxFile = 1 << 20
	// maxSource bounds the sides of a picture decoded.
	maxSource = 1024
	// MaxCoverSide, MaxCoverFile, maxCoverSource and maxCoverPixels are the
	// bounds of a cover: those that launchers download may be large.
	MaxCoverSide   = 512
	MaxCoverFile   = 8 << 20
	maxCoverSource = 4096
	maxCoverPixels = 12 << 20
)

// ErrNone: the content has no picture this package reads.
var ErrNone = errors.New("gameicon: no picture")

// at reads size bytes at off; ErrNone when the content ends before.
func at(r io.ReaderAt, off int64, size int) ([]byte, error) {
	if off < 0 {
		return nil, ErrNone
	}
	buf := make([]byte, size)
	if n, err := r.ReadAt(buf, off); n < size {
		if err == nil || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, ErrNone
		}
		return nil, err
	}
	return buf, nil
}

// bgr555 is a color of the DS and of the PlayStation: red in the low bits.
func bgr555(v uint16) color.NRGBA {
	c := func(shift int) uint8 { x := uint8(v >> shift & 31); return x<<3 | x>>2 }
	return color.NRGBA{c(0), c(5), c(10), 255}
}

func rgb565(v uint16) color.NRGBA {
	r, g, b := uint8(v>>11), uint8(v>>5&63), uint8(v&31)
	return color.NRGBA{r<<3 | r>>2, g<<2 | g>>4, b<<3 | b>>2, 255}
}

// rgb5a3 is a color of the GameCube and of the Wii.
func rgb5a3(v uint16) color.NRGBA {
	if v&0x8000 != 0 {
		c := bgr555(v)
		return color.NRGBA{c.B, c.G, c.R, 255}
	}
	a := uint8(v >> 12 & 7)
	return color.NRGBA{uint8(v>>8&15) * 17, uint8(v>>4&15) * 17, uint8(v&15) * 17, a<<5 | a<<2 | a>>1}
}

// shown returns img, or ErrNone when nothing of it is visible.
func shown(img *image.NRGBA) (image.Image, error) {
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 0 {
			return img, nil
		}
	}
	return nil, ErrNone
}

// NDS reads the icon of a Nintendo DS game file: 32 pixels a side, 16 colors,
// the first one transparent.
func NDS(r io.ReaderAt) (image.Image, error) {
	const bitmap, colors = 0x20, 0x220
	head, err := at(r, 0x68, 4)
	if err != nil {
		return nil, err
	}
	off := int64(binary.LittleEndian.Uint32(head))
	if off < 0x200 || off > 1<<30 {
		return nil, ErrNone
	}
	b, err := at(r, off, colors+32)
	if err != nil {
		return nil, err
	}
	if v := binary.LittleEndian.Uint16(b); v&0xFF < 1 || v&0xFF > 3 || v>>8 > 1 {
		return nil, ErrNone
	}
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for i := range 32 * 32 {
		// Tiles of 8 by 8 pixels, two pixels a byte, the left one low.
		x, y := i%64%8+i/64%4*8, i%64/8+i/256*8
		n := b[bitmap+i/2] >> (i % 2 * 4) & 15
		if n != 0 {
			img.SetNRGBA(x, y, bgr555(binary.LittleEndian.Uint16(b[colors+2*int(n):])))
		}
	}
	return shown(img)
}

// PS1Card reads the icon of the first save of a PlayStation memory card: 16
// pixels a side, 16 colors, 0x0000 transparent.
func PS1Card(r io.ReaderAt) (image.Image, error) {
	const block, frame = 0x2000, 0x80
	dir, err := at(r, 0, 16*frame)
	if err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(dir, []byte("MC")) {
		return nil, ErrNone
	}
	for n := 1; n < 16; n++ {
		if dir[n*frame] != 0x51 {
			continue // not the first block of a save
		}
		b, err := at(r, int64(n)*block, 2*frame)
		if err != nil {
			return nil, err
		}
		if !bytes.HasPrefix(b, []byte("SC")) || b[2] < 0x11 || b[2] > 0x13 {
			continue
		}
		img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
		for i := range 16 * 16 {
			n := b[frame+i/2] >> (i % 2 * 4) & 15
			if v := binary.LittleEndian.Uint16(b[0x60+2*int(n):]); v != 0 {
				img.SetNRGBA(i%16, i/16, bgr555(v))
			}
		}
		if out, err := shown(img); err == nil {
			return out, nil
		}
	}
	return nil, ErrNone
}

// tiled calls set for the pixels of a texture of the GameCube, tile by tile.
func tiled(w, h, tw, th int, set func(i, x, y int)) {
	i := 0
	for ty := 0; ty < h; ty += th {
		for tx := 0; tx < w; tx += tw {
			for y := range th {
				for x := range tw {
					set(i, tx+x, ty+y)
					i++
				}
			}
		}
	}
}

// direct draws a texture in RGB5A3, in tiles of 4 by 4.
func direct(b []byte, w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	tiled(w, h, 4, 4, func(i, x, y int) { img.SetNRGBA(x, y, rgb5a3(binary.BigEndian.Uint16(b[2*i:]))) })
	return img
}

// indexed draws a texture of 256 colors in RGB5A3, in tiles of 8 by 4.
func indexed(b, colors []byte, w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	tiled(w, h, 8, 4, func(i, x, y int) { img.SetNRGBA(x, y, rgb5a3(binary.BigEndian.Uint16(colors[2*int(b[i]):]))) })
	return img
}

// GCI reads the first icon of a GameCube save, 32 pixels a side.
func GCI(r io.ReaderAt) (image.Image, error) {
	const header, palette, pixels = 0x40, 512, 32 * 32
	h, err := at(r, 0, header)
	if err != nil {
		return nil, err
	}
	rel := binary.BigEndian.Uint32(h[0x2C:])
	if rel >= 1<<24 { // a card holds 16 MiB at most; no icon has all its bits set
		return nil, ErrNone
	}
	off := header + int64(rel)
	switch h[0x07] & 3 { // the banner comes first, 96 by 32
	case 1:
		off += 96*32 + palette
	case 2:
		off += 96 * 32 * 2
	}
	// The icons: eight formats of two bits, the first one low. Those of 256
	// colors that share their palette have it after the last one.
	formats := binary.BigEndian.Uint16(h[0x30:])
	switch formats & 3 {
	case 2:
		b, err := at(r, off, pixels*2)
		if err != nil {
			return nil, err
		}
		return shown(direct(b, 32, 32))
	case 3:
		b, err := at(r, off, pixels+palette)
		if err != nil {
			return nil, err
		}
		return shown(indexed(b, b[pixels:], 32, 32))
	case 1:
		b, err := at(r, off, pixels)
		if err != nil {
			return nil, err
		}
		after := off
		speeds := binary.BigEndian.Uint16(h[0x32:])
		for i := range 8 {
			if speeds>>(2*i)&3 == 0 {
				break // no more icon
			}
			after += []int64{0, pixels, pixels * 2, pixels + palette}[formats>>(2*i)&3]
		}
		colors, err := at(r, after, palette)
		if err != nil {
			return nil, err
		}
		return shown(indexed(b, colors, 32, 32))
	}
	return nil, ErrNone
}

// WiiBanner reads the first icon of the banner.bin of a Wii save, 48 pixels a
// side.
func WiiBanner(r io.ReaderAt) (image.Image, error) {
	const icon = 0xA0 + 192*64*2
	h, err := at(r, 0, 4)
	if err != nil {
		return nil, err
	}
	if string(h) != "WIBN" {
		return nil, ErrNone
	}
	b, err := at(r, icon, 48*48*2)
	if err != nil {
		return nil, err
	}
	return shown(direct(b, 48, 48))
}

// N3DS reads the icon of a Nintendo 3DS game file that is not encrypted, 48
// pixels a side.
func N3DS(r io.ReaderAt) (image.Image, error) {
	h, base, err := ncch(r)
	if err != nil {
		return nil, err
	}
	if h[0x18F]&4 == 0 {
		return nil, ErrNone // encrypted: no key is ever looked for
	}
	exefs := base + int64(binary.LittleEndian.Uint32(h[0x1A0:]))*0x200
	files, err := at(r, exefs, 0x200)
	if err != nil {
		return nil, err
	}
	for i := range 10 {
		e := files[i*16:]
		if string(e[:8]) != "icon\x00\x00\x00\x00" {
			continue
		}
		smdh := exefs + 0x200 + int64(binary.LittleEndian.Uint32(e[8:]))
		magic, err := at(r, smdh, 4)
		if err != nil {
			return nil, err
		}
		if string(magic) != "SMDH" {
			return nil, ErrNone
		}
		b, err := at(r, smdh+0x24C0, 48*48*2)
		if err != nil {
			return nil, err
		}
		img := image.NewNRGBA(image.Rect(0, 0, 48, 48))
		for i := range 48 * 48 {
			// Tiles of 8 by 8 pixels, in Z order within each.
			n, tile := i%64, i/64
			x := n&1 | n>>1&2 | n>>2&4
			y := n>>1&1 | n>>2&2 | n>>3&4
			img.SetNRGBA(tile%6*8+x, tile/6*8+y, rgb565(binary.LittleEndian.Uint16(b[2*i:])))
		}
		return shown(img)
	}
	return nil, ErrNone
}

// ncch returns the header of the program of a 3DS game file, and where it is.
func ncch(r io.ReaderAt) ([]byte, int64, error) {
	h, err := at(r, 0, 0x200)
	if err != nil {
		return nil, 0, err
	}
	base := int64(0)
	if string(h[0x100:0x104]) == "NCSD" {
		base = int64(binary.LittleEndian.Uint32(h[0x120:])) * 0x200
		if h, err = at(r, base, 0x200); err != nil {
			return nil, 0, err
		}
	}
	if string(h[0x100:0x104]) != "NCCH" {
		return nil, 0, ErrNone
	}
	return h, base, nil
}

// N3DSTitle reads the title id of a 3DS game file, whose header is never
// encrypted.
func N3DSTitle(r io.ReaderAt) (uint64, error) {
	h, _, err := ncch(r)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint64(h[0x118:]), nil
}

// N3DSCode reads the four last characters of the product code of a 3DS game file
// ("CTR-P-AMKE"), "" when it has none; the header is never encrypted.
func N3DSCode(r io.ReaderAt) string {
	h, _, err := ncch(r)
	if err != nil {
		return ""
	}
	code := string(bytes.TrimRight(h[0x150:0x160], "\x00"))
	if len(code) != 10 || code[:4] != "CTR-" && code[:4] != "KTR-" || code[5] != '-' {
		return ""
	}
	return code[6:]
}

// PNG and JPEG read a picture kept as a file of its own.
func PNG(data []byte) (image.Image, error) { return decode(data, png.DecodeConfig, png.Decode) }

func JPEG(data []byte) (image.Image, error) { return decode(data, jpeg.DecodeConfig, jpeg.Decode) }

// Cover reads a cover: a PNG, a JPEG or a WebP, by what it holds and not by its
// name. golang.org/x/image, which the consoles already draw their texts with,
// reads WebP in Go alone: it is no new dependency.
func Cover(_ io.ReaderAt, data []byte) (image.Image, error) {
	config, read := png.DecodeConfig, png.Decode
	switch {
	case bytes.HasPrefix(data, []byte("\xFF\xD8")):
		config, read = jpeg.DecodeConfig, jpeg.Decode
	case bytes.HasPrefix(data, []byte("RIFF")):
		config, read = webp.DecodeConfig, webp.Decode
	}
	if len(data) > MaxCoverFile {
		return nil, ErrNone
	}
	c, err := config(bytes.NewReader(data))
	if err != nil || c.Width < 1 || c.Height < 1 || c.Width > maxCoverSource || c.Height > maxCoverSource || c.Width*c.Height > maxCoverPixels {
		return nil, ErrNone
	}
	img, err := read(bytes.NewReader(data))
	if err != nil {
		return nil, ErrNone
	}
	return img, nil
}

func decode(data []byte, config func(io.Reader) (image.Config, error), read func(io.Reader) (image.Image, error)) (image.Image, error) {
	if len(data) > MaxFile {
		return nil, ErrNone
	}
	c, err := config(bytes.NewReader(data))
	if err != nil || c.Width < 1 || c.Height < 1 || c.Width > maxSource || c.Height > maxSource {
		return nil, ErrNone
	}
	img, err := read(bytes.NewReader(data))
	if err != nil {
		return nil, ErrNone
	}
	return img, nil
}

// TGA reads the icon of a Wii U game: true colors, 24 or 32 bits, not
// compressed.
func TGA(data []byte) (image.Image, error) {
	const header = 18
	if len(data) < header || len(data) > MaxFile || data[1] != 0 || data[2] != 2 {
		return nil, ErrNone
	}
	w, h := int(binary.LittleEndian.Uint16(data[12:])), int(binary.LittleEndian.Uint16(data[14:]))
	size, from := int(data[16])/8, header+int(data[0])
	if w < 1 || h < 1 || w > maxSource || h > maxSource || data[16] != 24 && data[16] != 32 || len(data)-from < w*h*size {
		return nil, ErrNone
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range w * h {
		p := data[from+i*size:]
		y := i / w
		if data[17]&0x20 == 0 {
			y = h - 1 - y // from the bottom
		}
		c := color.NRGBA{p[2], p[1], p[0], 255}
		if size == 4 {
			c.A = p[3]
		}
		img.SetNRGBA(i%w, y, c)
	}
	return shown(img)
}

// Encode writes a picture as a PNG of side pixels a side at most. The same
// picture always gives the same bytes.
func Encode(img image.Image, side int) ([]byte, error) {
	var out bytes.Buffer
	if err := png.Encode(&out, fit(img, side)); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// fit shrinks a picture larger than most pixels a side, each pixel being the mean of those
// it stands for.
func fit(img image.Image, most int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	side := max(w, h)
	if side <= most {
		return img
	}
	tw, th := max(1, w*most/side), max(1, h*most/side)
	out := image.NewNRGBA(image.Rect(0, 0, tw, th))
	for y := range th {
		for x := range tw {
			var r, g, bl, a, n uint64
			for sy := y * h / th; sy < max((y+1)*h/th, y*h/th+1); sy++ {
				for sx := x * w / tw; sx < max((x+1)*w/tw, x*w/tw+1); sx++ {
					cr, cg, cb, ca := img.At(b.Min.X+sx, b.Min.Y+sy).RGBA()
					r, g, bl, a, n = r+uint64(cr), g+uint64(cg), bl+uint64(cb), a+uint64(ca), n+1
				}
			}
			out.Set(x, y, color.RGBA64{uint16(r / n), uint16(g / n), uint16(bl / n), uint16(a / n)})
		}
	}
	return out
}
