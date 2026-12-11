package console

import (
	"context"
	"errors"
	"slices"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/protocol"
)

// The screens of story 6.3: the history of a game (ECR-44), the settings
// and their help (ECR-46), the QR code of the web account space, the
// unpairing and the console variant of ECR-27, with the notices of a
// restoration and of "Get my saves".

// VisibleVersions is the number of Versions ECR-44 shows at once: each
// takes two lines, and the room left above the gauge and the help bar
// holds three of them even under a refusal of three lines.
const VisibleVersions = 3

// setting is an entry of ECR-46.
type setting int

// Entries of ECR-46, in their order on the screen.
const (
	settingLanguage setting = iota
	settingLayout
	settingSimplePress
	settingAccount
	settingHelp
	settingLicence
	settingUnpair
)

// settingEntries are the entries of ECR-46: "Licence" only while the
// licence suspends the upload (E06-REQ-63), so that nothing about the
// licence shows while the token is valid (E06-REQ-65).
func (m Model) settingEntries() []setting {
	out := []setting{settingLanguage, settingLayout, settingSimplePress, settingAccount, settingHelp}
	if m.LicenceCause != "" {
		out = append(out, settingLicence)
	}
	return append(out, settingUnpair)
}

// focusedSetting is the entry of ECR-46 under the focus.
func (m Model) focusedSetting() setting {
	entries := m.settingEntries()
	return entries[max(0, min(m.Focus, len(entries)-1))]
}

// applyStatus keeps what the screens of story 6.3 show of the state of the
// Daemon: the licence cause, the version of the catalogue, the trial days
// counted by the Service and the queue.
func (a *App) applyStatus(st daemon.StatusResult) {
	a.status = st
	a.m.LicenceCause = st.Licence.Cause
	a.m.CatalogVersion = st.Catalog.Version
	a.m.TrialDaysLeft = nil
	if st.Licence.TrialDaysLeft != nil {
		n := *st.Licence.TrialDaysLeft
		a.m.TrialDaysLeft = &n
	}
	a.m.QueueLength = st.QueueLength
}

// pressMenu applies a press on a screen of story 6.3.
func (a *App) pressMenu(ctx context.Context, act Action) {
	switch a.m.Screen {
	case ScreenGame:
		switch act {
		case ActionUp:
			a.cancelHold()
			a.focusVersion(a.m.Focus - 1)
		case ActionDown:
			a.cancelHold()
			a.focusVersion(a.m.Focus + 1)
		case ActionConfirm:
			a.confirmVersion(ctx)
		case ActionBack:
			a.cancelHold()
			a.backHome(ctx)
		}
	case ScreenSettings:
		switch act {
		case ActionUp:
			a.cancelHold()
			a.m.Focus = max(a.m.Focus-1, 0)
		case ActionDown:
			a.cancelHold()
			a.m.Focus = min(a.m.Focus+1, len(a.m.settingEntries())-1)
		case ActionLeft, ActionRight, ActionConfirm:
			if !a.holding {
				a.changeSetting(ctx, act)
			}
		case ActionBack:
			a.cancelHold()
			a.backHome(ctx)
		}
	case ScreenUnpair:
		switch act {
		case ActionConfirm:
			if !a.holding {
				a.confirm(ctx)
			}
		case ActionBack:
			a.cancelHold()
			a.backToSettings(settingUnpair)
		}
	case ScreenAccountQR:
		if act == ActionBack || act == ActionConfirm {
			a.backToSettings(settingAccount)
		}
	case ScreenHelp:
		if act == ActionBack || act == ActionConfirm {
			a.backToSettings(settingHelp)
		}
	case ScreenLicence:
		switch act {
		case ActionConfirm:
			a.exportSaves(ctx)
		case ActionBack:
			a.backHome(ctx)
		}
	case ScreenNotice:
		if act == ActionBack || act == ActionConfirm {
			a.m.Notice = nil
			a.m.Screen = a.noticeBack
		}
	}
}

// backHome goes back to the home screen, on the entry left.
func (a *App) backHome(ctx context.Context) {
	a.cancelHold()
	a.m.Screen = ScreenHome
	a.m.Err = ""
	a.m.Game = nil
	a.m.Scroll = 0
	a.m.Focus = a.homeFocus
	a.refresh(ctx)
}

