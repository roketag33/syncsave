package console

import (
	"fmt"
	"image"
	"time"

	"rsc.io/qr"

	"github.com/roketag33/syncsave/internal/protocol"
)

// The renderings of the screens of story 6.3 (ECR-44, ECR-46, ECR-27).

// takeKey is the help of A on a version: a hold, or one press when the
// player chose the simple press (E06-REQ-58).
func takeKey(m Model) string {
	if m.SimplePress {
		return "console.help.take"
	}
	return "console.help.hold_take"
}

// gauge draws the gauge of hold-to-confirm above the help bar whose top is
// bottom, while A is held.
func (c *canvas) gauge(bottom int, hold time.Duration) {
	if hold <= 0 {
		return
	}
	g := bottom - 14
	c.fill(image.Rect(margin, g, Width-margin, g+8), colTrack)
	w := int(int64(contentWidth) * int64(min(hold, HoldConfirm)) / int64(HoldConfirm))
	c.fill(image.Rect(margin, g, margin+w, g+8), colAccent)
}

// game is ECR-44 (E06-REQ-54): the Versions of a game in the order of the
// Daemon, each with its origin, its session, when the Service received it
// and whether it is the current one; holding A restores the focused one
// (E06-REQ-55). Nothing ranks nor recommends a Version (INV-5).
func (c *canvas) game(m Model) {
	v := m.Game
	if v == nil {
		v = &GameView{}
	}
	c.line("", v.Name, titleStyle, margin, margin, contentWidth, alignLeft)
	y := margin + pitch(titleStyle) + 4
	var bottom int
	if len(v.Versions) > 0 {
		bottom = c.help(c.item(takeKey(m), ActionConfirm), c.item("console.help.back", ActionBack))
	} else {
		bottom = c.help(c.item("console.help.back", ActionBack))
	}
	detail := style{px: bodyPX, col: colInk2}
	if m.Err != "" {
		y = c.paragraph(m.Err, c.t(m.Err), style{px: bodyPX, col: colError}, margin, y, contentWidth, alignLeft) + 8
	}
	if v.Info != "" {
		y = c.paragraph(v.Info, c.t(v.Info), detail, margin, y, contentWidth, alignLeft) + 8
	}
	row := pitch(bodyStyle)
	end := min(len(v.Versions), max(m.Scroll, 0)+VisibleVersions)
	for i := max(m.Scroll, 0); i < end; i++ {
		h := v.Versions[i]
		focused := m.Focus == i
		top := y
		if focused {
			c.fill(image.Rect(margin, top-2, Width-margin, top+2*row+2), colAccentDim)
			c.fill(image.Rect(margin, top-2, margin+focusBarW, top+2*row+2), colAccent)
		}
		from := len(c.texts)
		label := style{px: bodyPX, bold: true, col: colInk}
		x := margin + indent
		// First line: the origin, and the session on the right.
		skey, stext := "desktop.card.session_unknown", c.t("desktop.card.session_unknown")
		if h.SessionMS != nil {
			skey, stext = "conflict.session", c.t("conflict.session", "duration", formatSession(*h.SessionMS))
		}
		sr := c.line(skey, stext, detail, x, top, Width-margin-x, alignRight)
		okey, otext := "conflict.this_device", c.t("conflict.this_device")
		if !h.ThisDevice {
			name := h.Device
			if name == "" {
				name = c.t("desktop.card.other_device")
			}
			okey, otext = "conflict.from_device", c.t("conflict.from_device", "device", name)
		}
		c.line(okey, otext, label, x, top, sr.Min.X-16-x, alignLeft)
		// Second line: when the Service received it, and the current one.
		right := Width - margin
		if h.Head {
			cr := c.line("desktop.history.current", c.t("desktop.history.current"), style{px: bodyPX, col: colOK}, x, top+row, Width-margin-x, alignRight)
			right = cr.Min.X - 16
		}
		if h.ReceivedAt != "" {
			c.line("console.history.sent", c.t("console.history.sent", "date", h.ReceivedAt), detail, x, top+row, right-x, alignLeft)
		} else {
			c.line("console.conflict.not_sent", c.t("console.conflict.not_sent"), detail, x, top+row, right-x, alignLeft)
		}
		if focused {
			c.focusFrom(from)
		}
		y += 2*row + 8
	}
	c.gauge(bottom, m.Hold)
}

