package console

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"rsc.io/qr"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Story 6.3: the history and the restoration (ECR-44), the settings
// (ECR-46), the unpairing and the console variant of ECR-27.

var menuKey = protocol.SaveKey{System: "gba", TitleID: "REF1", FormatFamily: "sram", Slot: "0"}

// historyOf is a history of n Versions in the order of the Daemon: the
// first is the current one, the second one of this console.
func historyOf(n int) daemon.HistoryResult {
	h := daemon.HistoryResult{Key: menuKey}
	for i := range n {
		e := daemon.HistoryEntry{Head: i == 0}
		e.VersionID = fmt.Sprintf("sha256:v%d", i)
		e.DeviceName = "Desktop PC"
		e.ReceivedAt = ptr(time.Date(2026, 11, 12, 23, 2, 0, 0, time.UTC).Add(-time.Duration(i) * time.Hour))
		if i == 1 {
			e.ThisDevice, e.DeviceName = true, ""
		}
		h.Versions = append(h.Versions, e)
	}
	return h
}

// menuAPI is a linked console with one game, held by the emulator "a".
func menuAPI() *fakeAPI {
	return &fakeAPI{
		status: daemon.StatusResult{Enrolled: true, Saves: []daemon.StatusSave{{
			Key:      menuKey,
			Bindings: []daemon.StatusBinding{{Adapter: "a", DisplayName: "RetroArch mGBA", State: daemon.StateUpToDate}},
		}}},
		games:   daemon.GamesResult{Games: []daemon.GameResult{{System: "gba", Ref: "REF1", Name: "Game 1", Key: &menuKey}}},
		history: historyOf(12),
	}
}

func newMenuApp(t *testing.T, api *fakeAPI, cfg Config) (*App, *fakeClock) {
	t.Helper()
	clk := &fakeClock{}
	if cfg.Server == "" {
		cfg.Server = testServer
	}
	if cfg.ButtonLayout == "" {
		cfg.ButtonLayout = LayoutNintendo
	}
	if cfg.Lang == "" {
		cfg.Lang = "en"
	}
	if cfg.BuyURL == "" {
		cfg.BuyURL = cfg.Server + "/buy"
	}
	return NewApp(api, loadCatalog(t), cfg, clk, func() bool { return true }), clk
}

// openFirstGame starts app and opens the history of its first game.
func openFirstGame(t *testing.T, app *App) Model {
	t.Helper()
	ctx := context.Background()
	m := app.Start(ctx)
	for m.Focus < m.firstGame() {
		m = app.Press(ctx, ButtonDown)
	}
	m = app.Press(ctx, confirmButton(app.cfg.ButtonLayout))
	if m.Screen != ScreenGame || m.Game == nil {
		t.Fatalf("screen %v game %+v, want ECR-44", m.Screen, m.Game)
	}
	return m
}

func texts(f Frame) string {
	var out []string
	for _, d := range f.Texts {
		out = append(out, d.Text)
	}
	return strings.Join(out, " | ")
}

// E06-REQ-54, INV-5, INV-16: the history keeps the order of the Daemon,
// marks the current version only, and scrolls to every Version.
func TestHistoryKeepsTheOrderOfTheDaemon(t *testing.T) {
	api := menuAPI()
	app, _ := newMenuApp(t, api, Config{})
	m := openFirstGame(t, app)
	if !slices.Equal(api.historyReqs, []string{"a REF1"}) {
		t.Fatalf("history asked for %v", api.historyReqs)
	}
	if len(m.Game.Versions) != 12 || m.Game.Name != "Game 1" {
		t.Fatalf("game %+v", m.Game)
	}
	for i, v := range m.Game.Versions {
		if v.VersionID != fmt.Sprintf("sha256:v%d", i) || v.Head != (i == 0) {
			t.Fatalf("version %d: %+v", i, v)
		}
	}
	if m.Game.Versions[0].ReceivedAt != "2026-11-12 23:02" {
		t.Errorf("received at %q", m.Game.Versions[0].ReceivedAt)
	}
	f := Render(loadCatalog(t), m)
	if n := len(withKey(f, "desktop.history.current")); n != 1 {
		t.Errorf("%d current marks, want 1", n)
	}
	if len(withKey(f, "conflict.this_device")) != 1 || len(withKey(f, "conflict.from_device")) != 2 {
		t.Errorf("origins: %s", texts(f))
	}
	ctx := context.Background()
	for range 11 {
		m = app.Press(ctx, ButtonDown)
	}
	if m.Focus != 11 || m.Scroll != 11-VisibleVersions+1 {
		t.Fatalf("focus %d scroll %d", m.Focus, m.Scroll)
	}
	f = Render(loadCatalog(t), m)
	if len(withKey(f, "desktop.history.current")) != 0 || !strings.Contains(texts(f), "2026-11-12 12:02") {
		t.Errorf("last versions: %s", texts(f))
	}
	m = app.Press(ctx, ButtonSouth) // B: back home, on the game
	if m.Screen != ScreenHome || m.Focus != m.firstGame() {
		t.Fatalf("screen %v focus %d", m.Screen, m.Focus)
	}
}

