package daemon_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/core/releasesign"
)

// Story 5.4: what the Decky plugin needs from the Daemon alone.

// E05-REQ-73: the Daemon alone (the one of the Steam Deck) installs nothing
// while an emulator runs, and does not try again by itself: the player asks
// again. The desktop application keeps the rule of story 4.1.
func TestE05UpdateWaitsForTheGame(t *testing.T) {
	f := newReleaseFixture(t)
	f.publish(newRelease("0.3.0"))

	f.procs.set("eden.exe")
	f.want(f.apply(), daemon.UpdatePostponed, daemon.CodeUpdateGameRunning, "0.3.0")
	f.procs.fail(errors.New("unreadable"))
	f.want(f.apply(), daemon.UpdatePostponed, daemon.CodeUpdateGameRunning, "0.3.0")
	f.procs.fail(nil)
	if n := f.fileCalls(); n != 0 {
		t.Errorf("%d downloads while a game runs", n)
	}
	if f.failure() != nil {
		t.Errorf("a postponement is shown as a refusal: %+v", f.failure())
	}

	f.procs.set()
	if err := f.ops.UpdateTick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.inst.calls() != 0 || f.restarts.Load() != 0 {
		t.Fatal("the Daemon alone updated without the player")
	}
	f.want(f.apply(), daemon.UpdateInstalled, "", "0.3.0")

	desktop := newReleaseFixture(t)
	desktop.packaging = daemon.PackagingDesktop
	desktop.open()
	desktop.publish(newRelease("0.3.0"))
	desktop.procs.set("eden.exe")
	desktop.want(desktop.apply(), daemon.UpdatePostponed, daemon.CodeUpdateGameRunning, "0.3.0")
}

// E05-REQ-73: a game that starts during the download stops the install.
func TestE05UpdateGameStartedDuringTheDownload(t *testing.T) {
	f := newReleaseFixture(t)
	f.publish(newRelease("0.3.0"))
	f.httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if strings.HasPrefix(r.URL.Path, "/v1/releases/files/") {
			f.procs.set("eden.exe")
		}
		return http.DefaultTransport.RoundTrip(r)
	})}
	f.open()
	f.want(f.apply(), daemon.UpdatePostponed, daemon.CodeUpdateGameRunning, "0.3.0")
	if f.inst.calls() != 0 || f.restarts.Load() != 0 {
		t.Fatal("installed under a game")
	}
	if left := f.updatesLeft(); len(left) != 0 {
		t.Errorf("the download is left behind: %v", left)
	}
}

// slowBody stops in the middle of a download until release is closed.
type slowBody struct {
	io.ReadCloser
	first   bool
	reached chan struct{}
	release chan struct{}
}

func (b *slowBody) Read(p []byte) (int, error) {
	if !b.first {
		b.first = true
		return b.ReadCloser.Read(p[:min(len(p), 10)])
	}
	select {
	case <-b.reached:
	default:
		close(b.reached)
	}
	<-b.release
	return b.ReadCloser.Read(p)
}

// E05-REQ-71: the status tells the version of the Daemon and how far the
// download is, during the download only; the results give the short address
// of the download page.
func TestE05UpdateProgressAndAddress(t *testing.T) {
	f := newReleaseFixture(t)
	r := newRelease("0.3.0")
	f.publish(r)
	reached, release := make(chan struct{}), make(chan struct{})
	f.httpClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		resp, err := http.DefaultTransport.RoundTrip(req)
		if err == nil && strings.HasPrefix(req.URL.Path, "/v1/releases/files/") {
			resp.Body = &slowBody{ReadCloser: resp.Body, reached: reached, release: release}
		}
		return resp, err
	})}
	f.open()
	status := func() daemon.StatusResult {
		t.Helper()
		st, err := f.ops.Status(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	if st := status(); st.DaemonVersion != "0.2.0" || st.UpdateProgress != nil {
		t.Errorf("status before: version %q, progress %+v", st.DaemonVersion, st.UpdateProgress)
	}

	done := make(chan daemon.UpdateResult, 1)
	go func() {
		res, err := f.ops.UpdateApply(context.Background())
		if err != nil {
			t.Error(err)
		}
		done <- res
	}()
	<-reached
	st := status()
	close(release)
	size := int64(len(r.files[r.name(releasesign.KindDaemon, releasesign.TargetLinuxAMD64)]))
	if p := st.UpdateProgress; p == nil || p.Version != "0.3.0" || p.SizeBytes != size || p.ReceivedBytes <= 0 || p.ReceivedBytes >= size {
		t.Errorf("progress during the download = %+v, size %d", p, size)
	}
	res := <-done
	f.want(res, daemon.UpdateInstalled, "", "0.3.0")
	if want := f.svc.URL + "/download"; res.DownloadURL != want {
		t.Errorf("download_url = %q, want %q", res.DownloadURL, want)
	}
	if st := status(); st.UpdateProgress != nil {
		t.Errorf("progress after the download = %+v", st.UpdateProgress)
	}
}