// settingText is the text of an entry of ECR-46.
func (c *canvas) settingText(m Model, s setting) (string, string) {
	switch s {
	case settingLanguage:
		return "console.settings.language", c.t("console.settings.language", "value", c.t("language."+m.Lang))
	case settingLayout:
		layout := "console.settings.layout_nintendo"
		if m.Layout == LayoutXbox {
			layout = "console.settings.layout_xbox"
		}
		return "console.settings.layout", c.t("console.settings.layout", "value", c.t(layout))
	case settingSimplePress:
		value := "console.settings.off"
		if m.SimplePress {
			value = "console.settings.on"
		}
		return "console.settings.simple_press", c.t("console.settings.simple_press", "value", c.t(value))
	case settingAccount:
		return "console.settings.account", c.t("console.settings.account")
	case settingHelp:
		return "console.settings.help", c.t("console.settings.help")
	case settingLicence:
		return "console.settings.licence", c.t("console.settings.licence")
	}
	return "console.settings.unpair", c.t("console.settings.unpair")
}

// settingsHelp is the help of A on the focused entry of ECR-46.
func settingsHelp(m Model) string {
	switch m.focusedSetting() {
	case settingLanguage, settingLayout, settingSimplePress:
		return "console.help.change"
	case settingUnpair:
		if m.SimplePress {
			return "console.help.unpair"
		}
		return "console.help.hold_unpair"
	}
	return "console.help.confirm"
}

// settings is ECR-46: the language (E06-REQ-56), the layout (E06-REQ-57),
// the simple press (E06-REQ-58), the account space (E06-REQ-61), the help
// on the save state (E06-REQ-62), the licence while it suspends the
// upload, the unpairing (E06-REQ-59), then the version of the catalogue
// (E06-REQ-60) and the days of trial left (E06-REQ-66).
func (c *canvas) settings(m Model) {
	y := c.title("console.settings.title")
	bottom := c.help(c.item(settingsHelp(m), ActionConfirm), c.item("console.help.back", ActionBack))
	row := pitch(bodyStyle)
	for i, s := range m.settingEntries() {
		key, text := c.settingText(m, s)
		top := y
		c.row(m.Focus == i, top, row, func(st style) {
			c.line(key, text, st, margin+indent, top, contentWidth-indent, alignLeft)
		})
		y += row
	}
	y += 8
	detail := style{px: bodyPX, col: colInk2}
	if m.Err != "" {
		// A notice of the moment takes the place of the information lines,
		// so that both never crowd the help bar.
		c.paragraph(m.Err, c.t(m.Err), style{px: bodyPX, col: colError}, margin, y, contentWidth, alignLeft)
	} else {
		c.line("console.settings.catalog", c.t("console.settings.catalog", "version", fmt.Sprint(m.CatalogVersion)), detail, margin, y, contentWidth, alignLeft)
		y += row
		if m.TrialDaysLeft != nil && *m.TrialDaysLeft > 0 && m.LicenceCause == "" {
			key := "console.settings.trial_other"
			if *m.TrialDaysLeft == 1 {
				key = "console.settings.trial_one"
			}
			c.line(key, c.t(key, "n", fmt.Sprint(*m.TrialDaysLeft)), detail, margin, y, contentWidth, alignLeft)
		}
	}
	c.gauge(bottom, m.Hold)
}

// qrBeside draws the QR code of url on the right of the content, from top,
// and returns the width left for the text on its left and the bottom of the
// code; without url or a code that cannot be built, the whole width.
func (c *canvas) qrBeside(url string, top int) (int, int) {
	if url == "" {
		return contentWidth, top
	}
	code, err := qr.Encode(url, qr.M)
	if err != nil {
		return contentWidth, top
	}
	module := qrModuleFor(code.Size)
	side := (code.Size + 8) * module
	r := c.drawQR(code, Width-margin-side, top, module)
	return contentWidth - side - 24, r.Max.Y
}

// accountQR shows the single-use access link to the web account space as a
// QR code (E06-REQ-61), and what it is for; without the Service, why it
// cannot.
func (c *canvas) accountQR(m Model) {
	y := c.title("console.account.title")
	c.help(c.item("console.help.back", ActionBack))
	if m.QRURL == "" {
		if m.Err != "" {
			c.paragraph(m.Err, c.t(m.Err), style{px: bodyPX, col: colError}, margin, y, contentWidth, alignLeft)
		}
		return
	}
	textW, _ := c.qrBeside(m.QRURL, y)
	c.paragraph("console.account.body", c.t("console.account.body"), bodyStyle, margin, y, textW, alignLeft)
}

