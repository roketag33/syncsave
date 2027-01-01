package daemon

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/roketag33/syncsave/internal/client/procs"
	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/releasesign"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/packaging/cfw/muos"
)

// States of an update check or apply (UpdateResult.State), story 4.1.
const (
	// UpdateUpToDate: the Service publishes this version, or nothing.
	UpdateUpToDate = "up_to_date"
	// UpdateAvailable: a newer version, whose manifest is verified, has a
	// file for this kind and target.
	UpdateAvailable = "available"
	// UpdateInstalled: the newer version is verified and installed; it runs
	// once the Daemon (or the application) restarts.
	UpdateInstalled = "installed"
	// UpdateRefused: the update is refused, Code says why; the version in
	// place is kept.
	UpdateRefused = "refused"
	// UpdateDisabled: no request is made: no distribution key is embedded,
	// or the Device is not enrolled.
	UpdateDisabled = "disabled"
	// UpdatePostponed: a game runs (story 6.4, E06-REQ-71; story 5.4 for
	// the Daemon alone); nothing is installed. On the console, UpdateTick
	// tries again once no game runs; the desktop application asks again by
	// itself (UpdateState.Ready); elsewhere the player does.
	UpdatePostponed = "postponed"
)

// Codes of the update operations, besides those of package releasesign
// (update_invalid_manifest, update_no_trusted_key, update_untrusted_key,
// update_invalid_signature, update_size_mismatch, update_digest_mismatch).
// Each is exposed as it is and never holds a path nor a key (INV-9).
const (
	// CodeUpdateDowngrade: the signed manifest names an older version than
	// the one installed (E04-REQ-33), or the version of this Daemon cannot
	// be read, so that no order can be proven.
	CodeUpdateDowngrade = "update_downgrade"
	// CodeUpdateNoFile: the manifest names no file for the kind and the
	// target of this Daemon, or the Service does not serve it.
	CodeUpdateNoFile = "update_no_file"
	// CodeUpdateUnreachable: the Service could not be reached, answered an
	// error or cut the download.
	CodeUpdateUnreachable = "update_unreachable"
	// CodeUpdateInstallFailed: the verified file could not be kept or
	// installed; the version in place is kept.
	CodeUpdateInstallFailed = "update_install_failed"
	// CodeUpdateInvalidPackage: the verified muOS package lacks its binary
	// or its VERSION, breaks a bound, its VERSION is not the version of the
	// manifest, or its binary is not built for arm64 (story 6.4); nothing is
	// written.
	CodeUpdateInvalidPackage = "update_invalid_package"
	// CodeUpdateGameRunning: a game runs beside the Daemon; the update is
	// postponed (story 6.4, E06-REQ-71).
	CodeUpdateGameRunning = "update_game_running"
	// CodeUpdateAppMisplaced: the application of macOS does not run from an
	// Applications folder (the disk image, the downloads): it cannot be
	// replaced there, and nothing is asked.
	CodeUpdateAppMisplaced = "update_app_misplaced"
)

// DefaultUpdateEvery is the period of the automatic update check of a
// console (story 6.4) and of the desktop application. Assumption, to be confirmed by the user: at the
// start of the Daemon, then every 24 h of its monotonic clock, whatever the
// outcome (a Service out of reach included); keeping the instant across
// restarts would need a clock of the console (INV-16).
const DefaultUpdateEvery = 24 * time.Hour

// UpdatesDir is the folder of the state folder where a verified binary is
// downloaded before it is installed: <name>.part while it is downloaded,
// <name> once its size and SHA-256 match the manifest.
const UpdatesDir = "updates"

// PackagingDesktop is the value of buildinfo.Packaging for the Daemon
// shipped inside the installer of the desktop application.
const PackagingDesktop = "desktop"

// updateDownloadTimeout bounds the download of one binary.
const updateDownloadTimeout = 30 * time.Minute

