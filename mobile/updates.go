package mobile

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/core/releasesign"
)

// What Updater.Install answers.
const (
	// UpdateDone: Android installed the APK. It ends this process, so that
	// the answer seldom comes.
	UpdateDone = ""
	// UpdateLater: not now, and nothing went wrong: a game may run, or the
	// player said no.
	UpdateLater = "later"
	// ProblemUpdate: the update did not go through; the application stays as
	// it is. Also a message key.
	ProblemUpdate = "android.update.failed"
	// ProblemUpdateSpace: Android lacks room. Also a message key.
	ProblemUpdateSpace = "android.update.no_space"
	// ProblemUpdateKey: the APK does not carry the key of this application,
	// or Android forbids it. Also a message key.
	ProblemUpdateKey = "android.update.refused"
)

// Updater gives a verified APK to Android and waits for its answer: one of
// the values above. The Core calls it under the lock of its operations: no
// save is written nor sent until it answers (E10-REQ-71, INV-3).
type Updater interface {
	Install(path, version string) string
}

// installer is the daemon.Installer of the application.
type installer struct {
	updater Updater
	said    string
}

var errNotInstalled = errors.New("mobile: Android did not install the update")

func (i *installer) Install(_ context.Context, req daemon.InstallRequest) error {
	if i.updater == nil {
		i.said = ProblemUpdate
		return errNotInstalled
	}
	if i.said = i.updater.Install(req.Path, req.Version); i.said != UpdateDone {
		return errNotInstalled
	}
	return nil
}

// updateKeys returns the distribution keys c trusts: none for a build that
// does not update itself, which then never asks the Service.
func updateKeys(c *AppConfig) (*releasesign.KeySet, error) {
	switch {
	case !c.Updates:
		return &releasesign.KeySet{}, nil
	case c.ReleaseKeys != "":
		return releasesign.ParseKeys([]byte(c.ReleaseKeys))
	}
	return releasesign.EmbeddedKeys()
}

// Update is what the application knows of a newer version.
type Update struct {
	// Version is the newer version, "" when there is none.
	Version string
	// Later is true when nothing was installed and nothing went wrong.
	Later bool
	// Problem is a message key, "" when none.
	Problem string
}

func (a *App) update(res daemon.UpdateResult, err error) *Update {
	out := &Update{}
	switch {
	case err != nil:
		out.Problem = ProblemUpdate
	case res.State == daemon.UpdateAvailable:
		out.Version = res.AvailableVersion
	case res.State != daemon.UpdateRefused:
	case res.Code == daemon.CodeUpdateUnreachable:
		out.Problem = ProblemOffline
	case res.Code == daemon.CodeUpdateNoFile || res.Code == daemon.CodeUpdateDowngrade:
		// Nothing newer for Android: a version whose APK is not published
		// yet, or an older one, which is never installed.
	default:
		out.Problem = ProblemUpdate
	}
	return out
}

// updating returns the context of a check or of a download, which only
// InterruptUpdate gives up: they run beside the other operations.
func (a *App) updating() (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.cancelUpdate = cancel
	a.mu.Unlock()
	return ctx, cancel
}

// CheckUpdate asks the Service whether a newer version exists. Its manifest
// counts only when signed by a distribution key. It may run beside the other
// operations.
func (a *App) CheckUpdate() *Update {
	ctx, done := a.updating()
	defer done()
	ctx, stop := context.WithTimeout(ctx, callLimit)
	defer stop()
	return a.update(a.ops.UpdateCheck(ctx))
}

// ApplyUpdate downloads the newer version, verifies its size and its
// SHA-256, then gives it to u. It may run beside the other operations, which
// wait while u works.
func (a *App) ApplyUpdate(u Updater) *Update {
	ctx, done := a.updating()
	defer done()
	a.applying.Lock()
	defer a.applying.Unlock()
	a.installer.updater, a.installer.said = u, ""
	res, err := a.ops.UpdateApply(ctx)
	out := a.update(res, err)
	if err == nil && res.Code == daemon.CodeUpdateInstallFailed {
		out.Problem = ProblemUpdate
		switch a.installer.said {
		case "":
			// The file could not even be kept: the storage of the console is
			// full, more often than not.
			out.Problem = ProblemUpdateSpace
		case UpdateLater:
			out.Later, out.Problem = true, ""
		default:
			out.Problem = a.installer.said
		}
	}
	return out
}

// InterruptUpdate gives up the check or the download in progress. What Android
// already received goes on.
func (a *App) InterruptUpdate() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancelUpdate != nil {
		a.cancelUpdate()
	}
}

// UpdatePercent is the progress of the download, -1 when there is none.
func (a *App) UpdatePercent() int64 {
	p := a.ops.UpdateProgress()
	if p == nil || p.SizeBytes <= 0 {
		return -1
	}
	return p.ReceivedBytes * 100 / p.SizeBytes
}

// forgetUpdate removes the APK of an update done: Android ends the process
// before the Core can.
func forgetUpdate(stateDir string) {
	_ = os.RemoveAll(filepath.Join(stateDir, daemon.UpdatesDir))
}