// backToSettings shows ECR-46 again, focused on s.
func (a *App) backToSettings(s setting) {
	a.cancelHold()
	a.m.Screen = ScreenSettings
	a.m.Err = ""
	a.m.QRURL = ""
	a.m.Focus = max(slices.Index(a.m.settingEntries(), s), 0)
}

// openGame shows the history of a game (ECR-44, E06-REQ-54).
func (a *App) openGame(ctx context.Context, g GameLine) {
	a.cancelHold()
	a.homeFocus = a.m.Focus
	a.gameName, a.gameAdapter = g.Name, g.Adapter
	a.gameKey = protocol.SaveKey{}
	if g.Key != nil {
		a.gameKey = *g.Key
	}
	a.m.Screen = ScreenGame
	a.m.Err = ""
	a.m.Focus, a.m.Scroll = 0, 0
	a.loadHistory(ctx, g.Key != nil)
}

// loadHistory reads the history of the game from the Daemon. The Versions
// keep the order of the Daemon, which is the order of the Service clock
// (INV-16): none is sorted again nor recommended (INV-4, INV-5).
func (a *App) loadHistory(ctx context.Context, known bool) {
	v := &GameView{Name: a.gameName}
	switch {
	case !known || a.gameAdapter == "":
		v.Info = "desktop.history.empty"
	default:
		res, err := a.api.History(ctx, a.gameAdapter, a.gameKey.TitleID)
		var oe *daemon.OpError
		switch {
		case err != nil && unreachable(err):
			v.Info = "desktop.history.offline"
		case err != nil && errors.As(err, &oe) && oe.Code == daemon.CodeUnknownSave:
			v.Info = "desktop.history.empty"
		case err != nil:
			v.Info = "desktop.history.error"
		case len(res.Versions) == 0:
			v.Info = "desktop.history.empty"
		}
		for _, e := range res.Versions {
			line := HistoryLine{VersionID: e.VersionID, ThisDevice: e.ThisDevice, Device: e.DeviceName,
				SessionMS: e.SessionDurationMS, Head: e.Head}
			if e.ReceivedAt != nil {
				line.ReceivedAt = e.ReceivedAt.UTC().Format("2006-01-02 15:04")
			}
			v.Versions = append(v.Versions, line)
		}
	}
	a.m.Game = v
	a.focusVersion(a.m.Focus)
}

// focusVersion moves the focus of ECR-44 and scrolls so that the focused
// Version is visible.
func (a *App) focusVersion(f int) {
	n := 0
	if a.m.Game != nil {
		n = len(a.m.Game.Versions)
	}
	f = max(0, min(f, n-1))
	a.m.Focus = f
	if f < a.m.Scroll {
		a.m.Scroll = f
	}
	if f >= a.m.Scroll+VisibleVersions {
		a.m.Scroll = f - VisibleVersions + 1
	}
	a.m.Scroll = max(0, min(a.m.Scroll, max(n-VisibleVersions, 0)))
}

// confirmVersion starts the restoration of the focused Version: the current
// one has nothing to restore and calls nothing.
func (a *App) confirmVersion(ctx context.Context) {
	g := a.m.Game
	if a.holding || g == nil || a.m.Focus >= len(g.Versions) {
		return
	}
	if g.Versions[a.m.Focus].Head {
		a.m.Err = "decky.history.nothing_to_restore"
		return
	}
	a.confirm(ctx)
}

// restore restores the focused Version (E06-REQ-55): the Daemon keeps the
// local Version in the vault before it writes (INV-7) and writes nothing
// while the emulator runs (INV-3). A refusal keeps ECR-44 with its reason;
// a restoration shows its notice and reads the history again.
func (a *App) restore(ctx context.Context) {
	g := a.m.Game
	if g == nil || a.m.Focus >= len(g.Versions) {
		return
	}
	v := g.Versions[a.m.Focus]
	res, err := a.api.Restore(ctx, a.gameAdapter, a.gameKey.TitleID, v.VersionID)
	if err != nil {
		if ctx.Err() == nil {
			a.m.Err = restoreError(err)
		}
		return
	}
	notice := a.restoreNotice(res, v)
	a.m.Focus, a.m.Scroll = 0, 0
	a.loadHistory(ctx, true)
	a.showNotice(notice, ScreenGame)
}