// UpdateResult is the outcome of an update check or apply.
type UpdateResult struct {
	// State is up_to_date, available, installed, refused, disabled or
	// postponed.
	State string `json:"state"`
	// CurrentVersion is the version of this Daemon.
	CurrentVersion string `json:"current_version"`
	// AvailableVersion is the version of the manifest, once its signature
	// is verified.
	AvailableVersion string `json:"available_version,omitempty"`
	// Kind is the kind of file this Daemon installs: daemon, desktop or
	// muos.
	Kind string `json:"kind"`
	// Target is the target of this Daemon, such as linux-amd64.
	Target string `json:"target"`
	// Code says why the update is refused or disabled.
	Code string `json:"code,omitempty"`
	// RestartRequired is true once a version is installed: a Daemon file
	// runs once the Daemon restarts, which it does by itself; a desktop file
	// runs once the application restarts.
	RestartRequired bool `json:"restart_required"`
	// DownloadURL is the short address of the download page of the Service
	// this Device is linked to (story 5.4): the Decky plugin shows it, since
	// Decky alone can replace the plugin. Empty before enrolment.
	DownloadURL string `json:"download_url,omitempty"`
}

// UpdateProgress is the download in progress of an update (story 5.4).
type UpdateProgress struct {
	Version       string `json:"version"`
	ReceivedBytes int64  `json:"received_bytes"`
	SizeBytes     int64  `json:"size_bytes"`
}

// updateDownload counts the bytes of a download; Status reads it while the
// download goes on, outside the lock of the operations.
type updateDownload struct {
	version  string
	size     int64
	received atomic.Int64
}

// countingReader adds the bytes read from r to n.
type countingReader struct {
	r io.Reader
	n *atomic.Int64
}

func (c countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n.Add(int64(n))
	return n, err
}

// updateProgress is the download in progress, nil when there is none.
func (o *Ops) updateProgress() *UpdateProgress {
	d := o.updateDownload.Load()
	if d == nil {
		return nil
	}
	return &UpdateProgress{Version: d.version, ReceivedBytes: min(d.received.Load(), d.size), SizeBytes: d.size}
}

// UpdateFailure is the last refused update check or apply of this process
// (INV-9), reported by Status until a check or an apply succeeds.
type UpdateFailure struct {
	Code string `json:"code"`
	// Version is the version of the refused manifest, when its signature
	// was verified.
	Version string `json:"version,omitempty"`
}

// InstallRequest is a verified file to install.
type InstallRequest struct {
	Kind    string
	Target  string
	Version string
	Name    string
	// Path is the verified file, in the updates folder of the state folder.
	Path string
	// Background: the desktop application starts again without a window.
	Background bool
	// Ended is told how an installer that runs apart ended, when this Daemon
	// is still there to hear it: on Windows, an error says that it gave up
	// before it closed anything.
	Ended func(error)
}

// Installer installs a verified file. Ops calls it under its lock, so
// never during an upload nor a write of a Save (E04-REQ-36, INV-3); it
// touches neither the state folder nor any save folder.
type Installer interface {
	Install(ctx context.Context, req InstallRequest) error
}

// targetOf returns the target of a GOOS and a GOARCH, "" when the
// distribution has none.
func targetOf(goos, goarch string) string {
	switch goos + "/" + goarch {
	case "windows/amd64":
		return releasesign.TargetWindowsAMD64
	case "linux/amd64":
		return releasesign.TargetLinuxAMD64
	case "linux/arm64":
		return releasesign.TargetLinuxARM64
	case "linux/arm":
		return releasesign.TargetLinuxARMv7
	case "darwin/arm64", "darwin/amd64":
		return releasesign.TargetDarwinUniversal
	}
	return ""
}

// defaultTarget is the target of this binary.
func defaultTarget() string { return targetOf(runtime.GOOS, runtime.GOARCH) }

