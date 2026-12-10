//go:build linux

package console

import (
	"encoding/binary"
	"fmt"
	"image"
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	fbDevice = "/dev/fb0"
	fbSysfs  = "/class/graphics/fb0/"
	// fbioGetVScreenInfo is FBIOGET_VSCREENINFO (linux/fb.h).
	fbioGetVScreenInfo = 0x4600
	// fbVarScreenInfoSize is sizeof(struct fb_var_screeninfo).
	fbVarScreenInfoSize = 160
)

// fbDisplay draws on the Linux framebuffer.
type fbDisplay struct {
	f      *os.File
	mem    []byte // the mapped framebuffer, nil when writes go through pwrite
	buf    []byte // the visible screen, drawn before it is copied
	stride int
	w, h   int
	offset int // byte offset of the visible screen
	format pixelFormat
}

// OpenDisplay opens /dev/fb0. Its geometry comes from sysfs
// (/sys/class/graphics/fb0/{bits_per_pixel,stride,virtual_size}); the
// visible size, the panned offset and the colour order come from
// FBIOGET_VSCREENINFO when the driver answers it. 16 bits per pixel is
// RGB565, 32 bits XRGB8888 unless the driver says otherwise.
func OpenDisplay() (Display, error) {
	read := func(name string) string {
		data, _ := os.ReadFile(sysfsRoot + fbSysfs + name)
		return string(data)
	}
	g, err := parseFBGeometry(read("bits_per_pixel"), read("stride"), read("virtual_size"))
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(fbDevice, os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("open the framebuffer: %w", err)
	}
	d := &fbDisplay{f: f, stride: g.stride, w: g.width, h: g.height, format: formatXRGB}
	if g.bpp == 16 {
		d.format = formatRGB565
	}
	var info [fbVarScreenInfoSize]byte
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, f.Fd(), fbioGetVScreenInfo, uintptr(unsafe.Pointer(&info[0]))); errno == 0 {
		u32 := func(off int) int { return int(binary.NativeEndian.Uint32(info[off : off+4])) }
		if xres, yres := u32(0), u32(4); xres > 0 && yres > 0 && xres <= g.width && yres <= g.height {
			d.w, d.h = xres, yres
		}
		d.offset = u32(20)*g.stride + u32(16)*g.bpp/8
		if r, gr, b := u32(32), u32(44), u32(56); g.bpp == 32 && r != gr && gr != b && r != b && max(r, gr, b) <= 24 {
			d.format = pixelFormat{bpp: 32, redShift: uint(r), greenShift: uint(gr), blueShift: uint(b)}
		}
	}
	size := g.stride * g.height
	if d.offset < 0 || d.offset+d.stride*d.h > size {
		d.offset = 0
	}
	if mem, err := unix.Mmap(int(f.Fd()), 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED); err == nil {
		d.mem = mem
	}
	d.buf = make([]byte, d.stride*d.h)
	return d, nil
}

// Show draws img, scaled or cropped to the screen.
func (d *fbDisplay) Show(img *image.RGBA) error {
	blit(d.buf, d.stride, d.w, d.h, d.format, img)
	if d.mem != nil {
		copy(d.mem[d.offset:], d.buf)
		return nil
	}
	if _, err := d.f.WriteAt(d.buf, int64(d.offset)); err != nil {
		return fmt.Errorf("write the framebuffer: %w", err)
	}
	return nil
}

// Close unmaps and closes the framebuffer.
func (d *fbDisplay) Close() error {
	if d.mem != nil {
		_ = unix.Munmap(d.mem)
		d.mem = nil
	}
	return d.f.Close()
}
