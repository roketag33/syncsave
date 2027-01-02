package synthtest

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
)

// The pictures invented here are all the same: red on the left half, blue on
// the right one, a green first pixel.

// Invented returns the color of the picture at x, y, w pixels wide.
func Invented(x, y, w int) color.NRGBA {
	switch {
	case x == 0 && y == 0:
		return color.NRGBA{0, 255, 0, 255}
	case x < w/2:
		return color.NRGBA{255, 0, 0, 255}
	}
	return color.NRGBA{0, 0, 255, 255}
}

// bgr and rgb are the colors above in 15 bits, red low or red high.
func bgr(c color.NRGBA) uint16 {
	return uint16(c.R)>>3 | uint16(c.G)>>3<<5 | uint16(c.B)>>3<<10
}

func rgb(c color.NRGBA) uint16 {
	return 0x8000 | uint16(c.R)>>3<<10 | uint16(c.G)>>3<<5 | uint16(c.B)>>3
}

var palette = []color.NRGBA{{}, {255, 0, 0, 255}, {0, 0, 255, 255}, {0, 255, 0, 255}}

func inPalette(x, y, w int) byte {
	for i, c := range palette {
		if c == Invented(x, y, w) {
			return byte(i)
		}
	}
	return 0
}

// NDSWithIcon is NDSROM with the picture.
func NDSWithIcon(label string) []byte {
	const icon = 0x6000
	rom := NDSROM(label, 0)
	b := rom[icon:]
	clear(b[:0x240])
	b[0] = 1
	for y := range 32 {
		for x := range 32 {
			i := (y/8*4+x/8)*64 + y%8*8 + x%8
			b[0x20+i/2] |= inPalette(x, y, 32) << (i % 2 * 4)
		}
	}
	for i, c := range palette {
		binary.LittleEndian.PutUint16(b[0x220+2*i:], bgr(c))
	}
	return rom
}

// PS1Card returns a memory card whose second block is a save with the picture.
func PS1Card() []byte {
	card := make([]byte, 128<<10)
	copy(card, "MC")
	for i := 1; i < 16; i++ {
		card[i*0x80] = 0xA0
	}
	card[2*0x80] = 0x51
	b := card[2*0x2000:]
	copy(b, "SC\x11\x01")
	for i, c := range palette {
		binary.LittleEndian.PutUint16(b[0x60+2*i:], bgr(c))
	}
	for i := range 256 {
		b[0x80+i/2] |= inPalette(i%16, i/16, 16) << (i % 2 * 4)
	}
	return card
}

func direct(out []byte, w, h int) {
	i := 0
	for ty := 0; ty < h; ty += 4 {
		for tx := 0; tx < w; tx += 4 {
			for y := range 4 {
				for x := range 4 {
					binary.BigEndian.PutUint16(out[2*i:], rgb(Invented(tx+x, ty+y, w)))
					i++
				}
			}
		}
	}
}

// GCIWithIcon is GCI with a banner of the format given (0 to 2), then icons of
// the formats given (1 to 3), the first one being the picture.
func GCIWithIcon(game, name string, banner int, icons ...int) []byte {
	out := GCI(game, name, 4, "")
	const at = 0x40
	out[7] = byte(banner)
	binary.BigEndian.PutUint32(out[0x2C:], at)
	off := 0x40 + at + []int{0, 96*32 + 512, 96 * 32 * 2}[banner]
	colors := make([]byte, 512)
	for i, c := range palette {
		binary.BigEndian.PutUint16(colors[2*i:], rgb(c))
	}
	var formats, speeds uint16
	for n, f := range icons {
		formats |= uint16(f) << (2 * n)
		speeds |= 1 << (2 * n)
		if f == 2 {
			direct(out[off:], 32, 32)
			off += 32 * 32 * 2
			continue
		}
		for i := range 32 * 32 {
			t, p := i/32, i%32
			out[off+i] = inPalette(t%4*8+p%8, t/4*4+p/8, 32)
		}
		if off += 32 * 32; f == 3 {
			off += copy(out[off:], colors)
		}
	}
	copy(out[off:], colors) // the one shared, after the last icon
	binary.BigEndian.PutUint16(out[0x30:], formats)
	binary.BigEndian.PutUint16(out[0x32:], speeds)
	return out
}

// WiiBanner returns the banner.bin of a Wii save with the picture.
func WiiBanner() []byte {
	out := make([]byte, 0xA0+192*64*2+48*48*2)
	copy(out, "WIBN")
	direct(out[0xA0+192*64*2:], 48, 48)
	return out
}

