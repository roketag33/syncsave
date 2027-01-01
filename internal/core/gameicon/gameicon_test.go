package gameicon_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"testing"

	"github.com/roketag33/syncsave/internal/core/gameicon"
	"github.com/roketag33/syncsave/internal/synthtest"
)

type reader func(io.ReaderAt) (image.Image, error)

func whole(f func([]byte) (image.Image, error)) reader {
	return func(r io.ReaderAt) (image.Image, error) {
		b, err := io.ReadAll(io.NewSectionReader(r, 0, 4<<20))
		if err != nil {
			return nil, err
		}
		return f(b)
	}
}

type sample struct {
	name string
	read reader
	data []byte
	w, h int
}

func samples() []sample {
	return []sample{
		{"nds", gameicon.NDS, synthtest.NDSWithIcon("a game"), 32, 32},
		{"ps1", gameicon.PS1Card, synthtest.PS1Card(), 16, 16},
		{"gci shared", gameicon.GCI, synthtest.GCIWithIcon("GAMEMK", "save", 1, 1, 2, 1), 32, 32},
		{"gci direct", gameicon.GCI, synthtest.GCIWithIcon("GAMEMK", "save", 2, 2), 32, 32},
		{"gci own", gameicon.GCI, synthtest.GCIWithIcon("GAMEMK", "save", 0, 3, 1), 32, 32},
		{"wii", gameicon.WiiBanner, synthtest.WiiBanner(), 48, 48},
		{"3ds", gameicon.N3DS, synthtest.N3DSROM(0x0004000000055D00, false), 48, 48},
		{"png", whole(gameicon.PNG), synthtest.PNG(144, 80), 144, 80},
		{"jpeg", whole(gameicon.JPEG), synthtest.JPEG(256, 256), 256, 256},
		{"cover", whole(func(b []byte) (image.Image, error) { return gameicon.Cover(nil, b) }), synthtest.PNG(200, 250), 200, 250},
		{"tga", whole(gameicon.TGA), synthtest.TGA(128, 128), 128, 128},
	}
}

func near(a, b color.Color) bool {
	r, g, bl, al := a.RGBA()
	R, G, B, A := b.RGBA()
	for _, d := range []int{int(r) - int(R), int(g) - int(G), int(bl) - int(B), int(al) - int(A)} {
		if d > 0x2000 || d < -0x2000 {
			return false
		}
	}
	return true
}

func TestPictures(t *testing.T) {
	for _, s := range samples() {
		img, err := s.read(bytes.NewReader(s.data))
		if err != nil {
			t.Errorf("%s: %v", s.name, err)
			continue
		}
		if b := img.Bounds(); b.Dx() != s.w || b.Dy() != s.h {
			t.Errorf("%s: %v", s.name, b)
			continue
		}
		for _, at := range [][2]int{{0, 0}, {1, 1}, {s.w/2 - 2, s.h - 1}, {s.w/2 + 1, 0}, {s.w - 1, s.h - 1}, {5, 9}} {
			if s.name == "jpeg" && at == [2]int{0, 0} || s.name == "jpeg" && at == [2]int{1, 1} {
				continue // one pixel is lost in a JPEG
			}
			if got, want := img.At(at[0], at[1]), synthtest.Invented(at[0], at[1], s.w); !near(got, want) {
				t.Errorf("%s at %v: %v, want %v", s.name, at, got, want)
			}
		}
		data, err := gameicon.Encode(img, gameicon.MaxSide)
		again, _ := gameicon.Encode(img, gameicon.MaxSide)
		if c, perr := png.DecodeConfig(bytes.NewReader(data)); err != nil || perr != nil || c.Width != s.w || !bytes.Equal(data, again) {
			t.Errorf("%s: %v, %v", s.name, err, perr)
		}
	}
}

func TestLargePicturesShrink(t *testing.T) {
	img, err := gameicon.PNG(synthtest.PNG(1000, 500))
	if err != nil {
		t.Fatal(err)
	}
	data, err := gameicon.Encode(img, gameicon.MaxSide)
	if err != nil {
		t.Fatal(err)
	}
	out, err := png.Decode(bytes.NewReader(data))
	if err != nil || out.Bounds().Dx() != 256 || out.Bounds().Dy() != 128 || !near(out.At(3, 3), color.NRGBA{255, 0, 0, 255}) {
		t.Errorf("%v, %v", out.Bounds(), err)
	}
}

