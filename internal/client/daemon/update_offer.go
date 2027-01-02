package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/releasesign"
)

// The desktop application is told of a newer version instead of asking for
// it: its Daemon checks by itself (UpdateTick), keeps what it found here, and
// the application shows it, asks for it, or installs it while nobody looks at
// its window. The Daemon never installs a desktop version alone: only the
// application knows whether somebody looks, and how to come back.

const (
	// DefaultUpdateRetry is the wait after an automatic check that did not
	// reach the Service, instead of UpdateEvery: a PC that starts before its
	// network, and is turned off every evening, would never see a version.
	// Assumption, to be confirmed by the user.
	DefaultUpdateRetry = 15 * time.Minute
	// updateSettle is how long a version is known before it is installed
	// alone: the time to tell the player, once.
	updateSettle = time.Minute
	// updateLeaving is how long this Daemon starts no synchronisation of its
	// own once a version is installed: the installer, or the application,
	// stops it at any moment. It goes on if nobody did.
	updateLeaving = 2 * time.Minute
	// updateAgain is how long a version whose installer gave up on Windows
	// waits before it installs by itself again: another program held a file,
	// and the application may have been closed for nothing. The installer
	// counts as long by itself (packaging/windows/installer-hooks.nsh).
	// Assumption, to be confirmed by the user.
	updateAgain = 3 * time.Hour
	// installingName, in the state folder, holds the version whose installer
	// was launched on Windows, until that version runs.
	installingName = "update-installing.json"
)

// UpdateOptions are the options of UpdateApplyWith; none is what a player who
// presses the button asks.
type UpdateOptions struct {
	// Background: the application asks by itself, while nobody looks. The
	// Daemon does nothing unless UpdateState.Ready, and the application
	// started again shows no window.
	Background bool `json:"background,omitempty"`
	// DownloadOnly verifies and keeps the file and installs nothing: the next
	// apply finds it. The answer is `available`.
	DownloadOnly bool `json:"download_only,omitempty"`
}

// UpdateState is what the desktop application shows of its updates.
type UpdateState struct {
	// AvailableVersion is the newer version found by the last check, its
	// manifest verified; empty when there is none.
	AvailableVersion string `json:"available_version,omitempty"`
	// Automatic: versions are installed while nobody looks at the window.
	Automatic bool `json:"automatic"`
	// Waiting: the player asked for the version during a game.
	Waiting bool `json:"waiting"`
	// Ready: the application may apply it by itself now, because the player
	// asked for it and the game ended, or because it is automatic.
	Ready bool `json:"ready"`
}

// updateOffer is the newer version known, apart from mu, which a
// synchronisation holds for long. Times are on CatalogClock.
type updateOffer struct {
	mu      sync.Mutex
	manual  bool
	version string
	since   time.Duration
	waiting bool
	running bool
	// hold is when an automatic apply may run again after a refusal.
	hold time.Duration
	// failed is a version that could not be installed. again is when it may
	// install by itself once more; 0 on macOS, where it was installed and did
	// not start: only the player asks for it.
	failed string
	again  time.Duration
	// installed is the version installed, and until the time this Daemon is
	// expected to be stopped by.
	installed string
	until     time.Duration
}

// isDesktop reports whether this Daemon belongs to the desktop application.
func (o *Ops) isDesktop() bool { return o.updateKind() == releasesign.KindDesktop }

// offered keeps what a check or an apply of the desktop application found.
// background: the player asked nothing.
func (o *Ops) offered(res UpdateResult, background bool) {
	if !o.isDesktop() {
		return
	}
	f, now := &o.offer, o.cfg.CatalogClock.Now()
	f.mu.Lock()
	switch res.State {
	case UpdateAvailable, UpdatePostponed:
		if f.version != res.AvailableVersion {
			f.version, f.since, f.hold = res.AvailableVersion, now, 0
		}
		if res.State == UpdatePostponed && !background {
			f.waiting = true
		}
	case UpdateInstalled:
		f.version, f.waiting = "", false
		f.installed, f.until = res.AvailableVersion, now+updateLeaving
	case UpdateUpToDate:
		f.version, f.waiting = "", false
	case UpdateRefused:
		f.waiting = false
		if missed(res.Code) {
			// The version stays offered; an automatic apply does not try a
			// slow or cut line again at every look.
			f.hold = now + o.cfg.UpdateRetry
			break
		}
		if res.Code == CodeUpdateInstallFailed {
			f.hold = now + o.cfg.UpdateEvery
			break
		}
		// What the Service offers is not to be trusted any more.
		f.version = ""
	}
	version := f.version
	f.mu.Unlock()
	o.notice.setOffer(version)
}

// missed reports whether a refusal says that nothing was found, not that
// something is wrong: a check nobody asked for says nothing then.
func missed(code string) bool { return code == CodeUpdateUnreachable || code == CodeUpdateNoFile }

// updateState is the state of the offer now. It takes neither mu nor the
// disk: the application at rest reads it.
func (o *Ops) updateState() UpdateState { return o.updateStateWith(o.launchWaits()) }

