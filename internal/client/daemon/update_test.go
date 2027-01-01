package daemon_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/macapp"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/core/releasesign"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// fakeInstaller records the files it is asked to install, with their
// content at that moment.
type fakeInstaller struct {
	mu       sync.Mutex
	requests []daemon.InstallRequest
	contents [][]byte
	err      error
}

func (i *fakeInstaller) Install(_ context.Context, req daemon.InstallRequest) error {
	data, err := os.ReadFile(req.Path)
	i.mu.Lock()
	defer i.mu.Unlock()
	if err != nil {
		return err
	}
	i.requests = append(i.requests, req)
	i.contents = append(i.contents, data)
	return i.err
}

func (i *fakeInstaller) calls() int {
	i.mu.Lock()
	defer i.mu.Unlock()
	return len(i.requests)
}

// releaseFixture is an enrolled fixture with a fake Service that serves
// releases, a distribution key made in memory and a Daemon of version
// 0.2.0 on linux-amd64 whose installer is recorded. No private key is in
// the repository.
type releaseFixture struct {
	*fixture
	svc      *servicetest.Service
	pub      ed25519.PublicKey
	priv     ed25519.PrivateKey
	inst     *fakeInstaller
	restarts atomic.Int32
	// version, target, packaging, keys, installer and httpClient go to the
	// next open (nil installer: inst; nil httpClient: the default).
	version    string
	target     string
	packaging  string
	keys       *releasesign.KeySet
	installer  daemon.Installer
	httpClient *http.Client
}

func newReleaseFixture(t *testing.T) *releaseFixture {
	t.Helper()
	f := &releaseFixture{fixture: newFixture(t), svc: servicetest.New(t), inst: &fakeInstaller{},
		version: "0.2.0", target: releasesign.TargetLinuxAMD64}
	f.pub, f.priv = newReleaseKey(t)
	f.keys = releasesign.NewKeySet(f.pub)
	f.enroll(f.svc)
	f.open()
	return f
}

func newReleaseKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

// open starts the operations again with the release settings of f.
func (f *releaseFixture) open() {
	f.t.Helper()
	inst := f.installer
	if inst == nil {
		inst = f.inst
	}
	ops, err := daemon.New(daemon.Config{
		StateDir: f.stateDir, GOOS: "windows", Getenv: synthtest.Env(f.appdata),
		Clock: &fakeClock{}, Processes: f.procs.list,
		ReleaseKeys: f.keys, DaemonVersion: f.version, Target: f.target, Packaging: f.packaging,
		Installer: inst, Restart: func() { f.restarts.Add(1) }, HTTPClient: f.httpClient,
	})
	if err != nil {
		f.t.Fatal(err)
	}
	f.ops = ops
}

// binary is a synthetic binary of a version, kind and target.
func binary(version, kind, target string) []byte {
	return []byte("synthetic syncsave " + version + " " + kind + " " + target + strings.Repeat(".", 200))
}

func fileOf(kind, target, name string, data []byte) releasesign.File {
	sum := sha256.Sum256(data)
	return releasesign.File{Kind: kind, Target: target, Name: name, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}
}

// release is a manifest and the files it names.
type release struct {
	manifest releasesign.Manifest
	files    map[string][]byte
}

// newRelease names a daemon file for linux-amd64 and windows-amd64 and a
// desktop file for linux-amd64.
func newRelease(version string) release {
	r := release{manifest: releasesign.Manifest{Format: releasesign.ManifestFormat, Version: version}, files: map[string][]byte{}}
	for _, ft := range [][2]string{
		{releasesign.KindDaemon, releasesign.TargetLinuxAMD64},
		{releasesign.KindDaemon, releasesign.TargetWindowsAMD64},
		{releasesign.KindDesktop, releasesign.TargetLinuxAMD64},
	} {
		name := "syncsave-" + version + "-" + ft[0] + "-" + ft[1]
		data := binary(version, ft[0], ft[1])
		r.manifest.Files = append(r.manifest.Files, fileOf(ft[0], ft[1], name, data))
		r.files[name] = data
	}
	return r
}

