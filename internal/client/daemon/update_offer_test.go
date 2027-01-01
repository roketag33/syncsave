package daemon_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/core/releasesign"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// desktopFixture is the Daemon of the desktop application, on a clock of its
// own.
type desktopFixture struct {
	*releaseFixture
	clk *fakeClock
}

func newDesktopFixture(t *testing.T) *desktopFixture {
	t.Helper()
	f := &desktopFixture{releaseFixture: newReleaseFixture(t), clk: &fakeClock{}}
	f.reopenDesktop()
	return f
}

func (f *desktopFixture) reopenDesktop() {
	f.t.Helper()
	ops, err := daemon.New(daemon.Config{
		StateDir: f.stateDir, GOOS: "windows", Getenv: synthtest.Env(f.appdata),
		Clock: &fakeClock{}, CatalogClock: f.clk, Processes: f.procs.list,
		ReleaseKeys: f.keys, DaemonVersion: f.version, Target: f.target, Packaging: daemon.PackagingDesktop,
		Installer: f.inst, Restart: func() { f.restarts.Add(1) }, HTTPClient: f.httpClient,
		// A PC without Wi-Fi looks for a version all the same.
		NetworkUp: func() bool { return false },
	})
	if err != nil {
		f.t.Fatal(err)
	}
	f.ops = ops
}

// look is one turn of the loop: the update check, when it is due.
func (f *desktopFixture) look() {
	f.t.Helper()
	if err := f.ops.UpdateTick(context.Background()); err != nil {
		f.t.Fatal(err)
	}
}

// play is one turn of the loop with these processes running.
func (f *desktopFixture) play(names ...string) {
	f.t.Helper()
	f.procs.set(names...)
	if err := f.ops.Tick(context.Background()); err != nil {
		f.t.Fatal(err)
	}
}