// updateKind is the kind of file this Daemon installs: desktop for the
// Daemon of the desktop application, muos for the Daemon of the muOS
// package (story 6.4: the package sets SYNCSAVE_APP_DIR, so that a package
// installed by hand updates too), daemon otherwise.
func (o *Ops) updateKind() string {
	switch {
	case o.cfg.Packaging == PackagingDesktop:
		return releasesign.KindDesktop
	case o.cfg.Packaging == PackagingAndroid:
		return releasesign.KindAndroid
	case o.cfg.AppDir != "":
		return releasesign.KindMuOS
	}
	return releasesign.KindDaemon
}

// gameRunning reports, under the lock, whether the emulator of an Adapter
// of the catalogue in use runs. A process list that cannot be read counts
// as a game running (story 6.4, E06-REQ-71).
func (o *Ops) gameRunning() bool {
	for program := range o.opened {
		if o.justOpened(program) {
			return true
		}
	}
	set, err := o.cfg.Processes()
	if err != nil {
		return true
	}
	for _, a := range o.cat.Adapters {
		for _, n := range a.Processes[o.cfg.GOOS] {
			if procs.Has(set, n) {
				return true
			}
		}
	}
	return false
}

// gameRunningNow is gameRunning taking the lock.
func (o *Ops) gameRunningNow() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.gameRunning()
}

// postpone turns res into a postponed update and records it.
func (o *Ops) postpone(res UpdateResult) UpdateResult {
	res.State, res.Code = UpdatePostponed, CodeUpdateGameRunning
	o.cfg.Logger.Info("update postponed while a game runs", "version", res.AvailableVersion, "kind", res.Kind)
	return res
}

// updatePlan is a newer verified version to download.
type updatePlan struct {
	client  *service.Client
	file    releasesign.File
	version string
}

// UpdateCheck asks the Service for the signed manifest of the client
// binaries and tells whether a newer version is available for this Daemon
// (E04-REQ-31 to E04-REQ-34). Without an embedded distribution key, or
// before enrolment, it asks nothing. The request runs outside the lock of
// the operations. A refusal is a result, kept for Status, not an error.
func (o *Ops) UpdateCheck(ctx context.Context) (UpdateResult, error) {
	o.updateMu.Lock()
	defer o.updateMu.Unlock()
	res, _, err := o.checkUpdate(ctx)
	if err != nil {
		return res, err
	}
	o.recordUpdate(res)
	return res, nil
}

// UpdateApply checks again, then downloads the binary of a newer version
// into the updates folder, verifies its size and its SHA-256, and installs
// it under the lock of the operations: it waits for the end of any upload
// or write of a Save (E04-REQ-36, INV-3). A refused binary is removed and
// never installed; the version in place stays as it was. Once installed,
// Config.Restart is called.
func (o *Ops) UpdateApply(ctx context.Context) (UpdateResult, error) {
	return o.UpdateApplyWith(ctx, UpdateOptions{})
}