func (r release) name(kind, target string) string {
	f, _ := r.manifest.Lookup(kind, target)
	return f.Name
}

func signRelease(t *testing.T, m releasesign.Manifest, priv ed25519.PrivateKey) []byte {
	t.Helper()
	env, err := releasesign.Sign(m, priv)
	if err != nil {
		t.Fatal(err)
	}
	return env
}

// publish serves r signed by the distribution key and returns the envelope.
func (f *releaseFixture) publish(r release) []byte {
	f.t.Helper()
	env := signRelease(f.t, r.manifest, f.priv)
	f.svc.SetRelease(env, r.files)
	return env
}

func (f *releaseFixture) check() daemon.UpdateResult {
	f.t.Helper()
	res, err := f.ops.UpdateCheck(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	return res
}

func (f *releaseFixture) apply() daemon.UpdateResult {
	f.t.Helper()
	res, err := f.ops.UpdateApply(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	return res
}

func (f *releaseFixture) want(res daemon.UpdateResult, state, code, available string) {
	f.t.Helper()
	if res.State != state || res.Code != code || res.AvailableVersion != available {
		f.t.Errorf("result = %+v, want state %s, code %q, available %q", res, state, code, available)
	}
}

// failure returns the update_failure of the status.
func (f *releaseFixture) failure() *daemon.UpdateFailure {
	f.t.Helper()
	st, err := f.ops.Status(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	return st.UpdateFailure
}

func (f *releaseFixture) fileCalls() int {
	n := 0
	for _, name := range []string{"linux-amd64", "windows-amd64"} {
		for _, kind := range []string{"daemon", "desktop"} {
			for _, v := range []string{"0.1.0", "0.2.0", "0.3.0"} {
				n += f.svc.Calls(http.MethodGet, "/v1/releases/files/syncsave-"+v+"-"+kind+"-"+name)
			}
		}
	}
	return n
}

// updatesLeft lists what the updates folder holds.
func (f *releaseFixture) updatesLeft() []string {
	f.t.Helper()
	entries, err := os.ReadDir(filepath.Join(f.stateDir, daemon.UpdatesDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		f.t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// E04-REQ-31: a valid manifest of a newer version is available; apply
// verifies the binary, installs it once, then asks for a restart. The
// release routes get no token.
func TestUpdateCheckThenApplyNewerVersion(t *testing.T) {
	f := newReleaseFixture(t)
	r := newRelease("0.3.0")
	f.publish(r)

	res := f.check()
	f.want(res, daemon.UpdateAvailable, "", "0.3.0")
	if res.CurrentVersion != "0.2.0" || res.Kind != releasesign.KindDaemon || res.Target != releasesign.TargetLinuxAMD64 || res.RestartRequired {
		t.Errorf("check = %+v", res)
	}
	if f.inst.calls() != 0 || f.fileCalls() != 0 || f.restarts.Load() != 0 {
		t.Fatal("a check downloaded or installed something")
	}

	res = f.apply()
	f.want(res, daemon.UpdateInstalled, "", "0.3.0")
	if !res.RestartRequired {
		t.Error("restart_required is false after an install")
	}
	name := r.name(releasesign.KindDaemon, releasesign.TargetLinuxAMD64)
	if f.inst.calls() != 1 {
		t.Fatalf("installer called %d times, want 1", f.inst.calls())
	}
	req := f.inst.requests[0]
	if req.Kind != releasesign.KindDaemon || req.Target != releasesign.TargetLinuxAMD64 || req.Version != "0.3.0" || req.Name != name ||
		filepath.Dir(req.Path) != filepath.Join(f.stateDir, daemon.UpdatesDir) {
		t.Errorf("install request = %+v", req)
	}
	if !bytes.Equal(f.inst.contents[0], r.files[name]) {
		t.Error("the installed file is not the published binary")
	}
	if f.restarts.Load() != 1 {
		t.Errorf("%d restarts, want 1", f.restarts.Load())
	}
	if f.failure() != nil {
		t.Errorf("update_failure after an install: %+v", f.failure())
	}
	for _, left := range f.updatesLeft() {
		if strings.HasSuffix(left, ".part") {
			t.Errorf("partial download left: %s", left)
		}
	}
	if n := f.svc.ReleaseTokens(); n != 0 {
		t.Errorf("%d release requests carried a token; the routes are public", n)
	}
}

// E04-REQ-31: the Daemon of the desktop application takes the desktop file
// of its target.
func TestUpdateDesktopKind(t *testing.T) {
	f := newReleaseFixture(t)
	f.packaging = daemon.PackagingDesktop
	f.open()
	r := newRelease("0.3.0")
	f.publish(r)
	res := f.apply()
	f.want(res, daemon.UpdateInstalled, "", "0.3.0")
	if res.Kind != releasesign.KindDesktop || f.inst.calls() != 1 ||
		f.inst.requests[0].Name != r.name(releasesign.KindDesktop, releasesign.TargetLinuxAMD64) {
		t.Errorf("desktop apply = %+v, requests %+v", res, f.inst.requests)
	}
	// The application restarts, not the Daemon: a restart would relaunch the
	// old Daemon of an AppImage still mounted.
	if !res.RestartRequired || f.restarts.Load() != 0 {
		t.Errorf("desktop apply: restart_required %v, %d Daemon restarts; want true, 0", res.RestartRequired, f.restarts.Load())
	}
}

// tamperEnvelope returns env whose manifest or signature edit changed, the
// envelope staying well-formed.
func tamperEnvelope(t *testing.T, env []byte, edit func(manifest, sig []byte) ([]byte, []byte)) []byte {
	t.Helper()
	var e map[string]string
	if err := json.Unmarshal(env, &e); err != nil {
		t.Fatal(err)
	}
	m, err := base64.StdEncoding.DecodeString(e["manifest"])
	if err != nil {
		t.Fatal(err)
	}
	s, err := base64.StdEncoding.DecodeString(e["signature"])
	if err != nil {
		t.Fatal(err)
	}
	m, s = edit(m, s)
	e["manifest"] = base64.StdEncoding.EncodeToString(m)
	e["signature"] = base64.StdEncoding.EncodeToString(s)
	out, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// E04-REQ-32, INV-9: an envelope changed by one byte, or signed by an
// unknown key, is refused before any download; the refusal is listed by
// Status with its code until a check succeeds.
func TestUpdateRefusesBadSignature(t *testing.T) {
	f := newReleaseFixture(t)
	r := newRelease("0.3.0")
	env := signRelease(t, r.manifest, f.priv)
	_, other := newReleaseKey(t)

	cases := []struct {
		name string
		env  []byte
		code string
	}{
		{"manifest byte changed", tamperEnvelope(t, env, func(m, s []byte) ([]byte, []byte) {
			m = bytes.Replace(m, []byte("0.3.0"), []byte("0.4.0"), 1)
			return m, s
		}), releasesign.CodeInvalidSignature},
		{"signature byte changed", tamperEnvelope(t, env, func(m, s []byte) ([]byte, []byte) {
			s[0] ^= 1
			return m, s
		}), releasesign.CodeInvalidSignature},
		{"unknown key", signRelease(t, r.manifest, other), releasesign.CodeUntrustedKey},
		{"not an envelope", []byte(`{"format":"syncsave-signed-catalog-v1"}`), releasesign.CodeInvalidManifest},
	}
	for _, c := range cases {
		f.svc.SetRelease(c.env, r.files)
		f.want(f.check(), daemon.UpdateRefused, c.code, "")
		f.want(f.apply(), daemon.UpdateRefused, c.code, "")
		if got := f.failure(); got == nil || got.Code != c.code {
			t.Errorf("%s: update_failure = %+v, want code %s", c.name, got, c.code)
		}
	}
	if f.fileCalls() != 0 || f.inst.calls() != 0 || f.restarts.Load() != 0 {
		t.Errorf("a refused manifest led to %d downloads, %d installs, %d restarts", f.fileCalls(), f.inst.calls(), f.restarts.Load())
	}

	// A valid manifest clears the failure.
	f.publish(r)
	f.want(f.check(), daemon.UpdateAvailable, "", "0.3.0")
	if got := f.failure(); got != nil {
		t.Errorf("update_failure after a valid check = %+v", got)
	}
}

// E04-REQ-32, INV-3: a binary changed by one byte, shorter or longer than
// the manifest says is refused and removed; the executable in place stays
// identical byte for byte.
func TestNoOverwriteUpdateRefusesModifiedBinary(t *testing.T) {
	f := newReleaseFixture(t)
	exe := filepath.Join(t.TempDir(), "syncsave")
	inPlace := []byte("the Daemon in place, version 0.2.0")
	if err := os.WriteFile(exe, inPlace, 0o755); err != nil {
		t.Fatal(err)
	}
	f.installer = daemon.SystemInstaller{GOOS: "linux", Executable: func() (string, error) { return exe, nil }}
	f.open()

	r := newRelease("0.3.0")
	name := r.name(releasesign.KindDaemon, releasesign.TargetLinuxAMD64)
	good := r.files[name]
	changed := bytes.Clone(good)
	changed[len(changed)/2] ^= 0x20
	cases := []struct {
		name string
		data []byte
		code string
	}{
		{"one byte changed", changed, releasesign.CodeDigestMismatch},
		{"truncated", good[:len(good)-1], releasesign.CodeSizeMismatch},
		{"longer", append(bytes.Clone(good), 'x'), releasesign.CodeSizeMismatch},
	}
	for _, c := range cases {
		files := map[string][]byte{}
		for k, v := range r.files {
			files[k] = v
		}
		files[name] = c.data
		f.svc.SetRelease(signRelease(t, r.manifest, f.priv), files)
		f.want(f.apply(), daemon.UpdateRefused, c.code, "0.3.0")
		got, err := os.ReadFile(exe)
		if err != nil || !bytes.Equal(got, inPlace) {
			t.Errorf("%s: the executable in place changed: %q, %v", c.name, got, err)
		}
		if left := f.updatesLeft(); len(left) != 0 {
			t.Errorf("%s: the refused binary stays: %v", c.name, left)
		}
		if fl := f.failure(); fl == nil || fl.Code != c.code || fl.Version != "0.3.0" {
			t.Errorf("%s: update_failure = %+v", c.name, fl)
		}
		for _, leftover := range []string{exe + ".new", exe + ".old"} {
			if _, err := os.Stat(leftover); err == nil {
				t.Errorf("%s: %s exists", c.name, filepath.Base(leftover))
			}
		}
	}
	if f.restarts.Load() != 0 {
		t.Error("a refused binary asked for a restart")
	}

	// The good binary replaces the executable.
	f.svc.SetRelease(signRelease(t, r.manifest, f.priv), r.files)
	f.want(f.apply(), daemon.UpdateInstalled, "", "0.3.0")
	got, err := os.ReadFile(exe)
	if err != nil || !bytes.Equal(got, good) {
		t.Errorf("the executable is not the verified binary: %v", err)
	}
	if fl := f.failure(); fl != nil {
		t.Errorf("update_failure after an install = %+v", fl)
	}
}

// E04-REQ-33: a valid manifest of an older version is refused; a manifest
// of the installed version, replayed, installs nothing.
func TestUpdateRefusesDowngradeAndReplay(t *testing.T) {
	f := newReleaseFixture(t)
	f.publish(newRelease("0.1.0"))
	f.want(f.check(), daemon.UpdateRefused, daemon.CodeUpdateDowngrade, "0.1.0")
	f.want(f.apply(), daemon.UpdateRefused, daemon.CodeUpdateDowngrade, "0.1.0")
	if fl := f.failure(); fl == nil || fl.Code != daemon.CodeUpdateDowngrade {
		t.Errorf("update_failure = %+v", fl)
	}

	f.publish(newRelease("0.2.0"))
	f.want(f.check(), daemon.UpdateUpToDate, "", "0.2.0")
	f.want(f.apply(), daemon.UpdateUpToDate, "", "0.2.0")
	if f.fileCalls() != 0 || f.inst.calls() != 0 || f.restarts.Load() != 0 {
		t.Errorf("%d downloads, %d installs, %d restarts; want none", f.fileCalls(), f.inst.calls(), f.restarts.Load())
	}
	if fl := f.failure(); fl != nil {
		t.Errorf("update_failure after an up-to-date check = %+v", fl)
	}

	// A pre-release comes before its release (INV-16: versions only).
	f.version = "0.3.0-dev"
	f.open()
	f.publish(newRelease("0.3.0"))
	f.want(f.check(), daemon.UpdateAvailable, "", "0.3.0")
	// A Daemon whose version cannot be read proves no order: refused.
	f.version = "dev"
	f.open()
	f.want(f.check(), daemon.UpdateRefused, daemon.CodeUpdateDowngrade, "0.3.0")
}

// E04-REQ-34: without a distribution key, and before enrolment, nothing is
// asked of the Service.
func TestUpdateDisabledWithoutKeyOrAccount(t *testing.T) {
	f := newReleaseFixture(t)
	f.publish(newRelease("0.3.0"))
	f.keys = releasesign.NewKeySet()
	f.open()
	f.want(f.check(), daemon.UpdateDisabled, releasesign.CodeNoTrustedKey, "")
	f.want(f.apply(), daemon.UpdateDisabled, releasesign.CodeNoTrustedKey, "")
	if n := f.svc.Calls(http.MethodGet, "/v1/releases/manifest"); n != 0 {
		t.Errorf("%d manifest requests without a key, want 0", n)
	}
	if f.failure() != nil {
		t.Error("a disabled update is listed as a failure")
	}

	// The keys embedded in the repository: none today.
	embedded, err := releasesign.EmbeddedKeys()
	if err != nil {
		t.Fatal(err)
	}
	if embedded.Len() == 0 {
		f.keys = nil
		f.open()
		f.want(f.check(), daemon.UpdateDisabled, releasesign.CodeNoTrustedKey, "")
		if n := f.svc.Calls(http.MethodGet, "/v1/releases/manifest"); n != 0 {
			t.Errorf("%d manifest requests with the embedded keys, want 0", n)
		}
	}

	g := &releaseFixture{fixture: newFixture(t), svc: servicetest.New(t), inst: &fakeInstaller{}, version: "0.2.0", target: releasesign.TargetLinuxAMD64}
	g.pub, g.priv = newReleaseKey(t)
	g.keys = releasesign.NewKeySet(g.pub)
	g.open()
	g.want(g.check(), daemon.UpdateDisabled, daemon.CodeNotEnrolled, "")
	if n := g.svc.Calls(http.MethodGet, "/v1/releases/manifest"); n != 0 {
		t.Errorf("%d manifest requests before enrolment, want 0", n)
	}
}

// roundTripFunc is an http.RoundTripper made of a function.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// E04-REQ-36, INV-3: a synchronisation that takes the lock of the
// operations while the binary is downloaded: the download ends and the
// binary is verified without the lock, then the install waits; nothing is
// installed before the lock is released.
func TestNoOverwriteUpdateWaitsForSynchronisation(t *testing.T) {
	f := newReleaseFixture(t)
	r := newRelease("0.3.0")
	f.publish(r)
	name := r.name(releasesign.KindDaemon, releasesign.TargetLinuxAMD64)

	var once sync.Once
	var unlock func()
	locked := make(chan struct{})
	f.httpClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if strings.HasPrefix(req.URL.Path, "/v1/releases/files/") {
			once.Do(func() {
				unlock = daemon.LockOps(f.ops)
				close(locked)
			})
		}
		return http.DefaultTransport.RoundTrip(req)
	})}
	f.open()

	done := make(chan daemon.UpdateResult, 1)
	go func() {
		res, err := f.ops.UpdateApply(context.Background())
		if err != nil {
			t.Error(err)
		}
		done <- res
	}()
	select {
	case <-locked:
	case res := <-done:
		t.Fatalf("apply ended without a download: %+v", res)
	case <-time.After(10 * time.Second):
		t.Fatal("no download began")
	}
	// The verified binary arrives while the synchronisation holds the lock.
	verified := filepath.Join(f.stateDir, daemon.UpdatesDir, name)
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(verified); err == nil {
			break
		}
		if time.Now().After(deadline) {
			unlock()
			t.Fatal("the binary was not verified while a synchronisation held the lock")
		}
		time.Sleep(5 * time.Millisecond)
	}
	select {
	case res := <-done:
		unlock()
		t.Fatalf("apply ended while the lock was held: %+v", res)
	case <-time.After(50 * time.Millisecond):
	}
	if n := f.inst.calls(); n != 0 {
		unlock()
		t.Fatalf("installed %d times during the synchronisation", n)
	}
	unlock()
	res := <-done
	f.want(res, daemon.UpdateInstalled, "", "0.3.0")
	if f.inst.calls() != 1 {
		t.Errorf("installed %d times after the synchronisation, want 1", f.inst.calls())
	}
}

// The manifest names no file for the target of the Daemon; an unreachable
// Service, or one that publishes nothing.
func TestUpdateNoFileUnreachableNothingPublished(t *testing.T) {
	f := newReleaseFixture(t)
	f.target = releasesign.TargetLinuxARM64
	f.open()
	f.publish(newRelease("0.3.0"))
	f.want(f.check(), daemon.UpdateRefused, daemon.CodeUpdateNoFile, "0.3.0")

	f.target = releasesign.TargetLinuxAMD64
	f.open()
	f.svc.SetRelease(nil, nil)
	f.want(f.check(), daemon.UpdateUpToDate, "", "")

	f.svc.Down()
	f.want(f.check(), daemon.UpdateRefused, daemon.CodeUpdateUnreachable, "")
	if fl := f.failure(); fl == nil || fl.Code != daemon.CodeUpdateUnreachable {
		t.Errorf("update_failure = %+v", fl)
	}
	f.svc.Up()

	// A 404 that is not release_not_found (a proxy, a wrong address) is a
	// failure the player sees, never "nothing published" (INV-9).
	f.httpClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/v1/releases/manifest" {
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Header:     http.Header{"Content-Type": {"text/plain"}},
				Body:       io.NopCloser(strings.NewReader("404 page not found")),
				Request:    req,
			}, nil
		}
		return http.DefaultTransport.RoundTrip(req)
	})}
	f.open()
	f.want(f.check(), daemon.UpdateRefused, daemon.CodeUpdateUnreachable, "")
	f.httpClient = nil
	f.open()

	// The manifest names a file the Service does not serve.
	r := newRelease("0.3.0")
	f.svc.SetRelease(signRelease(t, r.manifest, f.priv), map[string][]byte{})
	f.want(f.apply(), daemon.UpdateRefused, daemon.CodeUpdateNoFile, "0.3.0")

	// The installer fails: refused, nothing kept.
	f.publish(r)
	f.inst.err = errors.New("disk full")
	f.want(f.apply(), daemon.UpdateRefused, daemon.CodeUpdateInstallFailed, "0.3.0")
	if left := f.updatesLeft(); len(left) != 0 {
		t.Errorf("a file not installed stays: %v", left)
	}
	if f.restarts.Load() != 0 {
		t.Error("a failed install asked for a restart")
	}
}