func (f *desktopFixture) state() daemon.UpdateState {
	f.t.Helper()
	st, err := f.ops.Status(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	if st.Update == nil {
		f.t.Fatal("the status of the desktop application says nothing of its updates")
	}
	return *st.Update
}

func (f *desktopFixture) launches() daemon.LaunchesResult {
	f.t.Helper()
	res, err := f.ops.Launches(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	return res
}

func (f *desktopFixture) alone(opts daemon.UpdateOptions) daemon.UpdateResult {
	f.t.Helper()
	opts.Background = true
	res, err := f.ops.UpdateApplyWith(context.Background(), opts)
	if err != nil {
		f.t.Fatal(err)
	}
	return res
}

func (f *desktopFixture) manifestCalls() int {
	return f.svc.Calls(http.MethodGet, "/v1/releases/manifest")
}

// The desktop application looks for a version at its start, then every 24
// hours, tells it and installs nothing.
func TestDesktopUpdateLooksByItself(t *testing.T) {
	f := newDesktopFixture(t)
	f.svc.SetRelease(nil, nil)
	f.look()
	if n := f.manifestCalls(); n != 1 {
		t.Fatalf("at the start: %d requests, want 1", n)
	}
	if s := f.state(); s != (daemon.UpdateState{Automatic: true}) {
		t.Errorf("nothing published: %+v", s)
	}
	quiet := f.launches().Attention
	f.publish(newRelease("0.3.0"))
	f.clk.advance(24*time.Hour - time.Second)
	f.look()
	if n := f.manifestCalls(); n != 1 {
		t.Fatalf("before 24 h: %d requests", n)
	}
	f.clk.advance(time.Second)
	f.look()
	if n := f.manifestCalls(); n != 2 {
		t.Fatalf("after 24 h: %d requests, want 2", n)
	}
	if s := f.state(); s.AvailableVersion != "0.3.0" || s.Ready {
		t.Errorf("just found: %+v, want 0.3.0, not ready before it is told", s)
	}
	told := f.launches().Attention
	if told == quiet || told == "" {
		t.Error("a new version does not wake the application at rest")
	}
	f.clk.advance(24 * time.Hour)
	f.look()
	if f.launches().Attention != told {
		t.Error("the same version wakes the application again")
	}
	if f.fileCalls() != 0 || f.inst.calls() != 0 {
		t.Error("the Daemon downloaded or installed by itself")
	}
}

// A check that finds no answer says nothing and tries again sooner; a refused
// signature is told as when the player asks.
func TestDesktopUpdateSilentWhenOutOfReach(t *testing.T) {
	f := newDesktopFixture(t)
	env := f.publish(newRelease("0.3.0"))
	f.svc.Down()
	f.look()
	if fl := f.failure(); fl != nil {
		t.Errorf("a Service out of reach is told: %+v", fl)
	}
	f.svc.Up()
	f.clk.advance(daemon.DefaultUpdateRetry - time.Second)
	f.look()
	if s := f.state(); s.AvailableVersion != "" {
		t.Errorf("checked again too early: %+v", s)
	}
	f.clk.advance(time.Second)
	f.look()
	if s := f.state(); s.AvailableVersion != "0.3.0" {
		t.Errorf("not checked again: %+v", s)
	}

	f.svc.SetRelease(tamperEnvelope(t, env, func(m, sig []byte) ([]byte, []byte) {
		sig[0] ^= 1
		return m, sig
	}), nil)
	f.clk.advance(24 * time.Hour)
	f.look()
	if fl := f.failure(); fl == nil || fl.Code != releasesign.CodeInvalidSignature {
		t.Errorf("update_failure = %+v, want a refused signature", fl)
	}
	if s := f.state(); s.AvailableVersion != "" || s.Ready {
		t.Errorf("a version is still offered: %+v", s)
	}
}

// Before the account, nothing is asked; the first look comes with it.
func TestDesktopUpdateLooksOnceThereIsAnAccount(t *testing.T) {
	f := &desktopFixture{releaseFixture: &releaseFixture{fixture: newFixture(t), svc: servicetest.New(t), inst: &fakeInstaller{},
		version: "0.2.0", target: releasesign.TargetLinuxAMD64}, clk: &fakeClock{}}
	f.pub, f.priv = newReleaseKey(t)
	f.keys = releasesign.NewKeySet(f.pub)
	f.publish(newRelease("0.3.0"))
	f.reopenDesktop()
	f.look()
	if n := f.manifestCalls(); n != 0 {
		t.Fatalf("%d requests without an account", n)
	}
	f.enroll(f.svc)
	f.reopenDesktop()
	f.look()
	if s := f.state(); s.AvailableVersion != "0.3.0" {
		t.Errorf("with an account: %+v", s)
	}
}

// While nobody looks, the version installs by itself in two steps, the first
// one keeping the file; the application comes back without a window.
func TestDesktopUpdateAlone(t *testing.T) {
	f := newDesktopFixture(t)
	f.publish(newRelease("0.3.0"))
	f.look()
	if res := f.alone(daemon.UpdateOptions{}); res.State != daemon.UpdateAvailable || f.fileCalls() != 0 {
		t.Fatalf("before it is ready: %+v, %d downloads", res, f.fileCalls())
	}
	f.clk.advance(time.Minute)
	if !f.state().Ready || !f.launches().UpdateReady {
		t.Fatal("not ready once told")
	}
	f.want(f.alone(daemon.UpdateOptions{DownloadOnly: true}), daemon.UpdateAvailable, "", "0.3.0")
	if f.fileCalls() != 1 || f.inst.calls() != 0 {
		t.Fatalf("%d downloads, %d installs, want 1 and 0", f.fileCalls(), f.inst.calls())
	}
	f.want(f.alone(daemon.UpdateOptions{}), daemon.UpdateInstalled, "", "0.3.0")
	if f.fileCalls() != 1 {
		t.Errorf("%d downloads of the same file", f.fileCalls())
	}
	if f.inst.calls() != 1 || !f.inst.requests[0].Background {
		t.Fatalf("installs: %+v, want one in the background", f.inst.requests)
	}
	// Until it is stopped, this Daemon installs nothing twice.
	if s := f.state(); s.AvailableVersion != "" || s.Ready {
		t.Errorf("once installed: %+v", s)
	}
	f.want(f.apply(), daemon.UpdateInstalled, "", "0.3.0")
	if f.inst.calls() != 1 {
		t.Error("installed twice")
	}
}

// A file changed since it was kept is not installed.
func TestDesktopUpdateChecksTheKeptFileAgain(t *testing.T) {
	f := newDesktopFixture(t)
	r := newRelease("0.3.0")
	f.publish(r)
	f.look()
	f.clk.advance(time.Minute)
	f.alone(daemon.UpdateOptions{DownloadOnly: true})
	name := r.name(releasesign.KindDesktop, releasesign.TargetLinuxAMD64)
	left := f.updatesLeft()
	if len(left) != 1 || left[0] != name {
		t.Fatalf("kept: %v", left)
	}
	retroWrite(t, f.stateDir+"/"+daemon.UpdatesDir+"/"+name, []byte("something else"))
	f.want(f.alone(daemon.UpdateOptions{}), daemon.UpdateInstalled, "", "0.3.0")
	if f.fileCalls() != 2 || string(f.inst.contents[0]) != string(r.files[name]) {
		t.Errorf("%d downloads; installed %q", f.fileCalls(), f.inst.contents[0])
	}
}

// The player who turned it off is told, and nothing installs alone; the
// choice outlives the process.
func TestDesktopUpdateTurnedOff(t *testing.T) {
	f := newDesktopFixture(t)
	f.publish(newRelease("0.3.0"))
	if s, err := f.ops.SetAutoUpdate(context.Background(), false); err != nil || s.Automatic {
		t.Fatalf("%+v, %v", s, err)
	}
	f.reopenDesktop()
	f.look()
	f.clk.advance(time.Hour)
	if s := f.state(); s.Automatic || s.Ready || s.AvailableVersion != "0.3.0" {
		t.Errorf("turned off: %+v", s)
	}
	if res := f.alone(daemon.UpdateOptions{}); res.State != daemon.UpdateAvailable || f.fileCalls() != 0 {
		t.Errorf("installed against the choice: %+v", res)
	}
	if s, err := f.ops.SetAutoUpdate(context.Background(), true); err != nil || !s.Automatic || !s.Ready {
		t.Errorf("turned on again: %+v, %v", s, err)
	}
	// The button works either way, and the window comes back.
	f.want(f.apply(), daemon.UpdateInstalled, "", "0.3.0")
	if f.inst.requests[0].Background {
		t.Error("a player who pressed the button gets no window back")
	}
}

// Nothing downloads nor installs during a game; what the player asked goes on
// after it, even with the automatic updates off.
func TestDesktopUpdateWaitsForTheEndOfTheGame(t *testing.T) {
	f := newDesktopFixture(t)
	f.publish(newRelease("0.3.0"))
	if _, err := f.ops.SetAutoUpdate(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	f.look()
	f.play("eden.exe")
	f.want(f.apply(), daemon.UpdatePostponed, daemon.CodeUpdateGameRunning, "0.3.0")
	if s := f.state(); !s.Waiting || s.Ready || s.AvailableVersion != "0.3.0" {
		t.Errorf("during the game: %+v", s)
	}
	if f.fileCalls() != 0 {
		t.Error("downloaded during a game")
	}
	f.play()
	if s := f.state(); !s.Waiting || !s.Ready {
		t.Errorf("after the game: %+v", s)
	}
	f.want(f.alone(daemon.UpdateOptions{}), daemon.UpdateInstalled, "", "0.3.0")
}

// An automatic version waits as well, and says nothing to the player.
func TestDesktopUpdateAloneNeverDuringAGame(t *testing.T) {
	f := newDesktopFixture(t)
	f.publish(newRelease("0.3.0"))
	f.look()
	f.clk.advance(time.Hour)
	f.play("eden.exe")
	if f.launches().UpdateReady {
		t.Error("ready during a game")
	}
	f.alone(daemon.UpdateOptions{})
	// The game started since the last turn of the loop.
	f.play()
	f.procs.set("eden.exe")
	f.want(f.alone(daemon.UpdateOptions{}), daemon.UpdatePostponed, daemon.CodeUpdateGameRunning, "0.3.0")
	if f.fileCalls() != 0 || f.inst.calls() != 0 {
		t.Error("downloaded or installed during a game")
	}
	if s := f.state(); s.Waiting {
		t.Errorf("the player asked nothing: %+v", s)
	}
}

// A game that starts during the download stops the install, and the file
// serves after it.
func TestDesktopUpdateGameDuringTheDownload(t *testing.T) {
	f := newDesktopFixture(t)
	f.publish(newRelease("0.3.0"))
	f.httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if strings.HasPrefix(r.URL.Path, "/v1/releases/files/") {
			f.procs.set("eden.exe")
		}
		return http.DefaultTransport.RoundTrip(r)
	})}
	f.reopenDesktop()
	f.want(f.apply(), daemon.UpdatePostponed, daemon.CodeUpdateGameRunning, "0.3.0")
	if f.inst.calls() != 0 {
		t.Fatal("installed under a game")
	}
	f.play()
	f.want(f.apply(), daemon.UpdateInstalled, "", "0.3.0")
	if f.fileCalls() != 1 {
		t.Errorf("%d downloads, want 1", f.fileCalls())
	}
}