// UpdateApplyWith is UpdateApply with what the desktop application asks when
// nobody pressed the button.
func (o *Ops) UpdateApplyWith(ctx context.Context, opts UpdateOptions) (UpdateResult, error) {
	o.updateMu.Lock()
	defer o.updateMu.Unlock()
	if opts.Background {
		if s := o.updateState(); !o.isDesktop() || !s.Ready {
			res := UpdateResult{State: UpdateUpToDate, CurrentVersion: o.cfg.DaemonVersion, Kind: o.updateKind(), Target: o.cfg.Target}
			if s.AvailableVersion != "" {
				res.State, res.AvailableVersion = UpdateAvailable, s.AvailableVersion
			}
			return res, nil
		}
	}
	o.offer.run(true)
	defer o.offer.run(false)
	record := func(res UpdateResult) { o.recordUpdateOf(res, opts.Background) }
	res, plan, err := o.checkUpdate(ctx)
	if err != nil {
		return res, err
	}
	if plan == nil {
		record(res)
		return res, nil
	}
	muOS, desktop := res.Kind == releasesign.KindMuOS, res.Kind == releasesign.KindDesktop
	if desktop && o.updateLeft(res.AvailableVersion) {
		// Installed already: this Daemon is about to be stopped.
		res.State, res.RestartRequired = UpdateInstalled, true
		return res, nil
	}
	// Story 6.4, E06-REQ-71: nothing is downloaded while a game runs. Story
	// 5.4, E05-REQ-73: nor by the Daemon alone, which would restart under the
	// game; nor by the desktop application, which would close and open.
	if o.gameRunningNow() || (desktop && o.launchWaits()) {
		res = o.postpone(res)
		record(res)
		return res, nil
	}
	path, code := o.downloadUpdate(ctx, plan, desktop)
	if code == CodeUpdateGameRunning {
		res = o.postpone(res)
		record(res)
		return res, nil
	}
	if code != "" {
		res.State, res.Code = UpdateRefused, code
		record(res)
		return res, nil
	}
	if opts.DownloadOnly {
		record(res)
		return res, nil
	}

	o.mu.Lock()
	if o.gameRunning() || (desktop && o.launchWaits()) {
		// A game started during the download: nothing is installed. The
		// desktop application, which goes on by itself, keeps the file.
		o.mu.Unlock()
		if !desktop {
			_ = os.Remove(path)
		}
		res = o.postpone(res)
		record(res)
		return res, nil
	}
	o.updatePending = false
	apart := desktop && o.cfg.GOOS == "windows"
	if apart {
		o.noteInstalling(res.AvailableVersion)
	}
	err = o.cfg.Installer.Install(ctx, InstallRequest{
		Kind: res.Kind, Target: res.Target, Version: res.AvailableVersion, Name: plan.file.Name, Path: path,
		Background: opts.Background, Ended: func(err error) { o.installerEnded(res.AvailableVersion, err) },
	})
	if err != nil {
		if apart {
			o.forgetInstalling()
		}
		res.State, res.Code = UpdateRefused, CodeUpdateInstallFailed
		if errors.Is(err, muos.ErrInvalidPackage) {
			res.Code = CodeUpdateInvalidPackage
		}
		o.setUpdateFailure(&UpdateFailure{Code: res.Code, Version: res.AvailableVersion})
		o.offered(res, opts.Background)
		o.mu.Unlock()
		_ = os.Remove(path)
		o.cfg.Logger.Warn("update not installed", "code", res.Code, "version", res.AvailableVersion, "kind", res.Kind)
		return res, nil
	}
	res.State, res.RestartRequired = UpdateInstalled, true
	o.setUpdateFailure(nil)
	// Before the lock goes: no synchronisation starts under the installer.
	o.offered(res, opts.Background)
	o.mu.Unlock()
	o.cfg.Logger.Info("update installed", "version", res.AvailableVersion, "kind", res.Kind, "target", res.Target)
	// Only a Daemon that replaced its own executable restarts: systemd
	// (Restart=always) or its supervisor runs the new binary. A desktop
	// update changes the application around it: the NSIS installer stops
	// this Daemon itself and relaunches the application (/R), and the
	// application restarts by itself once its AppImage was replaced
	// (apps/desktop/src-tauri/src/appimage.rs); restarting now would only
	// relaunch the old Daemon of the AppImage still mounted. The
	// Daemon of a muOS package has no supervisor: it runs the installed
	// binary itself once it stopped (story 6.4).
	if res.Kind == releasesign.KindDaemon || muOS {
		o.cfg.Restart()
	}
	return res, nil
}