// updateStateWith is updateState; launching tells whether a game waits to
// start, for a caller that holds launchMu.
func (o *Ops) updateStateWith(launching bool) UpdateState {
	free := !o.notice.plays() && !launching
	f, now := &o.offer, o.cfg.CatalogClock.Now()
	f.mu.Lock()
	defer f.mu.Unlock()
	s := UpdateState{AvailableVersion: f.version, Automatic: !f.manual, Waiting: f.waiting}
	given := f.version == f.failed && (f.again == 0 || now < f.again)
	asked := f.waiting || (!f.manual && !given && now-f.since >= updateSettle)
	s.Ready = f.version != "" && free && asked && !f.running && now >= f.hold && (f.installed == "" || now >= f.until)
	return s
}

// updateStateOf is updateState for the answers of the local API: nil but for
// the desktop application.
func (o *Ops) updateStateOf() *UpdateState {
	if !o.isDesktop() {
		return nil
	}
	s := o.updateState()
	return &s
}

// updateLeft reports whether an installed desktop version is about to stop
// this Daemon; version, when given, must be the one installed.
func (o *Ops) updateLeft(version string) bool {
	f, now := &o.offer, o.cfg.CatalogClock.Now()
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.installed != "" && now < f.until && (version == "" || version == f.installed)
}

func (f *updateOffer) run(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running = on
}

func (f *updateOffer) setFailed(version string, again time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failed, f.again = version, again
}

// noteInstalling keeps the version whose installer is launched: if this Daemon
// is an older one at its next start, the installer gave up after it stopped it.
func (o *Ops) noteInstalling(version string) {
	raw, err := json.Marshal(installing{Version: version})
	if err == nil {
		err = os.WriteFile(filepath.Join(o.cfg.StateDir, installingName), raw, 0o600)
	}
	if err != nil {
		o.cfg.Logger.Warn("the version being installed cannot be noted")
	}
}

func (o *Ops) forgetInstalling() {
	_ = os.Remove(filepath.Join(o.cfg.StateDir, installingName))
}

type installing struct {
	Version string `json:"version"`
}

// leftInstalling returns the version whose installer was launched, "" for none.
func (o *Ops) leftInstalling() string {
	raw, err := os.ReadFile(filepath.Join(o.cfg.StateDir, installingName))
	if err != nil {
		return ""
	}
	var i installing
	if json.Unmarshal(raw, &i) != nil {
		return ""
	}
	return i.Version
}

// newer reports whether version is newer than the one of this Daemon.
func (o *Ops) newer(version string) bool {
	v, err := releasesign.ParseVersion(version)
	current, cerr := releasesign.ParseVersion(o.cfg.DaemonVersion)
	return err == nil && cerr == nil && releasesign.Compare(v, current) > 0
}

// installerEnded hears that the installer of version ended while this Daemon
// still runs: with an error, it gave up and closed nothing. The version is
// offered again, the failure told, and the synchronisations go on.
func (o *Ops) installerEnded(version string, err error) {
	if err == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.cfg.Logger.Warn("update not installed", "code", CodeUpdateInstallFailed, "version", version)
	f := &o.offer
	f.setFailed(version, o.cfg.CatalogClock.Now()+updateAgain)
	f.mu.Lock()
	f.installed, f.version = "", version
	f.mu.Unlock()
	o.notice.setOffer(version)
	o.setUpdateFailure(&UpdateFailure{Code: CodeUpdateInstallFailed, Version: version})
}

// gaveUp reports whether version could not be installed, or did not start.
func (f *updateOffer) gaveUp(version string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return version != "" && f.failed == version
}

func (f *updateOffer) setManual(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.manual = on
}

// launchWaits reports whether a game of syncsave run waits for a choice.
func (o *Ops) launchWaits() bool {
	o.launchMu.Lock()
	defer o.launchMu.Unlock()
	return len(o.launches) > 0
}

// SetAutoUpdate records whether the desktop application installs its new
// versions by itself while nobody looks at its window.
func (o *Ops) SetAutoUpdate(_ context.Context, on bool) (UpdateState, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return UpdateState{}, err
	}
	if st.ManualUpdates == on {
		st.ManualUpdates = !on
		if err := o.save(st); err != nil {
			return UpdateState{}, err
		}
	}
	o.offer.setManual(!on)
	return o.updateState(), nil
}

// errGameStarted stops the download of a desktop version.
var errGameStarted = errors.New("a game started")

// courteousReader stops the download of a desktop version when a game starts,
// and holds it while a Save is sent or written.
type courteousReader struct {
	r    io.Reader
	o    *Ops
	last time.Time
}

func (c *courteousReader) Read(p []byte) (int, error) {
	if time.Since(c.last) >= time.Second {
		if c.o.notice.plays() || c.o.launchWaits() {
			return 0, errGameStarted
		}
		c.o.mu.Lock()
		c.o.mu.Unlock() // only waits for the operation that holds it
		c.last = time.Now()
	}
	return c.r.Read(p)
}

// keptUpdate reports whether path already holds the file f, whole: an apply
// that a game or an open window stopped does not download it again.
func keptUpdate(path string, f releasesign.File) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	return releasesign.Verify(file, f, io.Discard) == nil
}