// E06-REQ-55, CONF-6: A held 799 ms restores nothing, a single press
// neither, 800 ms restores the focused Version.
func TestRestoreHold799And800(t *testing.T) {
	api := menuAPI()
	api.restoreRes = daemon.RestoreResult{Key: menuKey, VersionID: "sha256:v2", Head: "sha256:v2"}
	app, clk := newMenuApp(t, api, Config{})
	openFirstGame(t, app)
	ctx := context.Background()
	app.Press(ctx, ButtonDown)
	app.Press(ctx, ButtonDown)
	app.Press(ctx, ButtonEast)
	clk.now += 799 * time.Millisecond
	if m := app.Tick(ctx); m.Hold <= 0 || m.Hold >= HoldConfirm {
		t.Fatalf("gauge %v at 799 ms", m.Hold)
	}
	app.Release(ctx, ButtonEast)
	app.Press(ctx, ButtonEast)
	app.Release(ctx, ButtonEast)
	if len(api.restored) != 0 {
		t.Fatalf("restored %v before 800 ms", api.restored)
	}
	app.Press(ctx, ButtonEast)
	clk.now += 800 * time.Millisecond
	m := app.Tick(ctx)
	if !slices.Equal(api.restored, []string{"a REF1 sha256:v2"}) {
		t.Fatalf("restored %v", api.restored)
	}
	if m.Screen != ScreenNotice || m.Notice == nil || m.Notice.Key != "desktop.restore.done" ||
		!slices.Equal(m.Notice.Args, []string{"date", "2026-11-12 21:02"}) {
		t.Fatalf("screen %v notice %+v", m.Screen, m.Notice)
	}
	if len(api.historyReqs) != 2 {
		t.Errorf("the history is not read again: %v", api.historyReqs)
	}
	app.Release(ctx, ButtonEast)
	if m = app.Press(ctx, ButtonEast); m.Screen != ScreenGame || m.Focus != 0 {
		t.Fatalf("after the notice: screen %v focus %d", m.Screen, m.Focus)
	}
}

// E06-REQ-55: the current version has nothing to restore and calls nothing.
func TestRestoreCurrentVersionCallsNothing(t *testing.T) {
	api := menuAPI()
	app, clk := newMenuApp(t, api, Config{})
	openFirstGame(t, app)
	ctx := context.Background()
	m := app.Press(ctx, ButtonEast)
	clk.now += time.Second
	m = app.Tick(ctx)
	if slices.Contains(api.calls, "Restore") || m.Err != "decky.history.nothing_to_restore" || m.Hold != 0 {
		t.Fatalf("calls %v err %q hold %v", api.calls, m.Err, m.Hold)
	}
}

// E06-REQ-55: a refused restoration keeps ECR-44 with its reason.
func TestRestoreRefusals(t *testing.T) {
	for code, want := range map[string]string{
		daemon.CodeConflictOpen:       "desktop.restore.error.conflict_open",
		daemon.CodeVersionGone:        "desktop.restore.error.version_gone",
		daemon.CodeServiceUnreachable: "desktop.restore.error.service_unreachable",
		"internal":                    "desktop.restore.error.generic",
	} {
		api := menuAPI()
		api.restoreErr = &daemon.OpError{Code: code}
		app, _ := newMenuApp(t, api, Config{SimplePress: true})
		openFirstGame(t, app)
		ctx := context.Background()
		app.Press(ctx, ButtonDown)
		m := app.Press(ctx, ButtonEast)
		if m.Screen != ScreenGame || m.Err != want || len(api.restored) != 1 {
			t.Errorf("%s: screen %v err %q restored %v", code, m.Screen, m.Err, api.restored)
		}
		if len(withKey(Render(loadCatalog(t), m), want)) == 0 {
			t.Errorf("%s: the reason is not drawn", code)
		}
	}
}

