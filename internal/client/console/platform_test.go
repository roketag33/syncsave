package console

import (
	"encoding/binary"
	"go/parser"
	"go/token"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// encodeEvents writes events as struct input_event of size bytes, the
// timeval zeroed.
func encodeEvents(size int, evs ...rawEvent) []byte {
	var raw []byte
	for _, ev := range evs {
		b := make([]byte, size)
		binary.NativeEndian.PutUint16(b[size-8:], ev.Type)
		binary.NativeEndian.PutUint16(b[size-6:], ev.Code)
		binary.NativeEndian.PutUint32(b[size-4:], uint32(ev.Value))
		for i := 0; i < size-8; i++ {
			b[i] = 0xAB // a timestamp must not leak into the event
		}
		raw = append(raw, b...)
	}
	return raw
}

func TestDecodeEvents(t *testing.T) {
	evs := []rawEvent{
		{Type: evKey, Code: btnEast, Value: 1},
		{Type: evKey, Code: btnEast, Value: 0},
		{Type: evAbs, Code: absHat0Y, Value: -1},
		{Type: 0, Code: 0, Value: 0},
	}
	for _, size := range []int{16, 24} { // 32-bit ARM, 64-bit
		raw := encodeEvents(size, evs...)
		raw = append(raw, 1, 2, 3) // a partial event is dropped
		got := decodeEvents(raw, size)
		if len(got) != len(evs) {
			t.Fatalf("size %d: %d events, want %d", size, len(got), len(evs))
		}
		for i := range evs {
			if got[i] != evs[i] {
				t.Errorf("size %d event %d: %+v, want %+v", size, i, got[i], evs[i])
			}
		}
	}
	if got := decodeEvents([]byte{1, 2, 3}, 4); got != nil {
		t.Errorf("events of a too small size: %v", got)
	}
}

func TestButtonOf(t *testing.T) {
	keys := keyMap(map[string]uint16{"key_menu": 0x13a, "key_east": 0x130, "unknown": 1})
	tests := []struct {
		ev   rawEvent
		want Button
	}{
		{rawEvent{evKey, btnSouth, 0}, ButtonNone}, // release
		{rawEvent{evKey, btnEast, 2}, ButtonNone},  // repeat
		{rawEvent{evKey, btnNorth, 1}, ButtonNorth},
		{rawEvent{evKey, btnWest, 1}, ButtonWest},
		{rawEvent{evKey, btnDpadUp, 1}, ButtonUp},
		{rawEvent{evKey, btnDpadDown, 1}, ButtonDown},
		{rawEvent{evKey, btnStart, 1}, ButtonMenu},
		{rawEvent{evKey, btnMode, 1}, ButtonMenu},
		{rawEvent{evKey, 0x13a, 1}, ButtonMenu},    // override
		{rawEvent{evKey, btnSouth, 1}, ButtonEast}, // override of a default code
		{rawEvent{evAbs, absHat0X, -1}, ButtonLeft},
		{rawEvent{evAbs, absHat0X, 1}, ButtonRight},
		{rawEvent{evAbs, absHat0Y, -1}, ButtonUp},
		{rawEvent{evAbs, absHat0Y, 1}, ButtonDown},
		{rawEvent{evAbs, absHat0Y, 0}, ButtonNone},
		{rawEvent{evAbs, 0x00, 1}, ButtonNone},
		{rawEvent{evKey, 0x1, 1}, ButtonNone},
	}
	for _, tt := range tests {
		if got := buttonOf(tt.ev, keys); got != tt.want {
			t.Errorf("buttonOf(%+v) = %v, want %v", tt.ev, got, tt.want)
		}
	}
}

// Story 6.2, E06-REQ-45: the hold of A needs presses and releases; a
// repeat means the key is still held.
func TestEventOf(t *testing.T) {
	keys := keyMap(nil)
	tests := []struct {
		ev   rawEvent
		want Event
		ok   bool
	}{
		{rawEvent{evKey, btnEast, 1}, Event{Button: ButtonEast, Down: true}, true},
		{rawEvent{evKey, btnEast, 2}, Event{}, false}, // repeat: still held
		{rawEvent{evKey, btnEast, 0}, Event{Button: ButtonEast}, true},
		{rawEvent{evKey, 0x1, 0}, Event{}, false}, // unknown key
		{rawEvent{evAbs, absHat0X, 1}, Event{Button: ButtonRight, Down: true}, true},
		{rawEvent{evAbs, absHat0X, 0}, Event{}, false},
	}
	for _, tt := range tests {
		got, ok := eventOf(tt.ev, keys)
		if got != tt.want || ok != tt.ok {
			t.Errorf("eventOf(%+v) = %+v, %v; want %+v, %v", tt.ev, got, ok, tt.want, tt.ok)
		}
	}
}

func TestPixelConversion(t *testing.T) {
	tests := []struct {
		c      color.RGBA
		rgb565 uint16
		xrgb   uint32
	}{
		{color.RGBA{0, 0, 0, 255}, 0x0000, 0xFF000000},
		{color.RGBA{255, 255, 255, 255}, 0xFFFF, 0xFFFFFFFF},
		{color.RGBA{255, 0, 0, 255}, 0xF800, 0xFFFF0000},
		{color.RGBA{0, 255, 0, 255}, 0x07E0, 0xFF00FF00},
		{color.RGBA{0, 0, 255, 255}, 0x001F, 0xFF0000FF},
		{color.RGBA{0x8A, 0xB4, 0xFF, 255}, 0x8DBF, 0xFF8AB4FF},
	}
	for _, tt := range tests {
		if got := toRGB565(tt.c); got != tt.rgb565 {
			t.Errorf("toRGB565(%v) = %#04x, want %#04x", tt.c, got, tt.rgb565)
		}
		if got := toXRGB(tt.c); got != tt.xrgb {
			t.Errorf("toXRGB(%v) = %#08x, want %#08x", tt.c, got, tt.xrgb)
		}
	}
	b := make([]byte, 4)
	pixelFormat{bpp: 32, redShift: 0, greenShift: 8, blueShift: 16}.put(b, color.RGBA{1, 2, 3, 255})
	if got := binary.NativeEndian.Uint32(b); got != 0xFF030201 {
		t.Errorf("XBGR pixel %#08x", got)
	}
}

func testFrame() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, Width, Height))
	for y := 0; y < Height; y++ {
		for x := 0; x < Width; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(x), uint8(y), uint8(x ^ y), 255})
		}
	}
	return img
}