// checkUpdate asks the Service for the manifest and judges it. plan is set
// when a newer version has a file for this Daemon; err is a local failure.
func (o *Ops) checkUpdate(ctx context.Context) (UpdateResult, *updatePlan, error) {
	res := UpdateResult{CurrentVersion: o.cfg.DaemonVersion, Kind: o.updateKind(), Target: o.cfg.Target}
	if o.cfg.ReleaseKeys.Len() == 0 {
		// E04-REQ-34: no key, no request.
		res.State, res.Code = UpdateDisabled, releasesign.CodeNoTrustedKey
		return res, nil, nil
	}
	if p, ok := o.cfg.Installer.(interface{ Misplaced() bool }); ok && res.Kind == releasesign.KindDesktop && p.Misplaced() {
		res.State, res.Code = UpdateDisabled, CodeUpdateAppMisplaced
		return res, nil, nil
	}
	client, err := o.releaseClient()
	if err != nil {
		return res, nil, err
	}
	if client == nil {
		res.State, res.Code = UpdateDisabled, CodeNotEnrolled
		return res, nil, nil
	}
	res.DownloadURL = client.BaseURL() + "/download"
	env, err := client.ReleaseManifest(ctx)
	var pe *service.ProblemError
	switch {
	case errors.As(err, &pe) && pe.Status == http.StatusNotFound && pe.Problem.Code == protocol.CodeReleaseNotFound:
		// Nothing is published. Any other 404 (a proxy, a wrong address, a
		// Service older than the distribution) is a failure the player sees
		// (INV-9), not an absence of update.
		res.State = UpdateUpToDate
		return res, nil, nil
	case err != nil:
		res.State, res.Code = UpdateRefused, CodeUpdateUnreachable
		return res, nil, nil
	}
	// The signature is verified before anything of the manifest is read.
	checked, err := releasesign.Check(env, o.cfg.ReleaseKeys)
	if err != nil {
		code := releasesign.CodeOf(err)
		if code == "" {
			code = releasesign.CodeInvalidManifest
		}
		res.State, res.Code = UpdateRefused, code
		o.cfg.Logger.Warn("update manifest refused", "code", code)
		return res, nil, nil
	}
	m := checked.Manifest
	res.AvailableVersion = m.Version
	// INV-16: the version of the manifest alone orders the releases.
	current, err := releasesign.ParseVersion(o.cfg.DaemonVersion)
	if err != nil {
		res.State, res.Code = UpdateRefused, CodeUpdateDowngrade
		return res, nil, nil
	}
	next, err := releasesign.ParseVersion(m.Version)
	if err != nil {
		res.State, res.Code = UpdateRefused, releasesign.CodeInvalidManifest
		return res, nil, nil
	}
	switch c := releasesign.Compare(next, current); {
	case c < 0:
		res.State, res.Code = UpdateRefused, CodeUpdateDowngrade
		o.cfg.Logger.Warn("update manifest refused", "code", CodeUpdateDowngrade, "version", m.Version)
		return res, nil, nil
	case c == 0:
		// A manifest of the installed version, replayed or not: nothing to
		// install.
		res.State = UpdateUpToDate
		return res, nil, nil
	}
	f, ok := m.Lookup(res.Kind, res.Target)
	if !ok || res.Target == "" {
		res.State, res.Code = UpdateRefused, CodeUpdateNoFile
		return res, nil, nil
	}
	res.State = UpdateAvailable
	return res, &updatePlan{client: client, file: f, version: m.Version}, nil
}

// releaseClient returns, under the lock, an anonymous client of the Service
// the Device is enrolled with: the release routes take no token. It is nil
// before enrolment.
func (o *Ops) releaseClient() (*service.Client, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return nil, err
	}
	if !st.Enrolled() {
		return nil, nil
	}
	c, err := service.NewAnonymous(st.ServerURL, o.cfg.HTTPClient)
	if err != nil {
		return nil, err
	}
	c.CallTimeout = o.cfg.ServiceTimeout
	c.OnServiceTime = o.noteServiceTime
	return c, nil
}