// E06-REQ-55, INV-3, INV-4: a restoration while the emulator runs waits
// for it to close; one that met another Version keeps both.
func TestRestoreNotices(t *testing.T) {
	api := menuAPI()
	api.restoreRes = daemon.RestoreResult{Key: menuKey, VersionID: "sha256:v1", Head: "sha256:v1",
		Sync: daemon.SyncResult{Items: []daemon.SyncItem{{Key: menuKey, Adapter: "a", Cause: daemon.CauseEmulatorRunning}}}}
	app, _ := newMenuApp(t, api, Config{SimplePress: true})
	openFirstGame(t, app)
	ctx := context.Background()
	app.Press(ctx, ButtonDown)
	m := app.Press(ctx, ButtonEast)
	if m.Notice == nil || m.Notice.Key != "desktop.restore.on_close" || !slices.Equal(m.Notice.Args, []string{"emulator", "RetroArch mGBA"}) {
		t.Fatalf("notice %+v", m.Notice)
	}
	app.Press(ctx, ButtonEast)
	api.restoreRes = daemon.RestoreResult{Key: menuKey, VersionID: "sha256:v1", Head: "sha256:other"}
	app.Press(ctx, ButtonDown)
	if m = app.Press(ctx, ButtonEast); m.Notice == nil || m.Notice.Key != "desktop.restore.kept_in_conflict" {
		t.Fatalf("notice %+v", m.Notice)
	}
}

// E06-REQ-58: with the simple press, one press restores on ECR-44 and
// chooses on ECR-43; without it, one press never does (CONF-6).
func TestSimplePressRestoresAndResolves(t *testing.T) {
	ctx := context.Background()
	api := menuAPI()
	api.restoreRes = daemon.RestoreResult{Key: menuKey, VersionID: "sha256:v1", Head: "sha256:v1"}
	app, _ := newMenuApp(t, api, Config{SimplePress: true})
	openFirstGame(t, app)
	app.Press(ctx, ButtonDown)
	if m := app.Press(ctx, ButtonEast); len(api.restored) != 1 || m.Screen != ScreenNotice {
		t.Fatalf("restored %v screen %v", api.restored, m.Screen)
	}

	gate := &fakeAPI{conflicts: daemon.ConflictsResult{Conflicts: []daemon.ConflictEntry{conflictOf("REF1")}}}
	clk := &fakeClock{}
	cfg := Config{Server: testServer, ButtonLayout: LayoutXbox, Lang: "en", SimplePress: true}
	g := NewGateApp(gate, loadCatalog(t), cfg, clk, []protocol.SaveKey{conflictKey("REF1")})
	g.Start(ctx)
	g.Press(ctx, ButtonSouth)
	if !slices.Equal(gate.resolved, []string{"sha256:here-REF1"}) {
		t.Fatalf("resolved %v", gate.resolved)
	}
}

// CONF-6: by default, a single press restores, chooses nor unpairs
// anything.
func TestSinglePressNeverActsByDefault(t *testing.T) {
	ctx := context.Background()
	api := menuAPI()
	app, _ := newMenuApp(t, api, Config{})
	openFirstGame(t, app)
	app.Press(ctx, ButtonDown)
	app.Press(ctx, ButtonEast)
	app.Release(ctx, ButtonEast)
	app.Press(ctx, ButtonSouth)
	app.Press(ctx, ButtonNorth) // settings
	for range 10 {
		app.Press(ctx, ButtonDown)
	}
	app.Press(ctx, ButtonEast)
	m := app.Release(ctx, ButtonEast)
	if m.Screen != ScreenSettings {
		t.Fatalf("screen %v after a single press on unpair", m.Screen)
	}
	for _, c := range []string{"Restore", "Resolve", "Unpair"} {
		if slices.Contains(api.calls, c) {
			t.Errorf("a single press called %s", c)
		}
	}
}