func TestBlit(t *testing.T) {
	src := testFrame()
	tests := []struct {
		name       string
		w, h, bpp  int
		dx, dy     int // a framebuffer pixel
		sx, sy     int // the frame pixel it shows, -1 for black
		strideFrom int
	}{
		{"same size 32", 640, 480, 32, 10, 20, 10, 20, 0},
		{"same size 16 with padding", 640, 480, 16, 639, 479, 639, 479, 64},
		{"twice as big", 1280, 960, 32, 21, 41, 10, 20, 0},
		{"bigger, centred", 720, 480, 32, 40 + 5, 7, 5, 7, 0},
		{"bigger border is black", 720, 480, 32, 10, 7, -1, -1, 0},
		{"smaller, centred crop", 320, 240, 32, 0, 0, 160, 120, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := formatXRGB
			if tt.bpp == 16 {
				f = formatRGB565
			}
			stride := tt.w*tt.bpp/8 + tt.strideFrom
			dst := make([]byte, stride*tt.h)
			for i := range dst {
				dst[i] = 0x55 // blit clears what it does not draw
			}
			blit(dst, stride, tt.w, tt.h, f, src)
			off := tt.dy*stride + tt.dx*tt.bpp/8
			want := color.RGBA{0, 0, 0, 255}
			if tt.sx >= 0 {
				want = src.RGBAAt(tt.sx, tt.sy)
			}
			if tt.bpp == 16 {
				if got := binary.NativeEndian.Uint16(dst[off:]); got != toRGB565(want) {
					t.Errorf("pixel %#04x, want %#04x", got, toRGB565(want))
				}
				return
			}
			got := binary.NativeEndian.Uint32(dst[off:])
			if tt.sx < 0 {
				if got != 0 {
					t.Errorf("border pixel %#08x, want black", got)
				}
				return
			}
			if got != toXRGB(want) {
				t.Errorf("pixel %#08x, want %#08x", got, toXRGB(want))
			}
		})
	}
}

func TestParseFBGeometry(t *testing.T) {
	g, err := parseFBGeometry("16\n", "1280\n", "640,960\n")
	if err != nil || g != (fbGeometry{bpp: 16, stride: 1280, width: 640, height: 960}) {
		t.Fatalf("geometry %+v, %v", g, err)
	}
	g, err = parseFBGeometry("32", "", "720,720")
	if err != nil || g.stride != 2880 {
		t.Fatalf("geometry without stride %+v, %v", g, err)
	}
	for _, bad := range [][3]string{{"24", "0", "640,480"}, {"x", "", "640,480"}, {"16", "", "640x480"}, {"16", "", "0,480"}} {
		if _, err := parseFBGeometry(bad[0], bad[1], bad[2]); err == nil {
			t.Errorf("parseFBGeometry(%q) succeeded", bad)
		}
	}
}

func TestWifiUpIn(t *testing.T) {
	root := t.TempDir()
	write := func(iface, state string) {
		dir := filepath.Join(root, "class", "net", iface)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "operstate"), []byte(state), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if wifiUpIn(root) {
		t.Fatal("Wi-Fi up without interface")
	}
	write("eth0", "up\n")
	write("wlan0", "down\n")
	if wifiUpIn(root) {
		t.Fatal("Wi-Fi up with wlan0 down and a wired link up")
	}
	write("wlp1s0", "up\n")
	if !wifiUpIn(root) {
		t.Fatal("Wi-Fi down with wlp1s0 up")
	}
}

// E06-REQ-29, AD-03: the console application is pure Go, without web
// engine, and a client of the local API only.
func TestImports(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	seen := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, file, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		seen++
		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			switch {
			case path == "C":
				t.Errorf("%s uses cgo", file)
			case strings.Contains(path, "internal/client/service"), strings.Contains(path, "internal/core"):
				t.Errorf("%s imports %s: the console talks to the Daemon only", file, path)
			case strings.Contains(path, "webview"), strings.Contains(path, "cef"), strings.Contains(path, "electron"):
				t.Errorf("%s imports the web engine %s", file, path)
			}
		}
	}
	if seen == 0 {
		t.Fatal("no source file found")
	}
}
