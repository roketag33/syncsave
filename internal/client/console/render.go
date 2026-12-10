package console

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"sync"
	"time"

	"rsc.io/qr"

	"github.com/roketag33/syncsave/i18n"
)

// Width and Height are the size of every frame: the screen of the muOS
// handhelds.
const Width, Height = 640, 480

// Layout tokens of DESIGN.md (handheld): margins, sizes in pixels. No text
// is smaller than 20 px (E06-REQ-28).
const (
	margin       = 24
	contentWidth = Width - 2*margin
	bodyPX       = 24
	titlePX      = 30
	codePX       = 56
	helpPX       = 22
	indent       = 16
	focusBarW    = 4
	// VisibleGames is the number of game lines of the home screen.
	VisibleGames = 6
)

// Colours of DESIGN.md.
var (
	colBackground = color.RGBA{0x00, 0x00, 0x00, 0xFF} // surface-sunken
	colInk        = color.RGBA{0xEC, 0xEE, 0xF2, 0xFF} // ink-primary
	colInk2       = color.RGBA{0xA9, 0xB0, 0xBC, 0xFF} // ink-secondary
	colAccent     = color.RGBA{0x8A, 0xB4, 0xFF, 0xFF} // accent
	colOK         = color.RGBA{0x4F, 0xC9, 0x8B, 0xFF} // status-ok
	colAttention  = color.RGBA{0xF2, 0xB8, 0x4B, 0xFF} // status-attention
	colError      = color.RGBA{0xFF, 0x7A, 0x7A, 0xFF} // status-error
	colRule       = color.RGBA{0x3A, 0x3F, 0x48, 0xFF}
)

var (
	bodyStyle  = style{px: bodyPX, col: colInk}
	titleStyle = style{px: titlePX, bold: true, col: colInk}
	helpStyle  = style{px: helpPX, col: colInk}
)

// DrawnText is a text drawn on a frame: its i18n key ("" for data such as a
// game name or the pairing code), the text, its size in pixels and its box.
// Focused is true for the texts of the focused entry.
type DrawnText struct {
	Key     string
	Text    string
	PX      int
	Rect    image.Rectangle
	Focused bool
}

// Frame is a rendered screen: the image and what was drawn on it.
type Frame struct {
	Image *image.RGBA
	Texts []DrawnText
	// QR is the QR code drawn, nil when none; QRRect is its box, quiet zone
	// included, and QRModule the side of a module in pixels.
	QR       *qr.Code
	QRRect   image.Rectangle
	QRModule int
}

// Screen is a screen of the application.
type Screen int

// Screens.
const (
	// ScreenWelcome offers the two ways to start (ECR-40).
	ScreenWelcome Screen = iota
	// ScreenPairing shows the pairing code (ECR-40).
	ScreenPairing
	// ScreenWifi says that the Service cannot be reached.
	ScreenWifi
	// ScreenLinked says that the console joined the account.
	ScreenLinked
	// ScreenHome is the home and state screen (ECR-41).
	ScreenHome
	// ScreenGate is the launch gate (ECR-42).
	ScreenGate
	// ScreenLoading waits for the Daemon.
	ScreenLoading
)

var allScreens = []Screen{ScreenWelcome, ScreenPairing, ScreenWifi, ScreenLinked, ScreenHome, ScreenGate, ScreenLoading}

// Model is everything a screen shows.
type Model struct {
	Screen Screen
	Lang   string
	Layout string
	// Focus is the focused entry: 0 or 1 on the welcome screen; 0 for
	// "Sync now" and 1 + i for Games[i] on the home screen.
	Focus     int
	Code      string
	ExpiresIn time.Duration
	PairURL   string
	Games     []GameLine
	// Scroll is the index of the first game line shown.
	Scroll int
	// Global is the i18n key of the global state.
	Global  string
	Wifi    bool
	Syncing bool
	// Err is the i18n key of an error to show, "" when none.
	Err string
}