// E06-REQ-56, E06-REQ-57: the language and the layout chosen apply at
// once and are kept for the next start.
func TestSettingsPersistAcrossStarts(t *testing.T) {
	ctx := context.Background()
	store := SettingsIn(t.TempDir())
	api := menuAPI()
	app, _ := newMenuApp(t, api, Config{})
	app.SetSettings(store)
	app.Start(ctx)
	m := app.Press(ctx, ButtonNorth)
	if m.Screen != ScreenSettings || m.focusedSetting() != settingLanguage {
		t.Fatalf("screen %v focus %d", m.Screen, m.Focus)
	}
	for range 3 {
		if m = app.Press(ctx, ButtonRight); m.Lang == "es" {
			break
		}
	}
	if m.Lang != "es" || m.Err != "" {
		t.Fatalf("lang %q err %q", m.Lang, m.Err)
	}
	if len(withKey(Render(loadCatalog(t), m), "console.settings.title")) == 0 || !strings.Contains(texts(Render(loadCatalog(t), m)), "Ajustes") {
		t.Errorf("the settings are not drawn in Spanish: %s", texts(Render(loadCatalog(t), m)))
	}
	app.Press(ctx, ButtonDown)
	if m = app.Press(ctx, ButtonEast); m.Layout != LayoutXbox {
		t.Fatalf("layout %q", m.Layout)
	}
	// On the xbox layout, B is the right button.
	if m = app.Press(ctx, ButtonEast); m.Screen != ScreenHome {
		t.Fatalf("B on the xbox layout: screen %v", m.Screen)
	}

	cfg := WithSettings(Config{Server: testServer, ButtonLayout: LayoutNintendo, Lang: "en"}, store)
	if cfg.Lang != "es" || cfg.ButtonLayout != LayoutXbox || cfg.SimplePress {
		t.Fatalf("next start: %+v", cfg)
	}
	next, _ := newMenuApp(t, menuAPI(), cfg)
	if m = next.Start(ctx); m.Lang != "es" || m.Layout != LayoutXbox {
		t.Fatalf("next start: lang %q layout %q", m.Lang, m.Layout)
	}
}

// E06-REQ-56: settings that cannot be read leave syncsave.conf as it is;
// a write refused says so and applies for the session.
func TestUnreadableSettingsFallBack(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, SettingsFile), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	base := Config{Server: testServer, ButtonLayout: LayoutNintendo, Lang: "fr"}
	if cfg := WithSettings(base, SettingsIn(dir)); cfg.Lang != "fr" || cfg.ButtonLayout != LayoutNintendo || cfg.SimplePress {
		t.Fatalf("cfg %+v", cfg)
	}
	ctx := context.Background()
	app, _ := newMenuApp(t, menuAPI(), Config{})
	app.SetSettings(failingSettings{})
	app.Start(ctx)
	app.Press(ctx, ButtonNorth)
	app.Press(ctx, ButtonDown)
	app.Press(ctx, ButtonDown)
	m := app.Press(ctx, ButtonEast)
	if !m.SimplePress || m.Err != "console.settings.save_failed" {
		t.Fatalf("simple press %v err %q", m.SimplePress, m.Err)
	}
}

type failingSettings struct{}

func (failingSettings) Load() (Settings, error) { return Settings{}, errors.New("unreadable") }
func (failingSettings) Save(Settings) error     { return errors.New("read-only") }

// unpairFocus opens the settings and focuses the unpairing.
func unpairFocus(t *testing.T, app *App) Model {
	t.Helper()
	ctx := context.Background()
	app.Start(ctx)
	m := app.Press(ctx, ButtonNorth)
	for range len(m.settingEntries()) {
		m = app.Press(ctx, ButtonDown)
	}
	if m.focusedSetting() != settingUnpair {
		t.Fatalf("focus %d", m.Focus)
	}
	return m
}

// E06-REQ-59, CONF-6: a hold asks to confirm, a second hold unpairs, then
// ECR-40.
func TestUnpairNeedsTwoHolds(t *testing.T) {
	ctx := context.Background()
	api := menuAPI()
	api.status.QueueLength = 2
	app, clk := newMenuApp(t, api, Config{})
	unpairFocus(t, app)
	app.Press(ctx, ButtonEast)
	clk.now += HoldConfirm
	m := app.Tick(ctx)
	if m.Screen != ScreenUnpair || api.unpairs != 0 {
		t.Fatalf("screen %v unpairs %d", m.Screen, api.unpairs)
	}
	if len(withKey(Render(loadCatalog(t), m), "console.unpair.pending_other")) == 0 {
		t.Errorf("the versions not sent are not named")
	}
	app.Release(ctx, ButtonEast)
	app.Press(ctx, ButtonEast)
	clk.now += HoldConfirm - time.Millisecond
	app.Tick(ctx)
	app.Release(ctx, ButtonEast)
	if api.unpairs != 0 {
		t.Fatal("unpaired at 799 ms")
	}
	app.Press(ctx, ButtonEast)
	clk.now += HoldConfirm
	if m = app.Tick(ctx); api.unpairs != 1 || m.Screen != ScreenWelcome || m.Err != "" {
		t.Fatalf("unpairs %d screen %v err %q", api.unpairs, m.Screen, m.Err)
	}
}