// ReplaceExecutable swaps the file in place for the verified one, keeps
// nothing aside, and leaves the file in place intact when the verified one
// cannot be read.
func TestReplaceExecutable(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "syncsave")
	src := filepath.Join(dir, "update")
	if err := os.WriteFile(target, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := daemon.ReplaceExecutable(target, filepath.Join(dir, "missing")); err == nil {
		t.Error("a missing verified file replaced the executable")
	}
	if got, _ := os.ReadFile(target); string(got) != "old" {
		t.Errorf("the executable changed after a failure: %q", got)
	}
	if err := os.WriteFile(src, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := daemon.ReplaceExecutable(target, src); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(target); string(got) != "new" {
		t.Errorf("the executable holds %q, want new", got)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if !slices.Equal(names, []string{"syncsave"}) {
		t.Errorf("folder holds %v, want only syncsave", names)
	}
	if fi, err := os.Stat(target); err == nil && fi.Mode().Perm()&0o100 == 0 && os.PathSeparator == '/' {
		t.Errorf("mode %v lost its execute bit", fi.Mode().Perm())
	}
}

// The installer of the system: a desktop file replaces the AppImage on
// Linux and launches the silent installer on Windows.
func TestSystemInstallerDesktop(t *testing.T) {
	dir := t.TempDir()
	appimage := filepath.Join(dir, "SyncSave.AppImage")
	if err := os.WriteFile(appimage, []byte("old appimage"), 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "verified")
	if err := os.WriteFile(src, []byte("new appimage"), 0o600); err != nil {
		t.Fatal(err)
	}
	linux := daemon.SystemInstaller{GOOS: "linux", Getenv: func(k string) string {
		if k == "APPIMAGE" {
			return appimage
		}
		return ""
	}}
	req := daemon.InstallRequest{Kind: releasesign.KindDesktop, Target: releasesign.TargetLinuxAMD64, Version: "0.3.0", Path: src}
	if err := linux.Install(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(appimage); string(got) != "new appimage" {
		t.Errorf("AppImage holds %q", got)
	}
	noAppImage := daemon.SystemInstaller{GOOS: "linux", Getenv: func(string) string { return "" }}
	if err := noAppImage.Install(context.Background(), req); err == nil {
		t.Error("a desktop file was installed outside an AppImage")
	}

	var launched []string
	windows := daemon.SystemInstaller{GOOS: "windows", Launch: func(path string, args ...string) error {
		launched = append([]string{path}, args...)
		return nil
	}}
	req.Target, req.Path = releasesign.TargetWindowsAMD64, filepath.Join(dir, "setup.exe")
	if err := windows.Install(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(launched, []string{req.Path, "/S", "/R"}) {
		t.Errorf("launched %v", launched)
	}
	req.Background = true
	if err := windows.Install(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(launched, []string{req.Path, "/S", "/R", "/ARGS", "--background"}) {
		t.Errorf("launched in the background %v", launched)
	}
	req.Background = false
	if err := (daemon.SystemInstaller{GOOS: "plan9"}).Install(context.Background(), req); err == nil {
		t.Error("a desktop file was installed on an unknown system")
	}
}

// On macOS the application is replaced in an Applications folder only.
func TestSystemInstallerMac(t *testing.T) {
	exe := "/Applications/SyncSave.app/Contents/MacOS/syncsave"
	var got macapp.Install
	mac := daemon.SystemInstaller{
		GOOS: "darwin", StateDir: "/state", Getenv: func(string) string { return "/Users/a" },
		Executable: func() (string, error) { return exe, nil },
		Replace:    func(_ context.Context, _ string, i macapp.Install) error { got = i; return nil },
	}
	req := daemon.InstallRequest{Kind: releasesign.KindDesktop, Target: releasesign.TargetDarwinUniversal, Version: "0.4.0", Path: "/state/updates/x.dmg", Background: true}
	if err := mac.Install(context.Background(), req); err != nil || mac.Misplaced() {
		t.Fatalf("%v, misplaced %v", err, mac.Misplaced())
	}
	if got.App != "/Applications/SyncSave.app" || got.Version != "0.4.0" || got.StateDir != "/state" || !got.Background {
		t.Errorf("install = %+v", got)
	}
	exe = "/Volumes/SyncSave/SyncSave.app/Contents/MacOS/syncsave"
	if err := mac.Install(context.Background(), req); err == nil || !mac.Misplaced() {
		t.Error("the application of the disk image is replaced")
	}
}

// signByHand signs m without the checks of releasesign.Sign: the manifest
// of a later release-tool, which knows kinds this Daemon does not.
func signByHand(t *testing.T, m releasesign.Manifest, priv ed25519.PrivateKey) []byte {
	t.Helper()
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	env, err := json.Marshal(map[string]string{
		"format": releasesign.EnvelopeFormat, "key_id": releasesign.KeyID(priv.Public().(ed25519.PublicKey)),
		"manifest":  base64.StdEncoding.EncodeToString(raw),
		"signature": base64.StdEncoding.EncodeToString(ed25519.Sign(priv, append([]byte(releasesign.EnvelopeFormat+"\n"), raw...))),
	})
	if err != nil {
		t.Fatal(err)
	}
	return env
}

// E04-REQ-122, INV-9: a newer manifest that also names a file of a kind
// this Daemon does not know updates it as usual, for each kind of Daemon;
// the unknown file is never downloaded and nothing is reported as refused.
func TestUpdateIgnoresUnknownKind(t *testing.T) {
	for _, packaging := range []string{"", daemon.PackagingDesktop} {
		f := newReleaseFixture(t)
		f.packaging = packaging
		f.open()
		r := newRelease("0.3.0")
		apk := []byte("synthetic android package")
		// First in the manifest, so that nothing stops at it.
		r.manifest.Files = append([]releasesign.File{fileOf("android", "android-arm64", "SyncSave-0.3.0.apk", apk)}, r.manifest.Files...)
		r.files["SyncSave-0.3.0.apk"] = apk
		f.svc.SetRelease(signByHand(t, r.manifest, f.priv), r.files)

		f.want(f.check(), daemon.UpdateAvailable, "", "0.3.0")
		res := f.apply()
		f.want(res, daemon.UpdateInstalled, "", "0.3.0")
		if f.inst.calls() != 1 || f.inst.requests[0].Name != r.name(res.Kind, releasesign.TargetLinuxAMD64) {
			t.Errorf("packaging %q: install requests %+v", packaging, f.inst.requests)
		}
		if n := f.svc.Calls(http.MethodGet, "/v1/releases/files/SyncSave-0.3.0.apk"); n != 0 {
			t.Errorf("packaging %q: the unknown file was asked for %d times", packaging, n)
		}
		if got := f.failure(); got != nil {
			t.Errorf("packaging %q: update_failure = %+v", packaging, got)
		}
	}
}

// Story 4.7: a manifest of unknown kinds only has no file for this Daemon;
// a malformed kind refuses the manifest (E04-REQ-123). Nothing is installed.
func TestUpdateUnknownKindsOnlyOrMalformed(t *testing.T) {
	f := newReleaseFixture(t)
	apk := []byte("synthetic android package")
	publish := func(kind string) {
		m := releasesign.Manifest{Format: releasesign.ManifestFormat, Version: "0.3.0",
			Files: []releasesign.File{fileOf(kind, "android-arm64", "SyncSave-0.3.0.apk", apk)}}
		f.svc.SetRelease(signByHand(t, m, f.priv), map[string][]byte{"SyncSave-0.3.0.apk": apk})
	}
	publish("android")
	f.want(f.apply(), daemon.UpdateRefused, daemon.CodeUpdateNoFile, "0.3.0")
	for _, kind := range []string{"", "Android", strings.Repeat("a", 33)} {
		publish(kind)
		f.want(f.apply(), daemon.UpdateRefused, releasesign.CodeInvalidManifest, "")
		if got := f.failure(); got == nil || got.Code != releasesign.CodeInvalidManifest {
			t.Errorf("kind %q: update_failure = %+v", kind, got)
		}
	}
	if f.inst.calls() != 0 || f.svc.Calls(http.MethodGet, "/v1/releases/files/SyncSave-0.3.0.apk") != 0 {
		t.Error("a file of an unknown kind was downloaded or installed")
	}
}