// downloadUpdate downloads the file of plan into the updates folder,
// reading its size plus one byte at most, and keeps it under its name only
// when its size and its SHA-256 match the manifest. It returns the path of
// the verified file, or the code of the refusal; a partial or refused file
// is removed. courteous (the desktop application): a whole file already there
// serves again, a game that starts stops the download
// (CodeUpdateGameRunning), and a Save being sent or written holds it.
func (o *Ops) downloadUpdate(ctx context.Context, plan *updatePlan, courteous bool) (string, string) {
	dir := filepath.Join(o.cfg.StateDir, UpdatesDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		o.cfg.Logger.Warn("the updates folder cannot be created", "code", CodeUpdateInstallFailed)
		return "", CodeUpdateInstallFailed
	}
	final := filepath.Join(dir, plan.file.Name)
	if courteous && keptUpdate(final, plan.file) {
		return final, ""
	}
	clearUpdates(dir)
	part := final + ".part"

	ctx, cancel := context.WithTimeout(ctx, updateDownloadTimeout)
	defer cancel()
	body, err := plan.client.ReleaseFile(ctx, plan.file.Name, plan.file.Size+1)
	var pe *service.ProblemError
	switch {
	case errors.Is(err, service.ErrBlobTooLarge):
		return "", releasesign.CodeSizeMismatch
	case errors.As(err, &pe) && pe.Status == 404:
		return "", CodeUpdateNoFile
	case err != nil:
		return "", CodeUpdateUnreachable
	}
	defer body.Close()
	f, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		o.cfg.Logger.Warn("the downloaded update cannot be written", "code", CodeUpdateInstallFailed)
		return "", CodeUpdateInstallFailed
	}
	progress := &updateDownload{version: plan.version, size: plan.file.Size}
	o.updateDownload.Store(progress)
	defer o.updateDownload.Store(nil)
	var src io.Reader = countingReader{r: body, n: &progress.received}
	if courteous {
		src = &courteousReader{r: src, o: o, last: time.Now()}
	}
	verr := releasesign.Verify(src, plan.file, f)
	serr := f.Sync()
	cerr := f.Close()
	if verr != nil {
		_ = os.Remove(part)
		code := releasesign.CodeOf(verr)
		switch {
		case code != "":
		case errors.Is(verr, errGameStarted):
			return "", CodeUpdateGameRunning
		case errors.Is(verr, service.ErrBlobTooLarge):
			code = releasesign.CodeSizeMismatch
		default:
			code = CodeUpdateUnreachable
		}
		o.cfg.Logger.Warn("downloaded update refused", "code", code, "file", plan.file.Name)
		return "", code
	}
	if serr != nil || cerr != nil {
		_ = os.Remove(part)
		return "", CodeUpdateInstallFailed
	}
	if err := os.Rename(part, final); err != nil {
		_ = os.Remove(part)
		return "", CodeUpdateInstallFailed
	}
	return final, ""
}

// clearUpdates removes what an earlier update left in the updates folder:
// partial downloads, a refused file, an installer already run. A file still
// in use (an installer still running on Windows) stays until the next time.
func clearUpdates(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		_ = os.RemoveAll(filepath.Join(dir, e.Name()))
	}
}

// recordUpdate keeps, under the lock, the last refusal for Status (INV-9):
// a refusal replaces it, a success clears it, a disabled check leaves it.
func (o *Ops) recordUpdate(res UpdateResult) { o.recordUpdateOf(res, false) }

// recordUpdateOf is recordUpdate; background: the player asked nothing, and
// hears nothing of a check that did not find its answer.
func (o *Ops) recordUpdateOf(res UpdateResult, background bool) {
	o.offered(res, background)
	o.mu.Lock()
	defer o.mu.Unlock()
	switch res.State {
	case UpdateRefused:
		if background && missed(res.Code) {
			break
		}
		o.setUpdateFailure(&UpdateFailure{Code: res.Code, Version: res.AvailableVersion})
	case UpdateUpToDate, UpdateAvailable, UpdateInstalled:
		o.setUpdateFailure(nil)
		if res.State == UpdateAvailable && o.offer.gaveUp(res.AvailableVersion) {
			// It came back to this version: that stays told.
			o.setUpdateFailure(&UpdateFailure{Code: CodeUpdateInstallFailed, Version: res.AvailableVersion})
		}
	}
	// Story 6.4: a postponed update waits for the first UpdateTick without
	// a game; a postponement is not a refusal and leaves the last one.
	switch res.State {
	case UpdatePostponed:
		o.updatePending = true
	case UpdateRefused, UpdateUpToDate, UpdateInstalled:
		o.updatePending = false
	}
}