// GameLine is a game of the home screen and the i18n key of its state.
type GameLine struct {
	Name     string
	StateKey string
}

// helpItem is an entry of the help bar: an i18n key and the glyph of its
// button ("" when the key takes none).
type helpItem struct {
	key, glyph string
}

var renderMu sync.Mutex

// Render draws the screen of m. It is pure: the same model gives the same
// frame.
func Render(cat *i18n.Catalog, m Model) Frame {
	renderMu.Lock()
	defer renderMu.Unlock()
	c := newCanvas(cat, m.Lang, m.Layout)
	switch m.Screen {
	case ScreenWelcome:
		c.welcome(m)
	case ScreenPairing:
		c.pairing(m)
	case ScreenWifi:
		c.wifi(m)
	case ScreenLinked:
		c.linked()
	case ScreenHome:
		c.home(m)
	case ScreenGate:
		c.gate()
	default:
		c.loading(m)
	}
	return Frame{Image: c.img, Texts: c.texts, QR: c.qrCode, QRRect: c.qrRect, QRModule: c.qrModule}
}

// GateFrame is the frame of the launch gate (ECR-42).
func GateFrame(cat *i18n.Catalog, lang, layout string) Frame {
	return Render(cat, Model{Screen: ScreenGate, Lang: lang, Layout: layout})
}

func (c *canvas) item(key string, a Action) helpItem {
	return helpItem{key: key, glyph: Label(c.layout, a)}
}

func (c *canvas) scrollItem() helpItem {
	return helpItem{key: "console.help.scroll", glyph: Label(c.layout, ActionUp) + Label(c.layout, ActionDown)}
}

// help draws the help bar at the bottom of the screen (E06-REQ-30) and
// returns the bottom of the room left above it.
func (c *canvas) help(items ...helpItem) int {
	asc, desc := lineHeight(helpStyle)
	top := Height - margin - asc - desc
	rule := top - 12
	c.fill(image.Rect(margin, rule, Width-margin, rule+2), colRule)
	texts := make([]string, len(items))
	for i, it := range items {
		if it.glyph == "" {
			texts[i] = c.t(it.key)
		} else {
			texts[i] = c.t(it.key, "button", it.glyph)
		}
	}
	if len(items) == 2 {
		half := (contentWidth - 24) / 2
		c.line(items[0].key, texts[0], helpStyle, margin, top, half, alignLeft)
		c.line(items[1].key, texts[1], helpStyle, Width-margin-half, top, half, alignRight)
		return rule - 8
	}
	x := margin
	for i, s := range texts {
		r := c.line(items[i].key, s, helpStyle, x, top, Width-margin-x, alignLeft)
		x = r.Max.X + 32
	}
	return rule - 8
}

// title draws the title of a screen and returns where the content starts.
func (c *canvas) title(key string) int {
	return c.paragraph(key, c.t(key), titleStyle, margin, margin, contentWidth, alignLeft) + 12
}

// option draws a focusable entry, wrapped, and returns its bottom.
func (c *canvas) option(key, s string, focused bool, top int) int {
	st := bodyStyle
	if focused {
		st.col = colAccent
	}
	from := len(c.texts)
	bottom := c.paragraph(key, s, st, margin+indent, top, contentWidth-indent, alignLeft)
	if focused {
		c.fill(image.Rect(margin, top, margin+focusBarW, bottom-4), colAccent)
		c.focusFrom(from)
	}
	return bottom
}

// centered draws s wrapped and centred, vertically in [top, bottom).
func (c *canvas) centered(key, s string, st style, top, bottom int) int {
	lines := wrap(st, s, contentWidth)
	y := top + (bottom-top-len(lines)*pitch(st))/2
	for _, l := range lines {
		c.line(key, l, st, margin, y, contentWidth, alignCenter)
		y += pitch(st)
	}
	return y
}