// E06-REQ-59: without the Service, the console stays linked and says so.
func TestUnpairOfflineStaysLinked(t *testing.T) {
	ctx := context.Background()
	api := menuAPI()
	api.unpairErr = &daemon.OpError{Code: daemon.CodeServiceUnreachable}
	app, _ := newMenuApp(t, api, Config{SimplePress: true})
	unpairFocus(t, app)
	app.Press(ctx, ButtonEast)
	m := app.Press(ctx, ButtonEast)
	if api.unpairs != 1 || m.Screen != ScreenUnpair || m.Err != "console.unpair.offline" {
		t.Fatalf("unpairs %d screen %v err %q", api.unpairs, m.Screen, m.Err)
	}
	if m = app.Press(ctx, ButtonSouth); m.Screen != ScreenSettings {
		t.Fatalf("B: screen %v", m.Screen)
	}
}

// E06-REQ-60, E06-REQ-62, E06-REQ-66: the version of the catalogue and
// the trial days left show; the help explains without changing anything.
func TestSettingsShowCatalogTrialAndHelp(t *testing.T) {
	ctx := context.Background()
	api := menuAPI()
	api.status.Catalog.Version = 7
	api.status.Licence.TrialDaysLeft = ptr(9)
	app, _ := newMenuApp(t, api, Config{})
	app.Start(ctx)
	m := app.Press(ctx, ButtonNorth)
	f := Render(loadCatalog(t), m)
	if c := withKey(f, "console.settings.catalog"); len(c) != 1 || !strings.Contains(c[0].Text, "7") {
		t.Errorf("catalogue: %+v", c)
	}
	if d := withKey(f, "console.settings.trial_other"); len(d) != 1 || !strings.Contains(d[0].Text, "9") {
		t.Errorf("trial: %+v", d)
	}
	if len(withKey(f, "console.settings.licence")) != 0 {
		t.Error("the licence entry shows while the licence is valid")
	}
	for m.focusedSetting() != settingHelp {
		m = app.Press(ctx, ButtonDown)
	}
	api.calls = nil
	m = app.Press(ctx, ButtonEast)
	f = Render(loadCatalog(t), m)
	if m.Screen != ScreenHelp || len(withKey(f, "console.savestate.where")) == 0 || len(api.calls) != 0 {
		t.Fatalf("screen %v calls %v", m.Screen, api.calls)
	}
	if m = app.Press(ctx, ButtonSouth); m.Screen != ScreenSettings || m.focusedSetting() != settingHelp {
		t.Fatalf("B: screen %v", m.Screen)
	}
}

// qrMatches reports whether the QR code of f encodes url.
func qrMatches(t *testing.T, f Frame, url string) bool {
	t.Helper()
	want, err := qr.Encode(url, qr.M)
	if err != nil {
		t.Fatal(err)
	}
	if f.QR == nil || f.QR.Size != want.Size {
		return false
	}
	for y := range want.Size {
		for x := range want.Size {
			if f.QR.Black(x, y) != want.Black(x, y) {
				return false
			}
		}
	}
	for _, d := range f.Texts {
		if d.Rect.Overlaps(f.QRRect) {
			t.Errorf("%q overlaps the QR code", d.Text)
		}
	}
	return true
}

// E06-REQ-61: the account space opens by the QR code of its single-use
// link; without the Service, a message and no code.
func TestAccountQRCode(t *testing.T) {
	ctx := context.Background()
	api := menuAPI()
	api.link = daemon.AccountLink{URL: testServer + "/account/link/abc"}
	app, _ := newMenuApp(t, api, Config{})
	app.Start(ctx)
	m := app.Press(ctx, ButtonNorth)
	for m.focusedSetting() != settingAccount {
		m = app.Press(ctx, ButtonDown)
	}
	m = app.Press(ctx, ButtonEast)
	if m.Screen != ScreenAccountQR || m.QRURL != api.link.URL || !qrMatches(t, Render(loadCatalog(t), m), api.link.URL) {
		t.Fatalf("screen %v QR %q", m.Screen, m.QRURL)
	}
	app.Press(ctx, ButtonSouth)
	api.linkErr = &daemon.OpError{Code: daemon.CodeServiceUnreachable}
	m = app.Press(ctx, ButtonEast)
	if m.QRURL != "" || m.Err != "console.account.offline" || Render(loadCatalog(t), m).QR != nil {
		t.Fatalf("offline: QR %q err %q", m.QRURL, m.Err)
	}
}