// saveStateHelp explains where to turn off the automatic save state of the
// emulator, without changing it (E06-REQ-62).
func (c *canvas) saveStateHelp() {
	y := c.title("console.savestate.title")
	c.help(c.item("console.help.back", ActionBack))
	y = c.paragraph("console.savestate.why", c.t("console.savestate.why"), bodyStyle, margin, y, contentWidth, alignLeft) + 12
	c.paragraph("console.savestate.where", c.t("console.savestate.where"), style{px: bodyPX, col: colInk2}, margin, y, contentWidth, alignLeft)
}

// unpairScreen asks to confirm the unpairing by a hold of A (CONF-6): the
// console leaves the account, its saves stay in its folders, and the
// versions not sent yet wait for the same account.
func (c *canvas) unpairScreen(m Model) {
	y := c.title("console.unpair.title")
	key := "console.help.hold_unpair"
	if m.SimplePress {
		key = "console.help.unpair"
	}
	bottom := c.help(c.item(key, ActionConfirm), c.item("console.help.back", ActionBack))
	y = c.paragraph("console.unpair.body", c.t("console.unpair.body"), bodyStyle, margin, y, contentWidth, alignLeft) + 12
	if m.QueueLength > 0 {
		pk := "console.unpair.pending_other"
		if m.QueueLength == 1 {
			pk = "console.unpair.pending_one"
		}
		y = c.paragraph(pk, c.t(pk, "n", fmt.Sprint(m.QueueLength)), style{px: bodyPX, col: colAttention}, margin, y, contentWidth, alignLeft) + 12
	}
	c.errLine(m.Err, y)
	c.gauge(bottom, m.Hold)
}

// licenceKey is the text of ECR-27 for a licence cause: licence.paused for
// the end of the trial, its own text for a refund, a token that expired
// offline or a licence without a seat, a general one otherwise.
func licenceKey(cause string) string {
	switch cause {
	case protocol.CodeLicenceTrialEnded:
		return "licence.paused"
	case protocol.CodeLicenceRefunded:
		return "console.licence.refunded"
	case protocol.CodeLicenceExpired:
		return "console.licence.reconnect"
	case protocol.CodeLicenceDeviceLimit:
		return "console.licence.device_limit"
	}
	return "console.licence.generic"
}

// buyRemedies reports whether buying the licence is the remedy for cause:
// not for a paid token that expired offline (reconnecting is) nor for a
// licence without a seat for this console.
func buyRemedies(cause string) bool {
	return cause != protocol.CodeLicenceExpired && cause != protocol.CodeLicenceDeviceLimit
}

// licence is the console variant of ECR-27 (E06-REQ-63): the cause, a QR
// code of the purchase page and its address, and "Get my saves"
// (E06-REQ-64). The licence is neither bought nor typed here (OQ-3).
func (c *canvas) licence(m Model) {
	y := c.title("console.licence.title")
	c.helpFlow(c.item("console.help.recover", ActionConfirm), c.item("console.help.back", ActionBack))
	buy := buyRemedies(m.LicenceCause)
	qrURL := m.QRURL
	if !buy {
		qrURL = ""
	}
	textW, qrBottom := c.qrBeside(qrURL, y)
	key := licenceKey(m.LicenceCause)
	textBottom := c.paragraph(key, c.t(key), bodyStyle, margin, y, textW, alignLeft)
	y = max(textBottom, qrBottom) + 12
	if buy && m.BuyURL != "" {
		y = c.paragraph("console.licence.buy", c.t("console.licence.buy", "url", displayURL(m.BuyURL)),
			style{px: bodyPX, col: colInk2}, margin, y, contentWidth, alignLeft)
	}
	c.errLine(m.Err, y+8)
}

// notice shows the outcome of a restoration or of "Get my saves".
func (c *canvas) notice(m Model) {
	bottom := c.help(c.item("console.help.continue", ActionConfirm))
	n := m.Notice
	if n == nil {
		return
	}
	st := style{px: bodyPX, bold: true, col: colOK}
	if n.Failed {
		st.col = colError
	}
	room := bottom
	if n.Detail != "" {
		room = bottom - 3*pitch(bodyStyle)
	}
	y := c.centered(n.Key, c.t(n.Key, n.Args...), st, margin, room)
	if n.Detail != "" {
		c.paragraph(n.Detail, c.t(n.Detail), style{px: bodyPX, col: colInk2}, margin, y+8, contentWidth, alignCenter)
	}
}