// restoreError is the i18n key of a refused restoration.
func restoreError(err error) string {
	var oe *daemon.OpError
	if errors.As(err, &oe) {
		switch oe.Code {
		case daemon.CodeConflictOpen, daemon.CodeVersionGone, daemon.CodeServiceUnreachable:
			return "desktop.restore.error." + oe.Code
		}
	}
	return "desktop.restore.error.generic"
}

// restoreNotice is the message of a restoration, as on the desktop: kept
// in a Conflict when another Version was there, written when the emulator
// closes when it runs, else done.
func (a *App) restoreNotice(res daemon.RestoreResult, v HistoryLine) NoticeView {
	mine := func(it daemon.SyncItem) bool { return it.Key.TitleID == "" || it.Key == res.Key }
	if res.Head != res.VersionID {
		return NoticeView{Key: "desktop.restore.kept_in_conflict"}
	}
	for _, it := range res.Sync.Items {
		if mine(it) && (it.Action == daemon.ActionConflict || it.State == daemon.StateConflict) {
			return NoticeView{Key: "desktop.restore.kept_in_conflict"}
		}
	}
	for _, it := range res.Sync.Items {
		if mine(it) && it.Cause == daemon.CauseEmulatorRunning {
			return NoticeView{Key: "desktop.restore.on_close", Args: []string{"emulator", a.emulatorName(it.Adapter)}}
		}
	}
	date := v.ReceivedAt
	if date == "" {
		date = "—"
	}
	return NoticeView{Key: "desktop.restore.done", Args: []string{"date", date}}
}

// emulatorName is the name the catalogue gives an emulator, else its id.
func (a *App) emulatorName(adapter string) string {
	for _, s := range a.status.Saves {
		for _, b := range s.Bindings {
			if b.Adapter == adapter && b.DisplayName != "" {
				return b.DisplayName
			}
		}
	}
	return adapter
}

// showNotice shows a notice; A or B goes back to back.
func (a *App) showNotice(n NoticeView, back Screen) {
	a.cancelHold()
	a.m.Err = ""
	a.m.Notice = &n
	a.noticeBack = back
	a.m.Screen = ScreenNotice
}

// openSettings shows ECR-46 with the state of the Daemon read again.
func (a *App) openSettings(ctx context.Context) {
	a.cancelHold()
	a.homeFocus = a.m.Focus
	if st, err := a.api.Status(ctx); err == nil {
		a.applyStatus(st)
	}
	a.m.Screen = ScreenSettings
	a.m.Err = ""
	a.m.Focus, a.m.Scroll = 0, 0
}

// changeSetting applies a press on the focused entry of ECR-46: ←, → or A
// changes the language, the layout or the simple press; A opens the other
// entries; the unpairing asks for a hold first (CONF-6).
func (a *App) changeSetting(ctx context.Context, act Action) {
	a.m.Err = ""
	switch a.m.focusedSetting() {
	case settingLanguage:
		i := slices.Index(i18n.Languages, a.cfg.Lang)
		step := 1
		if act == ActionLeft {
			step = len(i18n.Languages) - 1
		}
		a.cfg.Lang = i18n.Languages[(max(i, 0)+step)%len(i18n.Languages)]
		a.m.Lang = a.cfg.Lang
		a.saveSettings()
	case settingLayout:
		if a.cfg.ButtonLayout == LayoutXbox {
			a.cfg.ButtonLayout = LayoutNintendo
		} else {
			a.cfg.ButtonLayout = LayoutXbox
		}
		a.m.Layout = a.cfg.ButtonLayout
		a.saveSettings()
	case settingSimplePress:
		a.cfg.SimplePress = !a.cfg.SimplePress
		a.m.SimplePress = a.cfg.SimplePress
		a.saveSettings()
	case settingAccount:
		if act == ActionConfirm {
			a.openAccount(ctx)
		}
	case settingHelp:
		if act == ActionConfirm {
			a.m.Screen = ScreenHelp
		}
	case settingLicence:
		if act == ActionConfirm {
			a.openLicence(ctx)
		}
	case settingUnpair:
		if act == ActionConfirm {
			a.confirm(ctx)
		}
	}
}

