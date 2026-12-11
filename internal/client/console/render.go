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
	"github.com/roketag33/syncsave/internal/protocol"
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
	// Color is the colour of the text (story 6.2: the two versions of a
	// Conflict are drawn alike, E06-REQ-44).
	Color color.RGBA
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
	// ScreenConflict shows the two versions of a Conflict (ECR-43, story
	// 6.2).
	ScreenConflict
	// ScreenConflictDone confirms the version taken (CONF-8).
	ScreenConflictDone
	// ScreenOffline is the launch gate without the Service (ECR-42,
	// E06-REQ-32): the game starts after 3 s unless B cancels it.
	ScreenOffline
	// ScreenShutdown is the message of the shutdown hook (ECR-45).
	ScreenShutdown
	// ScreenGame is the detail of a game and its history (ECR-44, story
	// 6.3).
	ScreenGame
	// ScreenSettings is the settings screen (ECR-46).
	ScreenSettings
	// ScreenAccountQR shows the QR code of the web account space.
	ScreenAccountQR
	// ScreenHelp explains where to turn off the automatic save state.
	ScreenHelp
	// ScreenUnpair asks to confirm the unpairing by a hold.
	ScreenUnpair
	// ScreenLicence is the console variant of ECR-27.
	ScreenLicence
	// ScreenNotice shows the outcome of a restoration or of "Get my
	// saves".
	ScreenNotice
)

var allScreens = []Screen{ScreenWelcome, ScreenPairing, ScreenWifi, ScreenLinked, ScreenHome, ScreenGate, ScreenLoading,
	ScreenConflict, ScreenConflictDone, ScreenOffline, ScreenShutdown,
	ScreenGame, ScreenSettings, ScreenAccountQR, ScreenHelp, ScreenUnpair, ScreenLicence, ScreenNotice}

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

	// Fields of story 6.2.

	// ToDecide counts the open Conflicts: the home screen then shows "To
	// decide ({n})" first (E06-REQ-49), at Focus 0, and "Sync now" and
	// the games move down by one.
	ToDecide int
	// Cause is the i18n key of the cause of a failure, shown under the
	// global state "Failed" (E06-REQ-51); "" when none.
	Cause string
	// Conflict is the Conflict shown by ScreenConflict; Focus is the
	// focused version. Hold is how long the confirm button has been held,
	// 0 when it is not (the gauge of hold-to-confirm).
	Conflict *ConflictView
	Hold     time.Duration
	// DoneDevice names the device whose version was taken, for
	// ScreenConflictDone; DoneHere is true when it is this device.
	DoneDevice string
	DoneHere   bool
	// Pending counts the Versions the shutdown hook sends; ShutdownOffline
	// is true when it cannot send them (ECR-45).
	Pending         int
	ShutdownOffline bool

	// Fields of story 6.3.

	// SimplePress is true when one press of A chooses or restores
	// (E06-REQ-58): the help bars then say so.
	SimplePress bool
	// Game is the game of ScreenGame (ECR-44); Focus is the focused
	// Version and Scroll the first one shown.
	Game *GameView
	// LicenceCause is the licence code that suspends the upload, "" when
	// none (E06-REQ-63, E06-REQ-65).
	LicenceCause string
	// CatalogVersion is the version of the catalogue of the Daemon
	// (E06-REQ-60); TrialDaysLeft the days of trial left counted by the
	// Service, nil outside a trial (E06-REQ-66); QueueLength the Versions
	// waiting to be sent, named on the unpairing screen.
	CatalogVersion int
	TrialDaysLeft  *int
	QueueLength    int
	// QRURL is the address of the QR code of ScreenAccountQR or
	// ScreenLicence, "" for none; BuyURL the purchase page ECR-27 names.
	QRURL  string
	BuyURL string
	// Notice is the message of ScreenNotice.
	Notice *NoticeView
}

// GameView is a game as ECR-44 shows it: its name and its Versions in the
// order of the Daemon, or Info, the i18n key of why none shows.
type GameView struct {
	Name     string
	Versions []HistoryLine
	Info     string
}

// HistoryLine is a Version of the history: where it comes from, how long
// its session lasted, when the Service received it (by the Service clock),
// and whether it is the current version.
type HistoryLine struct {
	VersionID  string
	ThisDevice bool
	Device     string
	SessionMS  *int64
	ReceivedAt string
	Head       bool
}