// A cut line is tried again later, not at every look, without a word; a
// failed install is told and not repeated.
func TestDesktopUpdateAloneBacksOff(t *testing.T) {
	f := newDesktopFixture(t)
	f.publish(newRelease("0.3.0"))
	f.look()
	f.clk.advance(time.Minute)
	f.svc.Down()
	f.want(f.alone(daemon.UpdateOptions{}), daemon.UpdateRefused, daemon.CodeUpdateUnreachable, "")
	f.svc.Up()
	if f.failure() != nil {
		t.Errorf("told: %+v", f.failure())
	}
	if s := f.state(); s.Ready || s.AvailableVersion != "0.3.0" {
		t.Errorf("after a cut line: %+v", s)
	}
	f.clk.advance(daemon.DefaultUpdateRetry)
	if !f.state().Ready {
		t.Error("never tried again")
	}
	f.inst.err = context.DeadlineExceeded
	f.want(f.alone(daemon.UpdateOptions{}), daemon.UpdateRefused, daemon.CodeUpdateInstallFailed, "0.3.0")
	if fl := f.failure(); fl == nil || fl.Code != daemon.CodeUpdateInstallFailed {
		t.Errorf("update_failure = %+v", fl)
	}
	f.clk.advance(time.Hour)
	if s := f.state(); s.Ready || s.AvailableVersion != "0.3.0" {
		t.Errorf("after a failed install: %+v", s)
	}
}