// E06-REQ-63, E06-REQ-65: a licence that suspends the upload shows ECR-27
// once at the start, with the purchase link, else the purchase page.
func TestLicenceScreenAtStart(t *testing.T) {
	ctx := context.Background()
	api := menuAPI()
	api.status.Licence.Cause = protocol.CodeLicenceTrialEnded
	api.purchase = daemon.PurchaseLink{URL: testServer + "/buy/link/abc"}
	app, _ := newMenuApp(t, api, Config{})
	m := app.Start(ctx)
	f := Render(loadCatalog(t), m)
	if m.Screen != ScreenLicence || len(withKey(f, "licence.paused")) == 0 || !qrMatches(t, f, api.purchase.URL) {
		t.Fatalf("screen %v: %s", m.Screen, texts(f))
	}
	if b := withKey(f, "console.licence.buy"); len(b) == 0 || !strings.Contains(texts(f), "saves.example.net/buy") {
		t.Errorf("the purchase page is not named: %s", texts(f))
	}
	m = app.Press(ctx, ButtonSouth)
	if m.Screen != ScreenHome || m.Global != "console.global.paused" {
		t.Fatalf("B: screen %v global %q", m.Screen, m.Global)
	}
	if m = app.Start(ctx); m.Screen != ScreenHome {
		t.Fatalf("ECR-27 shown twice: %v", m.Screen)
	}

	api2 := menuAPI()
	api2.status.Licence.Cause = protocol.CodeLicenceRefunded
	api2.purchaseErr = &daemon.OpError{Code: daemon.CodeServiceUnreachable}
	app2, _ := newMenuApp(t, api2, Config{})
	m = app2.Start(ctx)
	f = Render(loadCatalog(t), m)
	if m.QRURL != testServer+"/buy" || !qrMatches(t, f, testServer+"/buy") || len(withKey(f, "console.licence.refunded")) == 0 {
		t.Fatalf("fallback: QR %q: %s", m.QRURL, texts(f))
	}
}

// E06-REQ-63: each licence cause has its text.
func TestLicenceCauseTexts(t *testing.T) {
	for cause, want := range map[string]string{
		protocol.CodeLicenceTrialEnded:  "licence.paused",
		protocol.CodeLicenceRefunded:    "console.licence.refunded",
		protocol.CodeLicenceExpired:     "console.licence.reconnect",
		protocol.CodeLicenceDeviceLimit: "console.licence.device_limit",
		"licence_other":                 "console.licence.generic",
	} {
		if got := licenceKey(cause); got != want {
			t.Errorf("%s: %q, want %q", cause, got, want)
		}
	}
}

// E06-REQ-64, INV-15: "Get my saves" writes into a new folder whatever
// the licence and names it; a failure names its cause.
func TestRecoverMySaves(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	api := menuAPI()
	api.status.Licence.Cause = protocol.CodeLicenceTrialEnded
	app, _ := newMenuApp(t, api, Config{ExportDir: base})
	app.Start(ctx)
	api.exportRes = daemon.ExportResult{Out: filepath.Join(base, "1")}
	m := app.Press(ctx, ButtonEast)
	if !slices.Equal(api.exports, []string{filepath.Join(base, "1")}) {
		t.Fatalf("exports %v", api.exports)
	}
	if m.Notice == nil || m.Notice.Key != "console.licence.exported" || !slices.Equal(m.Notice.Args, []string{"path", filepath.Join(base, "1")}) {
		t.Fatalf("notice %+v", m.Notice)
	}
	if m = app.Press(ctx, ButtonEast); m.Screen != ScreenLicence {
		t.Fatalf("after the notice: %v", m.Screen)
	}
	api.exportRes = daemon.ExportResult{Out: filepath.Join(base, "1"), Missing: []daemon.ExportMissing{{}}}
	if m = app.Press(ctx, ButtonEast); m.Notice == nil || m.Notice.Key != "console.licence.export_partial" {
		t.Fatalf("partial: %+v", m.Notice)
	}
	app.Press(ctx, ButtonEast)
	api.exportErr = &daemon.OpError{Code: "storage_error"}
	if m = app.Press(ctx, ButtonEast); m.Notice == nil || m.Notice.Key != "console.licence.export_failed" ||
		m.Notice.Detail != "desktop.cause.storage_error" || !m.Notice.Failed {
		t.Fatalf("failed: %+v", m.Notice)
	}
}