// updateTickDesktop looks for a newer version for the desktop application: at
// the first call of the process, then every UpdateEvery, or UpdateRetry after a
// Service out of reach. It installs nothing: see update_offer.go. It never
// waits for an apply in progress, which may last as long as a download.
func (o *Ops) updateTickDesktop(ctx context.Context) error {
	now := o.cfg.CatalogClock.Now()
	o.mu.Lock()
	due := !o.updateChecked || now-o.updateLast >= o.updateWait
	o.mu.Unlock()
	if !due || !o.updateMu.TryLock() {
		return nil
	}
	defer o.updateMu.Unlock()
	res, _, err := o.checkUpdate(ctx)
	o.mu.Lock()
	// Before enrolment, checked again at the next call, as on the console.
	o.updateChecked = err != nil || res.State != UpdateDisabled
	o.updateLast, o.updateWait = now, o.cfg.UpdateEvery
	if err != nil || res.Code == CodeUpdateUnreachable {
		o.updateWait = o.cfg.UpdateRetry
	}
	o.mu.Unlock()
	if err != nil {
		return err
	}
	o.recordUpdateOf(res, true)
	return nil
}

// UpdateTick runs the automatic update of a muOS console (story 6.4) when
// it is due: at the first call of the process, then every UpdateEvery on
// Config.CatalogClock, a monotonic clock that never reads a date (INV-16),
// whatever the outcome, a Service out of reach included (at most once a
// day, besides the check at start); an update postponed while a game
// ran goes again at the first call without a game. It runs only while the
// network is up. The Daemon of the desktop application only looks for a
// version (updateTickDesktop); the Daemon alone updates when the player asks.
// Without a distribution key it asks nothing (E04-REQ-34). Refusals are kept for Status (INV-9);
// errors are local failures.
func (o *Ops) UpdateTick(ctx context.Context) error {
	if o.cfg.ReleaseKeys.Len() == 0 {
		return nil
	}
	if o.isDesktop() {
		return o.updateTickDesktop(ctx)
	}
	if o.updateKind() != releasesign.KindMuOS {
		return nil
	}
	if o.cfg.NetworkUp != nil && !o.cfg.NetworkUp() {
		return nil
	}
	o.mu.Lock()
	now := o.cfg.CatalogClock.Now()
	var due bool
	switch {
	case o.updatePending:
		due = !o.gameRunning()
	case !o.updateChecked:
		due = true
	default:
		due = now-o.updateLast >= o.cfg.UpdateEvery
	}
	if due {
		o.updateChecked, o.updateLast = true, now
	}
	o.mu.Unlock()
	if !due {
		return nil
	}
	res, err := o.UpdateApply(ctx)
	if err == nil && res.State == UpdateDisabled {
		// Before enrolment: checked again at the next call, so that a
		// console linked later does not wait a whole period.
		o.mu.Lock()
		o.updateChecked = false
		o.mu.Unlock()
	}
	return err
}

// setUpdateFailure keeps the last refusal, or none; call it under the lock.
func (o *Ops) setUpdateFailure(f *UpdateFailure) {
	o.updateFailure = f
	o.notice.setUpdate(f)
}

// updateFailureCopy returns a copy of the last refusal; call it under the
// lock.
func (o *Ops) updateFailureCopy() *UpdateFailure {
	if o.updateFailure == nil {
		return nil
	}
	f := *o.updateFailure
	return &f
}

// errUnsupportedInstall is returned for a kind or a system the installer
// of the system does not handle.
func errUnsupportedInstall(kind, goos string) error {
	return fmt.Errorf("no installer for a %s file on %s", kind, goos)
}