// A cover is known by its content; a WebP is read, and the bounds come first.
func TestCovers(t *testing.T) {
	// 1 by 1, lossless: the smallest WebP.
	webp := []byte("RIFF\x1a\x00\x00\x00WEBPVP8L\x0d\x00\x00\x00\x2f\x00\x00\x00\x10\x07\x10\x11\x11\x88\x88\xfe\x07\x00")
	for name, data := range map[string][]byte{"png": synthtest.PNG(700, 900), "jpeg": synthtest.JPEG(700, 900), "webp": webp} {
		img, err := gameicon.Cover(nil, data)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		out, err := gameicon.Encode(img, gameicon.MaxCoverSide)
		if c, cerr := png.DecodeConfig(bytes.NewReader(out)); err != nil || cerr != nil || c.Height > 512 || name != "webp" && c.Height != 512 {
			t.Errorf("%s: %+v, %v, %v", name, c, err, cerr)
		}
	}
	big := synthtest.PNG(1, 1)
	copy(big[16:], "\x00\x00\x10\x00\x00\x00\x10\x00") // 4096 by 4096
	for name, data := range map[string][]byte{"too many pixels": big, "too heavy": make([]byte, gameicon.MaxCoverFile+1), "a text": []byte("cover"), "cut": webp[:20], "empty": nil} {
		if _, err := gameicon.Cover(nil, data); err != gameicon.ErrNone {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// An encrypted game has no picture, and its title id is still read.
func TestEncryptedGameHasNoPicture(t *testing.T) {
	rom := bytes.NewReader(synthtest.N3DSROM(0x0004000000055D00, true))
	if _, err := gameicon.N3DS(rom); err != gameicon.ErrNone {
		t.Errorf("%v", err)
	}
	if id, err := gameicon.N3DSTitle(rom); err != nil || id != 0x0004000000055D00 {
		t.Errorf("%x, %v", id, err)
	}
}

// Sizes a file announces are refused before anything is decoded.
func TestHugePicturesAreRefused(t *testing.T) {
	big := synthtest.PNG(1, 1)
	copy(big[16:], "\x00\x01\x00\x00\x00\x01\x00\x00") // 65536 by 65536
	if _, err := gameicon.PNG(big); err != gameicon.ErrNone {
		t.Errorf("png: %v", err)
	}
	tga := synthtest.TGA(2, 2)
	copy(tga[12:], "\xff\xff\xff\xff")
	if _, err := gameicon.TGA(tga); err != gameicon.ErrNone {
		t.Errorf("tga: %v", err)
	}
	if _, err := gameicon.JPEG(make([]byte, gameicon.MaxFile+1)); err != gameicon.ErrNone {
		t.Errorf("jpeg: %v", err)
	}
}

// A content cut anywhere gives a picture or none, never a panic nor a read
// outside of what it holds.
func TestCutContents(t *testing.T) {
	for _, s := range samples() {
		step := max(1, len(s.data)/400)
		for n := 0; n < len(s.data); n += step {
			if _, err := s.read(bytes.NewReader(s.data[:n])); err != nil && err != gameicon.ErrNone {
				t.Fatalf("%s cut at %d: %v", s.name, n, err)
			}
		}
	}
}

func FuzzPictures(f *testing.F) {
	all := samples()
	for i, s := range all {
		f.Add(uint8(i), s.data[:min(len(s.data), 64<<10)])
	}
	f.Fuzz(func(t *testing.T, which uint8, data []byte) {
		s := all[int(which)%len(all)]
		img, err := s.read(bytes.NewReader(data))
		if err != nil {
			return
		}
		out, err := gameicon.Encode(img, gameicon.MaxSide)
		if err != nil {
			t.Fatal(err)
		}
		if c, err := png.DecodeConfig(bytes.NewReader(out)); err != nil || c.Width > gameicon.MaxSide || c.Height > gameicon.MaxSide {
			t.Fatalf("%+v, %v", c, err)
		}
	})
}