// saveSettings keeps the settings for the next start (E06-REQ-56 to
// E06-REQ-58). A refused write says so; the setting still applies until
// the application closes.
func (a *App) saveSettings() {
	if a.settings == nil {
		return
	}
	simple := a.cfg.SimplePress
	s := Settings{Lang: a.cfg.Lang, ButtonLayout: a.cfg.ButtonLayout, SimplePress: &simple}
	if err := a.settings.Save(s); err != nil {
		a.m.Err = "console.settings.save_failed"
	}
}

// toUnpair asks to confirm the unpairing, by a second hold.
func (a *App) toUnpair() {
	a.cancelHold()
	a.m.Screen = ScreenUnpair
	a.m.Err = ""
}

// unpair asks the Daemon to remove this console from the account and to
// forget its token (E06-REQ-59), then shows ECR-40. The saves of the
// emulator folders stay. Without the Service, the console stays linked.
func (a *App) unpair(ctx context.Context) {
	if _, err := a.api.Unpair(ctx); err != nil {
		if ctx.Err() != nil {
			return
		}
		if unreachable(err) {
			a.m.Err = "console.unpair.offline"
		} else {
			a.m.Err = errGeneric
		}
		return
	}
	a.m.Games, a.m.ToDecide, a.m.LicenceCause, a.m.Global, a.m.Cause = nil, 0, "", "", ""
	a.m.TrialDaysLeft = nil
	a.toWelcome()
	a.m.Err = ""
}

// openAccount shows the QR code of the single-use access link to the web
// account space (E06-REQ-61); without the Service, a message instead.
func (a *App) openAccount(ctx context.Context) {
	a.m.Screen = ScreenAccountQR
	a.m.QRURL = ""
	link, err := a.api.AccountLink(ctx)
	switch {
	case err == nil && link.URL != "":
		a.m.QRURL = link.URL
	case err != nil && unreachable(err):
		a.m.Err = "console.account.offline"
	default:
		a.m.Err = errGeneric
	}
}

// openLicence shows the console variant of ECR-27 (E06-REQ-63): the cause,
// the address of the purchase page and a QR code of the purchase link of
// the Daemon, else of that address. Nothing is bought nor typed here.
func (a *App) openLicence(ctx context.Context) {
	a.cancelHold()
	a.m.Screen = ScreenLicence
	a.m.Err = ""
	a.m.BuyURL = a.cfg.BuyURL
	a.m.QRURL = a.cfg.BuyURL
	if link, err := a.api.PurchaseLink(ctx); err == nil && link.URL != "" {
		a.m.QRURL = link.URL
	}
}

// exportSaves runs "Get my saves" (E06-REQ-64): the Daemon writes the last
// version of every save of the account into a new folder, whatever the
// licence (INV-15); the notice names the folder, or the cause.
func (a *App) exportSaves(ctx context.Context) {
	dir, err := a.nextExport()
	if err != nil {
		a.showNotice(NoticeView{Key: "console.licence.export_failed", Detail: "desktop.cause.generic", Failed: true}, ScreenLicence)
		return
	}
	res, err := a.api.Export(ctx, dir)
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		detail := "desktop.cause.generic"
		var oe *daemon.OpError
		if errors.As(err, &oe) {
			detail = a.causeKey(oe.Code)
		}
		a.showNotice(NoticeView{Key: "console.licence.export_failed", Detail: detail, Failed: true}, ScreenLicence)
		return
	}
	out := res.Out
	if out == "" {
		out = dir
	}
	if len(res.Missing) > 0 {
		a.showNotice(NoticeView{Key: "console.licence.export_partial", Args: []string{"path", out}, Failed: true}, ScreenLicence)
		return
	}
	a.showNotice(NoticeView{Key: "console.licence.exported", Args: []string{"path", out}}, ScreenLicence)
}