func (c *canvas) errLine(key string, top int) {
	if key != "" {
		c.paragraph(key, c.t(key), style{px: bodyPX, col: colError}, margin, top, contentWidth, alignLeft)
	}
}

// welcome is ECR-40: exactly two options, joining first (E06-REQ-12,
// E06-REQ-18).
func (c *canvas) welcome(m Model) {
	y := c.title("console.welcome.title") + 8
	c.help(c.item("console.help.confirm", ActionConfirm), c.scrollItem(), c.item("console.help.quit", ActionBack))
	for i, key := range []string{"account.join", "account.start"} {
		y = c.option(key, c.t(key), m.Focus == i, y) + 12
	}
	c.errLine(m.Err, y+8)
}

// qrModuleFor picks the side of a module: about 200 px for the whole code,
// never under 4 px.
func qrModuleFor(size int) int {
	return min(6, max(4, 200/(size+8)))
}

// drawQR draws code with a quiet zone of 4 modules: dark modules black on a
// white square.
func (c *canvas) drawQR(code *qr.Code, x, y, module int) image.Rectangle {
	side := (code.Size + 8) * module
	r := image.Rect(x, y, x+side, y+side)
	c.fill(r, color.White)
	for qy := 0; qy < code.Size; qy++ {
		for qx := 0; qx < code.Size; qx++ {
			if code.Black(qx, qy) {
				px, py := x+(qx+4)*module, y+(qy+4)*module
				c.fill(image.Rect(px, py, px+module, py+module), color.Black)
			}
		}
	}
	c.qrCode, c.qrRect, c.qrModule = code, r, module
	return r
}

// displayURL is the address shown in the text, without its scheme.
func displayURL(u string) string {
	u = strings.TrimPrefix(u, "https://")
	return strings.TrimPrefix(u, "http://")
}

