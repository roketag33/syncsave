package console

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"strconv"
	"strings"
)

// toRGB565 packs c into 16 bits: 5 of red, 6 of green, 5 of blue.
func toRGB565(c color.RGBA) uint16 {
	return uint16(c.R>>3)<<11 | uint16(c.G>>2)<<5 | uint16(c.B>>3)
}

// toXRGB packs c into 32 bits as XRGB8888 (BGRA in memory on a
// little-endian machine), the unused byte set.
func toXRGB(c color.RGBA) uint32 {
	return 0xFF000000 | uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
}

// pixelFormat is the format of the framebuffer: 16 bits per pixel is
// RGB565; 32 bits uses the shifts of each colour.
type pixelFormat struct {
	bpp                             int
	redShift, greenShift, blueShift uint
}

var (
	formatRGB565 = pixelFormat{bpp: 16, redShift: 11, greenShift: 5}
	formatXRGB   = pixelFormat{bpp: 32, redShift: 16, greenShift: 8}
)

// put writes c at the start of dst.
func (f pixelFormat) put(dst []byte, c color.RGBA) {
	if f.bpp == 16 {
		binary.NativeEndian.PutUint16(dst, toRGB565(c))
		return
	}
	var v uint32
	if f.redShift == 16 && f.greenShift == 8 && f.blueShift == 0 {
		v = toXRGB(c)
	} else {
		v = uint32(c.R)<<f.redShift | uint32(c.G)<<f.greenShift | uint32(c.B)<<f.blueShift
		if f.redShift != 24 && f.greenShift != 24 && f.blueShift != 24 {
			v |= 0xFF000000
		}
	}
	binary.NativeEndian.PutUint32(dst, v)
}

// blit draws src, a 640 x 480 frame, into dst, a framebuffer of w x h
// pixels and stride bytes per line: scaled up by the largest whole factor
// (nearest pixel) and centred when the framebuffer is bigger, centred and
// cropped when it is smaller. The rest is black.
func blit(dst []byte, stride, w, h int, f pixelFormat, src *image.RGBA) {
	bpp := f.bpp / 8
	clear(dst)
	scale := max(1, min(w/Width, h/Height))
	offX := (w - Width*scale) / 2
	offY := (h - Height*scale) / 2
	for y := max(0, offY); y < min(h, offY+Height*scale); y++ {
		sy := (y - offY) / scale
		row := dst[y*stride:]
		for x := max(0, offX); x < min(w, offX+Width*scale); x++ {
			sx := (x - offX) / scale
			i := src.PixOffset(sx, sy)
			p := src.Pix[i : i+4 : i+4]
			f.put(row[x*bpp:], color.RGBA{p[0], p[1], p[2], 0xFF})
		}
	}
}

// fbGeometry is the geometry of a framebuffer.
type fbGeometry struct {
	bpp, stride int
	// width and height are the virtual size, which may hold two screens.
	width, height int
}

// parseFBGeometry reads the sysfs files bits_per_pixel, stride and
// virtual_size ("640,480") of a framebuffer.
func parseFBGeometry(bpp, stride, virtualSize string) (fbGeometry, error) {
	var g fbGeometry
	var err error
	if g.bpp, err = strconv.Atoi(strings.TrimSpace(bpp)); err != nil {
		return g, fmt.Errorf("framebuffer bits_per_pixel %q: %v", bpp, err)
	}
	if g.bpp != 16 && g.bpp != 32 {
		return g, fmt.Errorf("framebuffer of %d bits per pixel: only 16 and 32 are supported", g.bpp)
	}
	w, h, ok := strings.Cut(strings.TrimSpace(virtualSize), ",")
	if !ok {
		return g, fmt.Errorf("framebuffer virtual_size %q: expected width,height", virtualSize)
	}
	if g.width, err = strconv.Atoi(w); err != nil || g.width <= 0 {
		return g, fmt.Errorf("framebuffer virtual_size %q: bad width", virtualSize)
	}
	if g.height, err = strconv.Atoi(h); err != nil || g.height <= 0 {
		return g, fmt.Errorf("framebuffer virtual_size %q: bad height", virtualSize)
	}
	if s := strings.TrimSpace(stride); s != "" {
		if g.stride, err = strconv.Atoi(s); err != nil {
			return g, fmt.Errorf("framebuffer stride %q: %v", stride, err)
		}
	}
	if g.stride < g.width*g.bpp/8 {
		g.stride = g.width * g.bpp / 8
	}
	return g, nil
}