// NoticeView is a notice: an i18n key and its arguments, an optional
// detail key under it; Failed draws it as an error.
type NoticeView struct {
	Key    string
	Args   []string
	Detail string
	Failed bool
}

// ConflictView is a Conflict as ECR-43 shows it: the name of the game and
// its versions, never ranked nor recommended (INV-5, CONF-2). Offline is
// true when no version can be chosen until the Service is reachable.
type ConflictView struct {
	Game    string
	Options []VersionOption
	Offline bool
}

// VersionOption is a version of a Conflict: where it comes from, how long
// its session lasted, whether the Service received it, and the date its
// device gave, as information only (CONF-3), with a warning when that
// device's clock is doubtful (CONF-4).
type VersionOption struct {
	VersionID     string
	ThisDevice    bool
	Device        string
	SessionMS     *int64
	Sent          bool
	SavedAt       string
	ClockDoubtful bool
}

// firstGame is the focus of the first game line of the home screen.
func (m Model) firstGame() int {
	if m.ToDecide > 0 {
		return 2
	}
	return 1
}

// syncFocus is the focus of "Sync now".
func (m Model) syncFocus() int { return m.firstGame() - 1 }

// visibleGames is the number of game lines the home screen has room for.
func (m Model) visibleGames() int { return VisibleGames }

// GameLine is a game of the home screen and the i18n key of its state.
type GameLine struct {
	Name     string
	StateKey string
	// Key and Adapter name the Save of the game and an emulator of this
	// device that holds it, for its history (story 6.3, ECR-44); Key is
	// nil when the Daemon gives none (a game to confirm).
	Key     *protocol.SaveKey
	Adapter string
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
	case ScreenConflict:
		c.conflict(m)
	case ScreenConflictDone:
		c.conflictDone(m)
	case ScreenOffline:
		c.offline()
	case ScreenShutdown:
		c.shutdown(m)
	case ScreenGame:
		c.game(m)
	case ScreenSettings:
		c.settings(m)
	case ScreenAccountQR:
		c.accountQR(m)
	case ScreenHelp:
		c.saveStateHelp()
	case ScreenUnpair:
		c.unpairScreen(m)
	case ScreenLicence:
		c.licence(m)
	case ScreenNotice:
		c.notice(m)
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
	return c.helpBar(len(items) == 2, items)
}

// helpFlow draws the help bar with its items one after the other from the
// left, even when there are two: for a long item that half of the bar
// would cut (story 6.3).
func (c *canvas) helpFlow(items ...helpItem) int {
	return c.helpBar(false, items)
}