// N3DSROM returns a 3DS game card image of one program, with the picture, in
// clear or said to be encrypted.
func N3DSROM(title uint64, encrypted bool) []byte {
	const base, exefs, smdh = 0x4000, 0x4000 + 0xA00, 0x4000 + 0xA00 + 0x200 + 0x200
	out := make([]byte, smdh+0x36C0)
	copy(out[0x100:], "NCSD")
	binary.LittleEndian.PutUint32(out[0x120:], base/0x200)
	h := out[base:]
	copy(h[0x100:], "NCCH")
	binary.LittleEndian.PutUint64(h[0x118:], title)
	if !encrypted {
		h[0x18F] = 4
	}
	binary.LittleEndian.PutUint32(h[0x1A0:], (exefs-base)/0x200)
	copy(out[exefs:], ".code")
	copy(out[exefs+16:], "icon")
	binary.LittleEndian.PutUint32(out[exefs+16+8:], 0x200)
	copy(out[smdh:], "SMDH")
	for y := range 48 {
		for x := range 48 {
			c, i := Invented(x, y, 48), 0
			for bit := range 3 {
				i |= x>>bit&1<<(2*bit) | y>>bit&1<<(2*bit+1)
			}
			binary.LittleEndian.PutUint16(out[smdh+0x24C0+2*((y/8*6+x/8)*64+i):], uint16(c.R)>>3<<11|uint16(c.G)>>2<<5|uint16(c.B)>>3)
		}
	}
	return out
}

func picture(w, h int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, Invented(x, y, w))
		}
	}
	return img
}

// PNG and JPEG return the picture, w by h pixels.
func PNG(w, h int) []byte {
	var out bytes.Buffer
	_ = png.Encode(&out, picture(w, h))
	return out.Bytes()
}

func JPEG(w, h int) []byte {
	var out bytes.Buffer
	_ = jpeg.Encode(&out, picture(w, h), nil)
	return out.Bytes()
}

// TGA returns the picture as the Wii U keeps it: 32 bits, from the bottom.
func TGA(w, h int) []byte {
	out := make([]byte, 18, 18+4*w*h)
	out[2], out[16], out[17] = 2, 32, 8
	binary.LittleEndian.PutUint16(out[12:], uint16(w))
	binary.LittleEndian.PutUint16(out[14:], uint16(h))
	for y := h - 1; y >= 0; y-- {
		for x := range w {
			c := Invented(x, y, w)
			out = append(out, c.B, c.G, c.R, c.A)
		}
	}
	return out
}

// Disc returns the start of a GameCube or Wii disc image: container is "", or
// "RVZ", "WBFS" or "CISO".
func Disc(code string, number byte, wii bool, container string) []byte {
	h := make([]byte, 0x440)
	copy(h, code)
	h[6] = number
	if wii {
		binary.BigEndian.PutUint32(h[0x18:], 0x5D1C9EA3)
	} else {
		binary.BigEndian.PutUint32(h[0x1C:], 0xC2339F3D)
	}
	at := map[string]int{"RVZ": 0x58, "WBFS": 0x200, "CISO": 0x8000}[container]
	out := make([]byte, at+len(h))
	switch container {
	case "RVZ":
		copy(out, "RVZ\x01")
	case "WBFS":
		copy(out, "WBFS")
		out[8] = 9
	case "CISO":
		copy(out, "CISO")
	}
	copy(out[at:], h)
	return out
}

// PSPDisc returns a PSP disc image whose UMD_DATA.BIN names code ("ULUS-10336").
func PSPDisc(code string) []byte {
	const sector = 2048
	out := make([]byte, 20*sector)
	copy(out[16*sector:], "\x01CD001")
	root := out[16*sector+156:]
	binary.LittleEndian.PutUint32(root[2:], 18)
	binary.LittleEndian.PutUint32(root[10:], sector)
	dir := out[18*sector:]
	for _, name := range []string{"\x00", "\x01", "UMD_DATA.BIN;1"} {
		n := 33 + len(name) + len(name)%2
		dir[0], dir[32] = byte(n), byte(len(name))
		binary.LittleEndian.PutUint32(dir[2:], 19)
		copy(dir[33:], name)
		dir = dir[n:]
	}
	copy(out[19*sector:], code+"|0000000000000000|0001|G")
	return out
}