// formatCountdown writes d as m:ss, rounded up to the second.
func formatCountdown(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int64((d + time.Second - 1) / time.Second)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// pairing is ECR-40: the code in big type, a QR code of the pairing page
// (never holding the code, E06-REQ-14) and the countdown (E06-REQ-13).
func (c *canvas) pairing(m Model) {
	y := c.title("console.pairing.title")
	c.help(c.item("console.help.back", ActionBack), c.item("console.help.new_code", ActionNewCode))
	textW := contentWidth
	qrBottom := y
	if m.PairURL != "" {
		if code, err := qr.Encode(m.PairURL, qr.M); err == nil {
			module := qrModuleFor(code.Size)
			side := (code.Size + 8) * module
			r := c.drawQR(code, Width-margin-side, y, module)
			qrBottom = r.Max.Y
			textW = contentWidth - side - 24
		}
	}
	textBottom := c.paragraph("pairing.show", c.t("pairing.show", "url", displayURL(m.PairURL)), bodyStyle, margin, y, textW, alignLeft)
	y = max(textBottom, qrBottom) + 16
	if m.Code != "" {
		r := c.line("", m.Code, style{px: codePX, bold: true, col: colInk}, margin, y, contentWidth, alignCenter)
		y = r.Max.Y + 12
	}
	y = c.paragraph("console.pairing.expires", c.t("console.pairing.expires", "time", formatCountdown(m.ExpiresIn)),
		style{px: bodyPX, col: colInk2}, margin, y, contentWidth, alignLeft)
	c.errLine(m.Err, y+4)
}

func wifiLine(on bool) (string, color.RGBA) {
	if on {
		return "console.wifi.on", colOK
	}
	return "console.wifi.off", colAttention
}

// wifi says that the Service cannot be reached (E06-REQ-16).
func (c *canvas) wifi(m Model) {
	y := c.title("console.wifi.title")
	c.help(c.item("console.help.retry", ActionConfirm), c.item("console.help.back", ActionBack))
	y = c.paragraph("console.wifi.off_message", c.t("console.wifi.off_message"), bodyStyle, margin, y, contentWidth, alignLeft) + 16
	key, col := wifiLine(m.Wifi)
	y = c.paragraph(key, c.t(key), style{px: bodyPX, col: col}, margin, y, contentWidth, alignLeft)
	c.errLine(m.Err, y+8)
}

// linked confirms the pairing (E06-REQ-17).
func (c *canvas) linked() {
	bottom := c.help(c.item("console.help.continue", ActionConfirm))
	c.centered("console.linked", c.t("console.linked"), style{px: titlePX, bold: true, col: colOK}, margin, bottom)
}

// globalStyle is the colour of a global state.
func globalColor(key string) color.RGBA {
	switch key {
	case "console.global.ok":
		return colOK
	case "console.global.attention":
		return colAttention
	case "state.syncing":
		return colAccent
	}
	return colInk2
}

// stateColor is the colour of a game state.
func stateColor(key string) color.RGBA {
	switch key {
	case "state.ok":
		return colOK
	case "state.conflict":
		return colAttention
	case "state.failed":
		return colError
	}
	return colInk2
}

// home is ECR-41: the global state, the Wi-Fi, "Sync now" and six game
// lines (E06-REQ-19).
func (c *canvas) home(m Model) {
	y := c.title("console.home.title")
	c.help(c.item("console.help.confirm", ActionConfirm), c.scrollItem(), c.item("console.help.quit", ActionBack))
	global := m.Global
	if m.Syncing {
		global = "state.syncing"
	}
	col := globalColor(global)
	if m.Err != "" {
		global, col = m.Err, colError
	}
	if global != "" {
		c.line(global, c.t(global), style{px: bodyPX, col: col}, margin, y, contentWidth, alignLeft)
		y += pitch(bodyStyle)
	}
	wkey, wcol := wifiLine(m.Wifi)
	c.line(wkey, c.t(wkey), style{px: bodyPX, col: wcol}, margin, y, contentWidth, alignLeft)
	y += pitch(bodyStyle) + 8
	row := pitch(bodyStyle) + 2
	c.row(m.Focus == 0, y, row, func(st style) {
		c.line("console.home.sync_now", c.t("console.home.sync_now"), st, margin+indent, y, contentWidth-indent, alignLeft)
	})
	y += row + 4
	if len(m.Games) == 0 {
		c.paragraph("console.home.empty", c.t("console.home.empty"), style{px: bodyPX, col: colInk2}, margin+indent, y, contentWidth-indent, alignLeft)
		return
	}
	end := min(len(m.Games), max(m.Scroll, 0)+VisibleGames)
	for i := max(m.Scroll, 0); i < end; i++ {
		g := m.Games[i]
		top := y
		c.row(m.Focus == i+1, top, row, func(st style) {
			state := c.t(g.StateKey)
			sst := style{px: bodyPX, col: stateColor(g.StateKey)}
			sr := c.line(g.StateKey, state, sst, margin+indent, top, contentWidth-indent, alignRight)
			c.line("", g.Name, st, margin+indent, top, sr.Min.X-16-(margin+indent), alignLeft)
		})
		y += row
	}
}

// row draws a focusable line: draw paints its texts in the given style.
func (c *canvas) row(focused bool, top, height int, draw func(style)) {
	st := bodyStyle
	from := len(c.texts)
	if focused {
		st.col = colAccent
		c.fill(image.Rect(margin, top, margin+focusBarW, top+height-6), colAccent)
	}
	draw(st)
	if focused {
		c.focusFrom(from)
	}
}

// gate is ECR-42: shown when the preparation takes more than 1 s
// (E06-REQ-21).
func (c *canvas) gate() {
	bottom := c.help(helpItem{key: "console.help.wait"})
	c.centered("gate.fetching", c.t("gate.fetching"), bodyStyle, margin, bottom)
}

func (c *canvas) loading(m Model) {
	bottom := c.help(c.item("console.help.quit", ActionBack))
	y := c.centered("console.loading", c.t("console.loading"), bodyStyle, margin, bottom)
	c.errLine(m.Err, y+8)
}
