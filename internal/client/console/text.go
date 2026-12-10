package console

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"rsc.io/qr"

	"github.com/roketag33/syncsave/i18n"
)

// The Go fonts cover Latin-1 and Latin Extended, so French and Spanish
// accents render. Faces are not safe for concurrent use: every use goes
// through Render, which holds renderMu.
var (
	fontRegular, fontBold *opentype.Font
	faceCache             = map[faceKey]font.Face{}
)

type faceKey struct {
	px   int
	bold bool
}

func face(px int, bold bool) font.Face {
	k := faceKey{px, bold}
	if f, ok := faceCache[k]; ok {
		return f
	}
	if fontRegular == nil {
		var err error
		if fontRegular, err = opentype.Parse(goregular.TTF); err != nil {
			panic(fmt.Sprintf("console: embedded Go Regular font: %v", err))
		}
		if fontBold, err = opentype.Parse(gobold.TTF); err != nil {
			panic(fmt.Sprintf("console: embedded Go Bold font: %v", err))
		}
	}
	src := fontRegular
	if bold {
		src = fontBold
	}
	f, err := opentype.NewFace(src, &opentype.FaceOptions{Size: float64(px), DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		panic(fmt.Sprintf("console: font face of %d px: %v", px, err))
	}
	faceCache[k] = f
	return f
}

// style is the size, weight and colour of a text.
type style struct {
	px   int
	bold bool
	col  color.RGBA
}

type align int

const (
	alignLeft align = iota
	alignCenter
	alignRight
)

// canvas draws one frame and records every text it draws.
type canvas struct {
	cat          *i18n.Catalog
	lang, layout string
	img          *image.RGBA
	texts        []DrawnText
	qrCode       *qr.Code
	qrRect       image.Rectangle
	qrModule     int
}

func newCanvas(cat *i18n.Catalog, lang, layout string) *canvas {
	img := image.NewRGBA(image.Rect(0, 0, Width, Height))
	draw.Draw(img, img.Bounds(), image.NewUniform(colBackground), image.Point{}, draw.Src)
	return &canvas{cat: cat, lang: lang, layout: layout, img: img}
}

// t translates key; a nil catalogue returns the key.
func (c *canvas) t(key string, args ...string) string {
	if c.cat == nil {
		return key
	}
	return c.cat.T(c.lang, key, args...)
}

// lineHeight is the height of one line of st, without spacing.
func lineHeight(st style) (asc, desc int) {
	m := face(st.px, st.bold).Metrics()
	return m.Ascent.Ceil(), m.Descent.Ceil()
}

// pitch is the distance between two lines of st.
func pitch(st style) int {
	asc, desc := lineHeight(st)
	return asc + desc + 4
}

func measure(st style, s string) int {
	return font.MeasureString(face(st.px, st.bold), s).Ceil()
}

// draw draws s with its top-left corner at (x, top) and records it.
func (c *canvas) draw(key, s string, st style, x, top int) image.Rectangle {
	f := face(st.px, st.bold)
	asc, desc := lineHeight(st)
	d := font.Drawer{Dst: c.img, Src: image.NewUniform(st.col), Face: f, Dot: fixed.P(x, top+asc)}
	w := d.MeasureString(s).Ceil()
	d.DrawString(s)
	r := image.Rect(x, top, x+w, top+asc+desc)
	c.texts = append(c.texts, DrawnText{Key: key, Text: s, PX: st.px, Rect: r, Color: st.col})
	return r
}

// line draws s on one line within [x, x+width), shortened with an ellipsis
// when it does not fit.
func (c *canvas) line(key, s string, st style, x, top, width int, a align) image.Rectangle {
	s = fit(st, s, width)
	w := measure(st, s)
	switch a {
	case alignCenter:
		x += (width - w) / 2
	case alignRight:
		x += width - w
	}
	return c.draw(key, s, st, x, top)
}

// paragraph draws s wrapped within width and returns the bottom of its
// last line.
func (c *canvas) paragraph(key, s string, st style, x, top, width int, a align) int {
	for _, l := range wrap(st, s, width) {
		c.line(key, l, st, x, top, width, a)
		top += pitch(st)
	}
	return top
}

// fill paints r with col.
func (c *canvas) fill(r image.Rectangle, col color.Color) {
	draw.Draw(c.img, r, image.NewUniform(col), image.Point{}, draw.Src)
}

// focusFrom marks the texts drawn since index from as focused.
func (c *canvas) focusFrom(from int) {
	for i := from; i < len(c.texts); i++ {
		c.texts[i].Focused = true
	}
}

// fit shortens s with an ellipsis until it fits within width.
func fit(st style, s string, width int) string {
	if measure(st, s) <= width {
		return s
	}
	r := []rune(s)
	for len(r) > 0 {
		r = r[:len(r)-1]
		cut := strings.TrimRight(string(r), " ") + "…"
		if measure(st, cut) <= width {
			return cut
		}
	}
	return "…"
}

// wrap splits s into lines that fit within width, on spaces; a word longer
// than a line is cut between runes.
func wrap(st style, s string, width int) []string {
	var lines []string
	cur := ""
	for _, word := range strings.Fields(s) {
		next := word
		if cur != "" {
			next = cur + " " + word
		}
		if measure(st, next) <= width {
			cur = next
			continue
		}
		if cur != "" {
			lines = append(lines, cur)
		}
		cur = ""
		for measure(st, word) > width {
			r := []rune(word)
			n := len(r) - 1
			for n > 1 && measure(st, string(r[:n])) > width {
				n--
			}
			lines = append(lines, string(r[:n]))
			word = string(r[n:])
		}
		cur = word
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}