// E06-REQ-65: offline with a valid token, nothing about the licence shows.
func TestNoLicenceTextWhileValid(t *testing.T) {
	ctx := context.Background()
	api := menuAPI()
	api.status.Offline = true
	app, _ := newMenuApp(t, api, Config{})
	m := app.Start(ctx)
	if m.Screen != ScreenHome || m.Global == "console.global.paused" || m.LicenceCause != "" {
		t.Fatalf("screen %v global %q", m.Screen, m.Global)
	}
	m = app.Press(ctx, ButtonNorth)
	for _, d := range Render(loadCatalog(t), m).Texts {
		if strings.Contains(d.Key, "licence") || strings.Contains(d.Key, "trial") {
			t.Errorf("%q drawn while the licence is valid", d.Key)
		}
	}
}

// Every screen of story 6.3 keeps its texts above the gauge and the help
// bar, in every language, with its longest notice.
func TestMenuScreensFitAboveTheHelpBar(t *testing.T) {
	cat := loadCatalog(t)
	errs := map[Screen]string{
		ScreenGame:      "desktop.restore.error.generic",
		ScreenSettings:  "console.settings.save_failed",
		ScreenAccountQR: "",
		ScreenHelp:      "",
		ScreenUnpair:    "console.unpair.offline",
		ScreenLicence:   "",
		ScreenNotice:    "",
	}
	for s, err := range errs {
		for _, lang := range []string{"en", "fr", "es"} {
			m := sampleModel(s, lang, LayoutNintendo)
			m.Err = err
			f := Render(cat, m)
			helpTop := Height
			for _, d := range f.Texts {
				if strings.HasPrefix(d.Key, "console.help.") {
					helpTop = min(helpTop, d.Rect.Min.Y)
				}
			}
			gauge := helpTop - 12 - 8 - 14
			for _, d := range f.Texts {
				if !strings.HasPrefix(d.Key, "console.help.") && d.Rect.Max.Y > gauge {
					t.Errorf("%d/%s: %q (%s) ends at %d, under %d", s, lang, d.Text, d.Key, d.Rect.Max.Y, gauge)
				}
				if f.QR != nil && d.Rect.Overlaps(f.QRRect) {
					t.Errorf("%d/%s: %q overlaps the QR code", s, lang, d.Text)
				}
			}
			if err != "" && len(withKey(f, err)) == 0 {
				t.Errorf("%d/%s: the notice %s is not drawn", s, lang, err)
			}
		}
	}
}

// assertFitsAboveTheHelpBar fails for every text of f, help bar left out,
// that ends under the top of the gauge of hold-to-confirm or overlaps the
// QR code.
func assertFitsAboveTheHelpBar(t *testing.T, f Frame, label string) {
	t.Helper()
	helpTop := Height
	for _, d := range f.Texts {
		if strings.HasPrefix(d.Key, "console.help.") {
			helpTop = min(helpTop, d.Rect.Min.Y)
		}
	}
	gauge := helpTop - 12 - 8 - 14
	for _, d := range f.Texts {
		if !strings.HasPrefix(d.Key, "console.help.") && d.Rect.Max.Y > gauge {
			t.Errorf("%s: %q (%s) ends at %d, under %d", label, d.Text, d.Key, d.Rect.Max.Y, gauge)
		}
		if f.QR != nil && d.Rect.Overlaps(f.QRRect) {
			t.Errorf("%s: %q overlaps the QR code", label, d.Text)
		}
	}
}

// The worst cases of the layout: ECR-27 with every cause, in the column
// beside the QR code, and the notice of a partial export with a long path.
func TestLicenceAndNoticeFitAboveTheHelpBar(t *testing.T) {
	cat := loadCatalog(t)
	causes := []string{protocol.CodeLicenceTrialEnded, protocol.CodeLicenceRefunded, protocol.CodeLicenceExpired,
		protocol.CodeLicenceDeviceLimit, "licence_other"}
	for _, lang := range []string{"en", "fr", "es"} {
		for _, cause := range causes {
			m := sampleModel(ScreenLicence, lang, LayoutNintendo)
			m.LicenceCause = cause
			f := Render(cat, m)
			assertFitsAboveTheHelpBar(t, f, lang+"/"+cause)
			if len(withKey(f, licenceKey(cause))) == 0 {
				t.Errorf("%s/%s: the cause is not drawn", lang, cause)
			}
		}
		m := sampleModel(ScreenNotice, lang, LayoutNintendo)
		m.Notice = &NoticeView{Key: "console.licence.export_partial",
			Args: []string{"path", "/mnt/mmc/MUOS/application/SyncSave/exports/12"}, Failed: true}
		f := Render(cat, m)
		assertFitsAboveTheHelpBar(t, f, lang+"/export_partial")
		if !strings.Contains(texts(f), "exports/12") {
			t.Errorf("%s: the path is not drawn whole: %s", lang, texts(f))
		}
	}
}