// gaveUp checks what a version whose installer gave up leaves: it is told,
// offered, and does not install by itself again before three hours.
func (f *desktopFixture) gaveUp(when string) {
	f.t.Helper()
	told := func() {
		f.t.Helper()
		if fl := f.failure(); fl == nil || fl.Code != daemon.CodeUpdateInstallFailed || fl.Version != "0.3.0" {
			f.t.Errorf("%s: update_failure = %+v", when, fl)
		}
	}
	told()
	f.look()
	told()
	f.clk.advance(3*time.Hour - time.Second)
	if s := f.state(); s.Ready || s.AvailableVersion != "0.3.0" {
		f.t.Errorf("%s, before three hours: %+v", when, s)
	}
	f.clk.advance(time.Second)
	f.play("eden.exe")
	if f.state().Ready {
		f.t.Errorf("%s: ready during a game", when)
	}
	f.play()
	if !f.state().Ready {
		f.t.Errorf("%s: never tried again", when)
	}
}

// The installer of Windows gives up before it closes anything: this Daemon
// hears it, tells it, and goes on.
func TestDesktopUpdateInstallerGivesUp(t *testing.T) {
	f := newDesktopFixture(t)
	f.publish(newRelease("0.3.0"))
	f.look()
	f.clk.advance(time.Minute)
	f.want(f.alone(daemon.UpdateOptions{}), daemon.UpdateInstalled, "", "0.3.0")
	if f.failure() != nil {
		t.Errorf("told too early: %+v", f.failure())
	}
	f.inst.requests[0].Ended(errors.New("exit status 2"))
	f.gaveUp("the installer gave up")
	// The player does not wait.
	f.want(f.apply(), daemon.UpdateInstalled, "", "0.3.0")
	if f.inst.calls() != 2 {
		t.Errorf("%d installs, want 2", f.inst.calls())
	}
}

// The installer stopped the Daemon, then gave up: the same version starts
// again, and knows it.
func TestDesktopUpdateComesBackToTheSameVersion(t *testing.T) {
	f := newDesktopFixture(t)
	f.publish(newRelease("0.3.0"))
	f.want(f.apply(), daemon.UpdateInstalled, "", "0.3.0")
	f.reopenDesktop()
	f.gaveUp("started again")

	// The version installs in the end: nothing is left to tell.
	f.version = "0.3.0"
	f.reopenDesktop()
	f.look()
	if fl := f.failure(); fl != nil {
		t.Errorf("once installed: %+v", fl)
	}
	f.version = "0.2.0"
	f.reopenDesktop()
	if fl := f.failure(); fl != nil {
		t.Errorf("the note outlives the install: %+v", fl)
	}
}

// The loop goes on during a download: a check never waits for it.
func TestDesktopUpdateDownloadDoesNotHoldTheLoop(t *testing.T) {
	f := newDesktopFixture(t)
	f.publish(newRelease("0.3.0"))
	body := &slowBody{reached: make(chan struct{}), release: make(chan struct{})}
	f.httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		resp, err := http.DefaultTransport.RoundTrip(r)
		if err == nil && strings.HasPrefix(r.URL.Path, "/v1/releases/files/") {
			body.ReadCloser = resp.Body
			resp.Body = body
		}
		return resp, err
	})}
	f.reopenDesktop()
	done := make(chan daemon.UpdateResult, 1)
	go func() {
		res, _ := f.ops.UpdateApply(context.Background())
		done <- res
	}()
	<-body.reached
	looked := make(chan struct{})
	go func() {
		_ = f.ops.UpdateTick(context.Background())
		close(looked)
	}()
	select {
	case <-looked:
	case <-time.After(10 * time.Second):
		t.Error("the loop waits for the download")
	}
	if f.launches().UpdateReady {
		t.Error("ready while it downloads")
	}
	close(body.release)
	f.want(<-done, daemon.UpdateInstalled, "", "0.3.0")
}

// The Daemon alone and the console say nothing of it.
func TestUpdateStateIsForTheDesktopOnly(t *testing.T) {
	f := newReleaseFixture(t)
	f.publish(newRelease("0.3.0"))
	f.check()
	st, err := f.ops.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Update != nil {
		t.Errorf("update = %+v", st.Update)
	}
}
