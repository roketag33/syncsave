package console

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"rsc.io/qr"

	"github.com/roketag33/syncsave/internal/protocol"
)

const testPairURL = "https://saves.example.net/pair"

// sampleModel is a model of screen s with every field it shows filled.
func sampleModel(s Screen, lang, layout string) Model {
	m := Model{Screen: s, Lang: lang, Layout: layout, Wifi: true, PairURL: testPairURL, Err: "console.error"}
	switch s {
	case ScreenPairing:
		m.Code = "K7QD-4MXP"
		m.ExpiresIn = 10 * time.Minute
		m.Err = ""
	case ScreenHome:
		m.Global = "console.global.attention"
		m.Err = ""
		m.Focus = 2
		states := []string{"state.ok", "state.to_upload", "state.to_download", "state.conflict", "state.failed",
			"state.unverified", "state.pending_offline", "state.ok", "state.ok"}
		for i, st := range states {
			name := fmt.Sprintf("Game %d", i+1)
			if i == 1 {
				name = "A game with a very very long name that cannot fit on one line of the console"
			}
			m.Games = append(m.Games, GameLine{Name: name, StateKey: st})
		}
	case ScreenWifi:
		m.Wifi = false
	case ScreenConflict:
		// Story 6.2: a version of this console not sent, and one of a PC
		// whose clock is doubtful, with the date it gave.
		m.Err = ""
		m.Conflict = &ConflictView{Game: "A game with a rather long name for the title", Options: []VersionOption{
			{VersionID: "sha256:here", ThisDevice: true, SessionMS: ptr(int64(3900000))},
			{VersionID: "sha256:pc", Device: "Desktop PC", Sent: true, SavedAt: "2026-11-12 23:02", ClockDoubtful: true},
		}}
		m.Hold = HoldConfirm / 2
	case ScreenConflictDone:
		m.Err = ""
		m.DoneDevice = "Desktop PC"
	case ScreenShutdown:
		m.Err = ""
		m.Pending = 2
	case ScreenOffline:
		m.Err = ""
	case ScreenGame:
		// Story 6.3: a history longer than the screen, the current version
		// first, a version of this console and versions of other devices.
		m.Err = ""
		m.Hold = HoldConfirm / 2
		m.Game = &GameView{Name: "A game with a rather long name for the title"}
		for i := range 5 {
			h := HistoryLine{VersionID: fmt.Sprintf("sha256:v%d", i), Device: "Desktop PC", ReceivedAt: "2026-11-12 23:02",
				SessionMS: ptr(int64(3900000)), Head: i == 0}
			if i == 1 {
				h.ThisDevice, h.ReceivedAt, h.SessionMS = true, "", nil
			}
			m.Game.Versions = append(m.Game.Versions, h)
		}
		m.Focus = 1
	case ScreenSettings:
		m.Err = ""
		m.LicenceCause = protocol.CodeLicenceTrialEnded
		m.CatalogVersion = 7
		m.TrialDaysLeft = ptr(9)
		m.Focus = 6
		m.Hold = HoldConfirm / 2
	case ScreenAccountQR:
		m.Err = ""
		m.QRURL = testServer + "/account/link/" + strings.Repeat("x", 43)
	case ScreenHelp:
		m.Err = ""
	case ScreenUnpair:
		m.QueueLength = 2
		m.Hold = HoldConfirm / 2
	case ScreenLicence:
		m.Err = ""
		m.LicenceCause = protocol.CodeLicenceTrialEnded
		m.BuyURL = testServer + "/buy"
		m.QRURL = testServer + "/buy/link/" + strings.Repeat("x", 43)
	case ScreenNotice:
		m.Err = ""
		m.Notice = &NoticeView{Key: "console.licence.export_failed", Detail: "desktop.cause.storage_error", Failed: true}
	}
	if s == ScreenHome {
		// Story 6.2: Conflicts to decide and a failure with its cause.
		m.ToDecide = 2
		m.Global = "console.global.failed"
		m.Cause = "desktop.cause.storage_error"
	}
	return m
}

// E06-REQ-27, E06-REQ-28, E06-REQ-30: every screen, in every language and
// layout, draws only known keys, no text under 20 px, everything inside
// 640 x 480, and a help bar.
func TestRenderEveryScreen(t *testing.T) {
	cat := loadCatalog(t)
	bounds := image.Rect(0, 0, Width, Height)
	for _, s := range allScreens {
		for _, lang := range []string{"en", "fr", "es"} {
			for _, layout := range []string{LayoutNintendo, LayoutXbox} {
				t.Run(fmt.Sprintf("%d/%s/%s", s, lang, layout), func(t *testing.T) {
					f := Render(cat, sampleModel(s, lang, layout))
					if f.Image == nil || f.Image.Bounds() != bounds {
						t.Fatalf("image bounds %v", f.Image.Bounds())
					}
					if len(f.Texts) == 0 {
						t.Fatal("nothing drawn")
					}
					help := 0
					for _, d := range f.Texts {
						if d.Key != "" {
							if !cat.Has(d.Key) {
								t.Errorf("unknown key %q", d.Key)
							}
							if d.Text == d.Key {
								t.Errorf("key %q drawn untranslated", d.Key)
							}
						}
						if strings.ContainsAny(d.Text, "{}") {
							t.Errorf("unresolved argument in %q", d.Text)
						}
						if d.PX < 20 {
							t.Errorf("%q drawn at %d px, under 20", d.Text, d.PX)
						}
						if d.Rect.Empty() || !d.Rect.In(bounds) {
							t.Errorf("%q drawn at %v, outside the screen", d.Text, d.Rect)
						}
						if strings.HasPrefix(d.Key, "console.help.") {
							help++
						}
					}
					if help == 0 {
						t.Error("no help bar")
					}
				})
			}
		}
	}
}