// E06-REQ-63: buying is offered only where it is the remedy: not for a
// paid token that expired offline nor for a licence without a seat;
// "Get my saves" stays for every cause.
func TestLicenceOffersToBuyOnlyWhenItHelps(t *testing.T) {
	cat := loadCatalog(t)
	for cause, buy := range map[string]bool{
		protocol.CodeLicenceTrialEnded:  true,
		protocol.CodeLicenceRefunded:    true,
		protocol.CodeLicenceExpired:     false,
		protocol.CodeLicenceDeviceLimit: false,
	} {
		m := sampleModel(ScreenLicence, "en", LayoutNintendo)
		m.LicenceCause = cause
		f := Render(cat, m)
		if got := len(withKey(f, "console.licence.buy")) > 0; got != buy {
			t.Errorf("%s: buy paragraph %v, want %v", cause, got, buy)
		}
		if got := f.QR != nil; got != buy {
			t.Errorf("%s: QR code %v, want %v", cause, got, buy)
		}
		if len(withKey(f, "console.help.recover")) == 0 {
			t.Errorf("%s: \"Get my saves\" is not offered", cause)
		}
	}
}

// E06-REQ-66: no trial line when no day is left or while the licence
// suspends the upload.
func TestTrialLineHiddenAtZeroOrPaused(t *testing.T) {
	cat := loadCatalog(t)
	for name, m := range map[string]Model{
		"zero":   {Screen: ScreenSettings, Lang: "fr", Layout: LayoutNintendo, TrialDaysLeft: ptr(0)},
		"paused": {Screen: ScreenSettings, Lang: "fr", Layout: LayoutNintendo, TrialDaysLeft: ptr(3), LicenceCause: protocol.CodeLicenceTrialEnded},
	} {
		f := Render(cat, m)
		if len(withKey(f, "console.settings.trial_one"))+len(withKey(f, "console.settings.trial_other")) != 0 {
			t.Errorf("%s: a trial line is drawn: %s", name, texts(f))
		}
	}
	m := Model{Screen: ScreenSettings, Lang: "fr", Layout: LayoutNintendo, TrialDaysLeft: ptr(1)}
	if len(withKey(Render(cat, m), "console.settings.trial_one")) != 1 {
		t.Error("one day left is not drawn")
	}
}

// E06-REQ-64, INV-15: with a licence that suspends the upload, ECR-27
// opens first; the history and the restoration still work.
func TestRestoreWithALicenceCause(t *testing.T) {
	ctx := context.Background()
	api := menuAPI()
	api.status.Licence.Cause = protocol.CodeLicenceTrialEnded
	api.restoreRes = daemon.RestoreResult{Key: menuKey, VersionID: "sha256:v1", Head: "sha256:v1"}
	app, clk := newMenuApp(t, api, Config{})
	if m := app.Start(ctx); m.Screen != ScreenLicence {
		t.Fatalf("screen %v, want ECR-27 first", m.Screen)
	}
	m := app.Press(ctx, ButtonSouth)
	for m.Focus < m.firstGame() {
		m = app.Press(ctx, ButtonDown)
	}
	if m = app.Press(ctx, ButtonEast); m.Screen != ScreenGame {
		t.Fatalf("screen %v, want ECR-44", m.Screen)
	}
	app.Press(ctx, ButtonDown)
	app.Press(ctx, ButtonEast)
	clk.now += HoldConfirm
	app.Tick(ctx)
	if !slices.Equal(api.restored, []string{"a REF1 sha256:v1"}) {
		t.Fatalf("restored %v", api.restored)
	}
}

// E06-REQ-54: without the Service, the history says it is offline; an
// empty history says no version is kept yet.
func TestHistoryOfflineAndEmpty(t *testing.T) {
	api := menuAPI()
	api.historyErr = &daemon.OpError{Code: daemon.CodeServiceUnreachable}
	app, _ := newMenuApp(t, api, Config{})
	m := openFirstGame(t, app)
	if m.Game.Info != "desktop.history.offline" || len(withKey(Render(loadCatalog(t), m), "desktop.history.offline")) == 0 {
		t.Errorf("offline: info %q", m.Game.Info)
	}
	api2 := menuAPI()
	api2.history = daemon.HistoryResult{Key: menuKey}
	app2, _ := newMenuApp(t, api2, Config{})
	m = openFirstGame(t, app2)
	if m.Game.Info != "desktop.history.empty" || len(withKey(Render(loadCatalog(t), m), "desktop.history.empty")) == 0 {
		t.Errorf("empty: info %q", m.Game.Info)
	}
}