// helpBar draws the help bar: two items split on each half when split,
// else every item one after the other from the left.
func (c *canvas) helpBar(split bool, items []helpItem) int {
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
	if split {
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
	case "console.global.attention", "console.global.paused":
		return colAttention
	case "console.global.failed":
		return colError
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
	// Story 6.3: the top button opens the settings (ECR-46).
	c.help(c.item("console.help.confirm", ActionConfirm), c.item("console.help.settings", ActionOther), c.item("console.help.quit", ActionBack))
	global := m.Global
	if m.Syncing {
		global = "state.syncing"
	}
	col := globalColor(global)
	if m.Err != "" {
		global, col = m.Err, colError
	}
	// ECR-41 keeps six games in every case: the global state and the Wi-Fi
	// share a line, and the rows are tight.
	wkey, wcol := wifiLine(m.Wifi)
	wr := c.line(wkey, c.t(wkey), style{px: bodyPX, col: wcol}, margin, y, contentWidth, alignRight)
	if global != "" {
		c.line(global, c.t(global), style{px: bodyPX, col: col}, margin, y, wr.Min.X-16-margin, alignLeft)
	}
	y += pitch(bodyStyle)
	// E06-REQ-51: the cause of the failure stays under "Failed" until a
	// synchronisation succeeds.
	if m.Cause != "" && m.Err == "" {
		c.line(m.Cause, c.t(m.Cause), style{px: bodyPX, col: colInk2}, margin, y, contentWidth, alignLeft)
		y += pitch(bodyStyle)
	}
	row := pitch(bodyStyle)
	// E06-REQ-49: the Conflicts to decide come first, as one entry.
	if m.ToDecide > 0 {
		top := y
		c.row(m.Focus == 0, top, row, func(st style) {
			st.col = colAttention
			if m.Focus == 0 {
				st.col = colAccent
			}
			c.line("console.home.to_decide", c.t("console.home.to_decide", "n", fmt.Sprint(m.ToDecide)), st, margin+indent, top, contentWidth-indent, alignLeft)
		})
		y += row
	}
	top := y
	c.row(m.Focus == m.syncFocus(), top, row, func(st style) {
		c.line("console.home.sync_now", c.t("console.home.sync_now"), st, margin+indent, top, contentWidth-indent, alignLeft)
	})
	y += row
	if len(m.Games) == 0 {
		c.paragraph("console.home.empty", c.t("console.home.empty"), style{px: bodyPX, col: colInk2}, margin+indent, y, contentWidth-indent, alignLeft)
		return
	}
	end := min(len(m.Games), max(m.Scroll, 0)+m.visibleGames())
	for i := max(m.Scroll, 0); i < end; i++ {
		g := m.Games[i]
		top := y
		c.row(m.Focus == i+m.firstGame(), top, row, func(st style) {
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

// Colours of DESIGN.md for ECR-43: the background of the focused version
// (accent-dim) and the track of the hold gauge (border-subtle).
var (
	colAccentDim = color.RGBA{0x22, 0x32, 0x4F, 0xFF}
	colTrack     = color.RGBA{0x2C, 0x31, 0x3A, 0xFF}
)

// HoldConfirm is how long the confirm button must be held to choose a
// version (CONF-6, DESIGN.md hold-to-confirm). [HYPOTHÈSE : 800 ms]
const HoldConfirm = 800 * time.Millisecond

// formatSession writes the length of a session, measured on a monotonic
// clock: "1 h 05", "45 min", "< 1 min".
func formatSession(ms int64) string {
	m := ms / 60000
	switch {
	case m < 1:
		return "< 1 min"
	case m < 60:
		return fmt.Sprintf("%d min", m)
	}
	return fmt.Sprintf("%d h %02d", m/60, m%60)
}

// conflict is ECR-43: one column, the two versions stacked with the same
// sizes and colours, without badge nor preselection (E06-REQ-44, CONF-2);
// the focus shows by a bar and a background only. Each version names its
// origin, its session and whether it was sent; the date of its device is
// information only, with the warning of CONF-4 next to it (E06-REQ-48).
// conflict.reassure is always shown (E06-REQ-47). Holding A fills the
// gauge (E06-REQ-45); B decides later (E06-REQ-46).
func (c *canvas) conflict(m Model) {
	v := m.Conflict
	if v == nil {
		v = &ConflictView{}
	}
	// Followup review of story 6.2: the room of 480 px is tight. The title
	// keeps one line (a long name of game ends with an ellipsis), and the
	// notice of the moment (a refused choice, or no choice offline) takes
	// the place of "Both are safe." under it, which it repeats: a notice of
	// three lines then still leaves conflict.reassure and the gauge above
	// the help bar.
	c.line("conflict.title", c.t("conflict.title", "game", v.Game), titleStyle, margin, margin, contentWidth, alignLeft)
	y := margin + pitch(titleStyle) + 4
	var bottom int
	if v.Offline {
		bottom = c.help(c.item("console.help.later", ActionBack))
	} else {
		bottom = c.help(c.item(takeKey(m), ActionConfirm), c.item("console.help.later", ActionBack))
	}
	label := style{px: bodyPX, bold: true, col: colInk}
	detail := style{px: bodyPX, col: colInk2}
	warn := style{px: bodyPX, col: colAttention}
	switch {
	case m.Err != "":
		y = c.paragraph(m.Err, c.t(m.Err), style{px: bodyPX, col: colError}, margin, y, contentWidth, alignLeft) + 8
	case v.Offline:
		y = c.paragraph("desktop.conflict.offline", c.t("desktop.conflict.offline"), warn, margin, y, contentWidth, alignLeft) + 8
	default:
		y = c.paragraph("console.conflict.safe", c.t("console.conflict.safe"), detail, margin, y, contentWidth, alignLeft) + 8
	}
	for i, o := range v.Options {
		focused := m.Focus == i
		top := y
		from := len(c.texts)
		// The block is measured first, then its background is painted
		// under it: the texts are drawn once more on top.
		lines := c.versionLines(o)
		height := 0
		for range lines {
			height += pitch(bodyStyle)
		}
		if focused {
			c.fill(image.Rect(margin, top-2, Width-margin, top+height+2), colAccentDim)
			c.fill(image.Rect(margin, top-2, margin+focusBarW, top+height+2), colAccent)
		}
		for j, l := range lines {
			st := detail
			switch {
			case j == 0:
				st = label
			case l.key == "conflict.clock_warning":
				st = warn
			}
			x := margin + indent
			if j > 0 {
				x += indent
			}
			c.line(l.key, l.text, st, x, y, Width-margin-x, alignLeft)
			y += pitch(bodyStyle)
		}
		if focused {
			c.focusFrom(from)
		}
		if i < len(v.Options)-1 {
			y += 8
		}
	}
	gauge := bottom - 14
	reassureTop := gauge - 8 - len(wrap(detail, c.t("conflict.reassure"), contentWidth))*pitch(detail)
	c.paragraph("conflict.reassure", c.t("conflict.reassure"), detail, margin, max(y, reassureTop), contentWidth, alignLeft)
	if m.Hold > 0 {
		c.fill(image.Rect(margin, gauge, Width-margin, gauge+8), colTrack)
		w := int(int64(contentWidth) * int64(min(m.Hold, HoldConfirm)) / int64(HoldConfirm))
		c.fill(image.Rect(margin, gauge, margin+w, gauge+8), colAccent)
	}
}

type textLine struct{ key, text string }

// versionLines are the lines of a version: its origin, then its session
// and whether it was sent, then the date of its device and the warning of
// CONF-4 when they apply. The same facts give the same lines on both
// versions; none ranks them.
func (c *canvas) versionLines(o VersionOption) []textLine {
	var out []textLine
	if o.ThisDevice {
		out = append(out, textLine{"conflict.this_device", c.t("conflict.this_device")})
	} else {
		name := o.Device
		if name == "" {
			name = c.t("desktop.card.other_device")
		}
		out = append(out, textLine{"conflict.from_device", c.t("conflict.from_device", "device", name)})
	}
	sent := c.t("console.conflict.not_sent")
	if o.Sent {
		sent = c.t("console.conflict.sent")
	}
	if o.SessionMS != nil {
		out = append(out, textLine{"conflict.session", c.t("conflict.session", "duration", formatSession(*o.SessionMS)) + " · " + sent})
	} else {
		out = append(out, textLine{"desktop.card.session_unknown", c.t("desktop.card.session_unknown") + " · " + sent})
	}
	if o.SavedAt != "" {
		out = append(out, textLine{"console.conflict.saved", c.t("console.conflict.saved", "date", o.SavedAt)})
	}
	if o.ClockDoubtful {
		out = append(out, textLine{"conflict.clock_warning", c.t("conflict.clock_warning")})
	}
	return out
}

// conflictDone confirms the version taken; the other one stays in the
// history (CONF-8).
func (c *canvas) conflictDone(m Model) {
	bottom := c.help(c.item("console.help.continue", ActionConfirm))
	device := m.DoneDevice
	switch {
	case m.DoneHere:
		device = c.t("desktop.card.this_device_name")
	case device == "":
		device = c.t("desktop.card.other_device")
	}
	c.centered("conflict.done", c.t("conflict.done", "device", device), style{px: bodyPX, bold: true, col: colOK}, margin, bottom)
}

// offline is the launch gate without the Service (E06-REQ-32): the game
// starts with the save of this device after 3 s unless B cancels the
// launch (E06-REQ-33).
func (c *canvas) offline() {
	bottom := c.help(c.item("console.help.cancel_launch", ActionBack))
	c.centered("gate.offline", c.t("gate.offline"), bodyStyle, margin, bottom)
}

// shutdown is the message of the shutdown hook (ECR-45, E06-REQ-35,
// E06-REQ-37): the Versions being sent, or the queue left for the next
// start with Wi-Fi.
func (c *canvas) shutdown(m Model) {
	bottom := c.help(helpItem{key: "console.help.wait"})
	if m.ShutdownOffline {
		c.centered("console.shutdown.offline", c.t("console.shutdown.offline"), bodyStyle, margin, bottom)
		return
	}
	key := "console.shutdown.sending_other"
	if m.Pending == 1 {
		key = "console.shutdown.sending_one"
	}
	c.centered(key, c.t(key, "n", fmt.Sprint(m.Pending)), bodyStyle, margin, bottom)
}