// E06-REQ-30: the help bar of the pairing screen names the new code
// button by its glyph.
func TestPairingHelpBarLabels(t *testing.T) {
	cat := loadCatalog(t)
	for layout, want := range map[string]string{LayoutNintendo: "X", LayoutXbox: "Y"} {
		for _, lang := range []string{"en", "fr", "es"} {
			f := Render(cat, sampleModel(ScreenPairing, lang, layout))
			nc := withKey(f, "console.help.new_code")
			if len(nc) != 1 || !strings.HasPrefix(nc[0].Text, want+" ") && !strings.HasPrefix(nc[0].Text, want+":") {
				t.Errorf("%s %s: new code help %+v, want the %s button", layout, lang, nc, want)
			}
			back := withKey(f, "console.help.back")
			if len(back) != 1 || !strings.HasPrefix(back[0].Text, "B") {
				t.Errorf("%s %s: back help %+v, want B", layout, lang, back)
			}
		}
	}
}

// E06-REQ-14: the QR code drawn is the code of the pairing page, and the
// page address never holds the pairing code.
// [HYPOTHÈSE: no pure Go QR decoder among the dependencies; the test
// compares with the modules of qr.Encode.]
func TestPairingQRCode(t *testing.T) {
	cat := loadCatalog(t)
	m := sampleModel(ScreenPairing, "en", LayoutNintendo)
	f := Render(cat, m)
	if f.QR == nil {
		t.Fatal("no QR code drawn")
	}
	if strings.Contains(m.PairURL, m.Code) || strings.Contains(m.PairURL, strings.ReplaceAll(m.Code, "-", "")) {
		t.Fatalf("the QR code text %q holds the pairing code", m.PairURL)
	}
	want, err := qr.Encode(testPairURL, qr.M)
	if err != nil {
		t.Fatal(err)
	}
	if f.QR.Size != want.Size {
		t.Fatalf("QR size %d, want %d", f.QR.Size, want.Size)
	}
	mod := f.QRModule
	if mod < 4 {
		t.Fatalf("module of %d px, want 4 at least", mod)
	}
	if f.QRRect.Dx() != (want.Size+8)*mod || f.QRRect.Dy() != (want.Size+8)*mod || !f.QRRect.In(f.Image.Bounds()) {
		t.Fatalf("QR box %v for %d modules of %d px", f.QRRect, want.Size, mod)
	}
	dark := func(px, py int) bool {
		c := f.Image.RGBAAt(px, py)
		return c.R < 128 && c.G < 128 && c.B < 128
	}
	for y := -4; y < want.Size+4; y++ {
		for x := -4; x < want.Size+4; x++ {
			px := f.QRRect.Min.X + (x+4)*mod + mod/2
			py := f.QRRect.Min.Y + (y+4)*mod + mod/2
			if got := dark(px, py); got != want.Black(x, y) {
				t.Fatalf("module (%d,%d): dark %v, want %v", x, y, got, want.Black(x, y))
			}
		}
	}
	for _, d := range f.Texts {
		if d.Rect.Overlaps(f.QRRect) {
			t.Errorf("%q overlaps the QR code", d.Text)
		}
	}
}

func TestNoQRWithoutPairURL(t *testing.T) {
	m := sampleModel(ScreenPairing, "en", LayoutNintendo)
	m.PairURL = ""
	if f := Render(loadCatalog(t), m); f.QR != nil {
		t.Fatal("QR code drawn without a pairing page")
	}
}

func TestGateFrame(t *testing.T) {
	cat := loadCatalog(t)
	f := GateFrame(cat, "fr", LayoutNintendo)
	got := withKey(f, "gate.fetching")
	if len(got) == 0 || got[0].Text != "Récupération de votre sauvegarde…" || got[0].PX < 20 {
		t.Fatalf("gate text %+v", got)
	}
}

func TestFormatCountdown(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{10 * time.Minute, "10:00"},
		{599 * time.Second, "9:59"},
		{599*time.Second + time.Millisecond, "10:00"},
		{61 * time.Second, "1:01"},
		{500 * time.Millisecond, "0:01"},
		{0, "0:00"},
		{-time.Second, "0:00"},
	}
	for _, tt := range tests {
		if got := formatCountdown(tt.d); got != tt.want {
			t.Errorf("formatCountdown(%v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestWrapFits(t *testing.T) {
	long := "Activez le Wi-Fi dans les réglages de votre console, puis revenez ici. " + strings.Repeat("x", 120)
	for _, l := range wrap(bodyStyle, long, contentWidth) {
		if w := measure(bodyStyle, l); w > contentWidth {
			t.Errorf("line %q is %d px wide, over %d", l, w, contentWidth)
		}
	}
	if got := fit(bodyStyle, strings.Repeat("y", 200), 100); measure(bodyStyle, got) > 100 || !strings.HasSuffix(got, "…") {
		t.Errorf("fit = %q", got)
	}
}
