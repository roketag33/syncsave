package daemon_test

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/catalogsign"
	"github.com/roketag33/syncsave/internal/core/fsx"
	"github.com/roketag33/syncsave/internal/core/licence"
	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

type fixture struct {
	// fs, when set, holds the folders of the player (access_test.go).
	fs savefs.FS
	// starts are the emulators started by OpenGame; onStart, when set, runs
	// instead of a start that succeeds (opengame_test.go).
	starts  []started
	onStart func(started) (<-chan struct{}, error)
	// launchers are what starts the running programs, by the name of the process.
	launchers map[string]string
	t         *testing.T
	appdata   string
	stateDir  string
	cat       *adapters.Catalog
	clock     *fakeClock
	procs     *fakeProcs
	// packaging is the one of the Daemon, "" for none.
	packaging string
	// disk names the disk of every folder; "" for the real one.
	disk string
	// serviceTimeout and logger go to the next reopen (0 and nil: the
	// defaults).
	serviceTimeout time.Duration
	logger         *slog.Logger
	// gateTimeout and pollEvery go to the next reopen as well.
	gateTimeout time.Duration
	pollEvery   time.Duration
	// hostname goes to the next reopen too (nil: os.Hostname).
	hostname func() (string, error)
	// trustedKeys and daemonVersion go to the next reopen (nil and "": the
	// embedded keys and buildinfo.Version).
	trustedKeys   *catalogsign.KeySet
	daemonVersion string
	// catalogClock is the clock of the catalogue rhythm at the next reopen;
	// nil means the clock of the fixture, made anew at each reopen.
	catalogClock *fakeClock
	// profile is the profile of the save folders of dir and play;
	// "" means synthtest.ProfileA.
	profile string
	ops     *daemon.Ops
	// licenceKeys, wallClock and buildTime go to the next reopen (nil, nil
	// and zero: the embedded keys, time.Now and the build date).
	licenceKeys *licence.KeySet
	wallClock   func() time.Time
	buildTime   time.Time
	// goos and getenv replace the Windows device of the fixture at the
	// next reopen ("" : Windows with APPDATA); httpClient, bootTime and
	// bootID go to the next reopen too (nil: the defaults). Story 6.1.
	goos       string
	getenv     func(string) string
	httpClient *http.Client
	bootTime   func() (time.Duration, error)
	bootID     func() string
	// vars are variables of the device besides APPDATA (USERPROFILE for
	// PCSX2 and PPSSPP, story 3.6), read at the next reopen; they also
	// apply over the getenv of a device of story 6.1.
	vars map[string]string
	// sleepClock is the clock that counts the sleep of the device at the
	// next reopen (story 5.1); nil: none, no sleep is detected.
	sleepClock *fakeClock
	// defaultServer is the address of the Service by default at the next
	// reopen (story 4.5); "" means none.
	defaultServer string
	// networkUp is the reading of the network at the next reopen (story
	// 6.2); nil: none.
	networkUp func() bool
	// covers answers for the sources of covers at the next reopen; nil: the
	// network, which no test may reach.
	covers http.RoundTripper
}

// fakeClock is a simulated monotonic clock: Sleep moves time forward at
// once and calls onSleep, so that a test can change a save during the
// stability window. No test waits for real.
type fakeClock struct {
	mu      sync.Mutex
	now     time.Duration
	slept   []time.Duration
	onSleep func()
}

func (c *fakeClock) Now() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Sleep(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	c.now += d
	c.slept = append(c.slept, d)
	hook := c.onSleep
	c.mu.Unlock()
	if hook != nil {
		hook()
	}
	return ctx.Err()
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now += d
}

// fakeProcs is the list of running executables.
type fakeProcs struct {
	mu      sync.Mutex
	running map[string]bool
	err     error
	// onList, when set, runs at each reading of the list: a test does there
	// what an emulator does between two steps of a write.
	onList func()
	// folders are the folders of the executables, by the name of the process.
	folders map[string]string
}

func (p *fakeProcs) folder(name string) string { return p.folders[strings.ToLower(name)] }

func (p *fakeProcs) list() (map[string]bool, error) {
	if p.onList != nil {
		p.onList()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.err != nil {
		return nil, p.err
	}
	out := map[string]bool{}
	for k, v := range p.running {
		out[k] = v
	}
	return out, nil
}

func (p *fakeProcs) set(names ...string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.running = map[string]bool{}
	for _, n := range names {
		p.running[n] = true
	}
}

func (p *fakeProcs) fail(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.err = err
}

// newFixture runs the operations as on Windows, with APPDATA in a
// temporary folder (synthetic data only), a simulated clock and a
// simulated process list where no emulator runs.
func newFixture(t *testing.T) *fixture { return newFixtureWith(t, nil) }

// newFixtureWith uses cat as the catalogue (nil: the embedded one).
func newFixtureWith(t *testing.T, cat *adapters.Catalog) *fixture {
	t.Helper()
	f := &fixture{
		t: t, appdata: t.TempDir(), stateDir: filepath.Join(t.TempDir(), "SyncSave"),
		cat: cat, procs: &fakeProcs{running: map[string]bool{}},
	}
	f.reopen()
	return f
}

// reopen starts the operations again on the same folders, as a Daemon
// that restarted: a new process, a new monotonic clock.
func (f *fixture) reopen() {
	f.t.Helper()
	f.clock = &fakeClock{}
	catalogClock := f.clock
	if f.catalogClock != nil {
		catalogClock = f.catalogClock
	}
	goos, getenv := "windows", synthtest.Env(f.appdata)
	if f.goos != "" {
		goos, getenv = f.goos, f.getenv
	}
	if vars := f.vars; len(vars) > 0 {
		base := getenv
		getenv = func(k string) string {
			if v, ok := vars[k]; ok {
				return v
			}
			return base(k)
		}
	}
	var sleepClock daemon.Clock
	if f.sleepClock != nil {
		sleepClock = f.sleepClock
	}
	var patience time.Duration // the default, but where a test holds the folders
	if f.fs != nil {
		patience = 300 * time.Millisecond
	}
	ops, err := daemon.New(daemon.Config{
		SleepClock: sleepClock,
		StateDir:   f.stateDir, GOOS: goos, Getenv: getenv,
		BootTime: f.bootTime, BootID: f.bootID,
		Catalog: f.cat, Clock: f.clock, CatalogClock: catalogClock, Processes: f.procs.list, ProgramFolder: f.procs.folder, Program: f.program, Start: f.start, Volume: f.volumeOf,
		ServiceTimeout: f.serviceTimeout, Logger: f.logger,
		GateTimeout: f.gateTimeout, PollEvery: f.pollEvery, Packaging: f.packaging, Hostname: f.hostname,
		TrustedKeys: f.trustedKeys, DaemonVersion: f.daemonVersion,
		LicenceKeys: f.licenceKeys, WallClock: f.wallClock, BuildTime: f.buildTime,
		HTTPClient: f.httpClient, DefaultServerURL: f.defaultServer, NetworkUp: f.networkUp,
		CoversTransport: f.covers, FS: f.fs, FolderPatience: patience,
	})
	if err != nil {
		f.t.Fatal(err)
	}
	f.ops = ops
}

// dir is the save folder of an emulator for a title, in the profile of
// the fixture.
func (f *fixture) dir(emulator, title string) string {
	return filepath.Join(f.appdata, emulator, filepath.FromSlash(synthtest.SaveRoot), f.prof(), title)
}

// prof is the profile of the save folders of the fixture.
func (f *fixture) prof() string {
	if f.profile == "" {
		return synthtest.ProfileA
	}
	return f.profile
}

// idOf is the Version id of a save folder.
func (f *fixture) idOf(emulator, title string) string {
	f.t.Helper()
	m, err := version.Build(f.dir(emulator, title), []string{"**"})
	if err != nil {
		f.t.Fatal(err)
	}
	id, err := m.ID()
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

// binding returns the stored Binding of an emulator for a title.
func (f *fixture) volumeOf(dir string) string { return cmp.Or(f.disk, fsx.Volume(dir)) }

func (f *fixture) binding(adapter, title string) state.Binding {
	f.t.Helper()
	for _, b := range f.state().Bindings {
		if b.Adapter == adapter && b.TitleID == title {
			return b
		}
	}
	f.t.Fatalf("no Binding %s/%s", adapter, title)
	return state.Binding{}
}

// items indexes a result by adapter/title and checks the rule of every
// item: one of the seven states, and a cause and a message for failed.
func (f *fixture) items(res daemon.SyncResult) map[string]daemon.SyncItem {
	f.t.Helper()
	out := map[string]daemon.SyncItem{}
	for _, it := range res.Items {
		if !slices.Contains(daemon.States, it.State) {
			f.t.Errorf("%s/%s: state %q is not one of the seven", it.Adapter, it.Key.TitleID, it.State)
		}
		if it.State == daemon.StateFailed && (it.Cause == "" || it.Error == "") {
			f.t.Errorf("%s/%s: failed without a cause or a message: %+v", it.Adapter, it.Key.TitleID, it)
		}
		out[it.Adapter+"/"+it.Key.TitleID] = it
	}
	return out
}

func (f *fixture) sync() map[string]daemon.SyncItem {
	f.t.Helper()
	res, err := f.ops.Sync(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	return f.items(res)
}

func (f *fixture) finish(adapter string) map[string]daemon.SyncItem {
	f.t.Helper()
	res, err := f.ops.Finish(context.Background(), adapter)
	if err != nil {
		f.t.Fatal(err)
	}
	return f.items(res)
}

func (f *fixture) tick() {
	f.t.Helper()
	if err := f.ops.Tick(context.Background()); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) status() daemon.StatusResult {
	f.t.Helper()
	res, err := f.ops.Status(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	for _, s := range res.Saves {
		for _, b := range s.Bindings {
			if !slices.Contains(daemon.States, b.State) || (b.State == daemon.StateFailed && b.Cause == "") {
				f.t.Errorf("status of %s/%s: %+v", b.Adapter, s.Key.TitleID, b)
			}
		}
	}
	return res
}

func (f *fixture) state() *state.State {
	f.t.Helper()
	st, err := state.Load(f.stateDir)
	if err != nil {
		f.t.Fatal(err)
	}
	return st
}

func (f *fixture) scan() daemon.ScanResult {
	f.t.Helper()
	res, err := f.ops.Scan(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	return res
}

func (f *fixture) enroll(svc *servicetest.Service) { f.enrollToken(svc, servicetest.Token) }

// enrollToken enrols with one of the device tokens of the fake Service.
func (f *fixture) enrollToken(svc *servicetest.Service, token string) {
	f.t.Helper()
	if _, err := f.ops.Enroll(context.Background(), svc.URL, token); err != nil {
		f.t.Fatal(err)
	}
}

// push runs the name of story 2.1, an alias of sync.
func (f *fixture) push() map[string]daemon.PushItem {
	f.t.Helper()
	res, err := f.ops.Push(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	return f.items(res)
}

// sent reports whether a sync sent the Version and the Service made it the
// Head (the "pushed" of story 2.1).
func sent(it daemon.SyncItem) bool {
	return it.Action == daemon.ActionUpload && it.State == daemon.StateUpToDate && it.VersionID != "" && it.Head == it.VersionID
}

// snapshot records every path, mode and content under dir.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		v := info.Mode().String()
		if !d.IsDir() {
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			v += " " + string(b)
		}
		out[p] = v
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func keyA() protocol.SaveKey {
	return protocol.SaveKey{System: "switch", TitleID: synthtest.TitleA, FormatFamily: "switch-save-fs", Slot: "account"}
}

// E02-REQ-01, E02-REQ-02, E02-REQ-05, INV-14: Eden and Lichii are found
// without a typed path; 2 Saves with 2 Bindings each; the tree is unchanged.
func TestScanFindsEdenAndLichii(t *testing.T) {
	f := newFixture(t)
	synthtest.EdenAndLichii(t, f.appdata)
	before := snapshot(t, f.appdata)

	res := f.scan()
	if len(res.Emulators) != 2 || res.Emulators[0].Adapter != "eden" || res.Emulators[1].Adapter != "lichii" {
		t.Fatalf("emulators %+v", res.Emulators)
	}
	for _, e := range res.Emulators {
		if e.Method != "auto" || e.Profile != synthtest.ProfileA {
			t.Errorf("%s: method %s, profile %q", e.Adapter, e.Method, e.Profile)
		}
	}
	if len(res.Saves) != 2 || len(res.ProfileChoices) != 0 {
		t.Fatalf("saves %+v, choices %+v", res.Saves, res.ProfileChoices)
	}
	for _, s := range res.Saves {
		if len(s.Bindings) != 2 || s.Key.System != "switch" || s.Key.FormatFamily != "switch-save-fs" || s.Key.Slot != "account" {
			t.Errorf("save %+v", s)
		}
	}
	if res.Saves[0].Key != keyA() {
		t.Errorf("first save key %+v", res.Saves[0].Key)
	}
	if after := snapshot(t, f.appdata); len(after) != len(before) {
		t.Errorf("the scan changed the emulator folders: %d entries before, %d after", len(before), len(after))
	} else {
		for p, v := range before {
			if after[p] != v {
				t.Errorf("%s changed", p)
			}
		}
	}
	st := f.state()
	if len(st.Bindings) != 4 || st.Detections["eden"] != "auto" || st.Detections["lichii"] != "auto" {
		t.Errorf("state %+v", st)
	}
}

func TestScanAbsentEmulator(t *testing.T) {
	f := newFixture(t)
	synthtest.SwitchSave(t, f.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "x"})
	res := f.scan()
	if len(res.Emulators) != 1 || res.Emulators[0].Adapter != "eden" || len(res.Saves) != 1 {
		t.Errorf("scan %+v", res)
	}
	if _, err := os.Stat(filepath.Join(f.appdata, "lichii")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the scan created a lichii folder: %v", err)
	}
	empty := newFixture(t)
	if res := empty.scan(); len(res.Emulators) != 0 || len(res.Saves) != 0 {
		t.Errorf("empty device: %+v", res)
	}
}

// E02-REQ-03: several profiles are not bound until one is chosen; the
// choice is kept.
func TestScanSeveralProfiles(t *testing.T) {
	f := newFixture(t)
	synthtest.SwitchSave(t, f.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "a"})
	synthtest.SwitchSave(t, f.appdata, "eden", synthtest.ProfileB, synthtest.TitleB, map[string]string{"save.bin": "b"})

	res := f.scan()
	if len(res.ProfileChoices) != 1 || res.ProfileChoices[0].Adapter != "eden" || len(res.ProfileChoices[0].Profiles) != 2 {
		t.Fatalf("choices %+v", res.ProfileChoices)
	}
	if len(res.Saves) != 0 || len(f.state().Bindings) != 0 {
		t.Errorf("saves bound without a profile: %+v", res.Saves)
	}

	res, err := f.ops.SetProfile(context.Background(), "eden", strings.ToLower(synthtest.ProfileB))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.ProfileChoices) != 0 || len(res.Saves) != 1 || res.Saves[0].Key.TitleID != synthtest.TitleB {
		t.Errorf("after the choice: %+v", res)
	}
	if got := f.state().Profiles["eden"]; got != synthtest.ProfileB {
		t.Errorf("stored profile %q", got)
	}
	if res := f.scan(); len(res.ProfileChoices) != 0 || len(res.Saves) != 1 {
		t.Errorf("second scan: %+v", res)
	}

	var opErr *daemon.OpError
	if _, err := f.ops.SetProfile(context.Background(), "eden", "FFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFF"); !errors.As(err, &opErr) || opErr.Code != daemon.CodeUnknownProfile {
		t.Errorf("unknown profile: %v", err)
	}
	if _, err := f.ops.SetProfile(context.Background(), "lichii", synthtest.ProfileA); !errors.As(err, &opErr) || opErr.Code != daemon.CodeEmulatorNotFound {
		t.Errorf("emulator not found: %v", err)
	}
	if _, err := f.ops.SetProfile(context.Background(), "no-such-emulator", synthtest.ProfileA); !errors.As(err, &opErr) || opErr.Code != daemon.CodeUnknownAdapter {
		t.Errorf("unknown adapter: %v", err)
	}
}

// E02-REQ-03, INV-4: a second profile folder appearing does not drop the
// Bindings of the profile in use nor their base; once the player chooses,
// the next push commits with that base (no false Conflict), and a round trip
// P -> Q -> P finds the base of P again.
func TestSecondProfileKeepsTheBases(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	synthtest.SwitchSave(t, f.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "v1"})
	f.enroll(svc)
	f.scan()
	first := f.push()["eden/"+synthtest.TitleA]
	if !sent(first) {
		t.Fatalf("first push: %+v", first)
	}

	// A second profile appears: the player is asked, the Binding stays.
	synthtest.SwitchSave(t, f.appdata, "eden", synthtest.ProfileB, synthtest.TitleB, map[string]string{"save.bin": "b"})
	res := f.scan()
	if len(res.ProfileChoices) != 1 || res.ProfileChoices[0].Adapter != "eden" {
		t.Fatalf("choices %+v", res.ProfileChoices)
	}
	baseOf := func(profile, title string) *string {
		for _, b := range f.state().Bindings {
			if b.Adapter == "eden" && b.ProfileID == profile && b.TitleID == title {
				return b.BaseVersionID
			}
		}
		return nil
	}
	if base := baseOf(synthtest.ProfileA, synthtest.TitleA); base == nil || *base != first.Head {
		t.Fatalf("base after the second profile appeared: %v, want %s", base, first.Head)
	}

	// The player keeps P; new progress commits on the base H.
	if _, err := f.ops.SetProfile(context.Background(), "eden", synthtest.ProfileA); err != nil {
		t.Fatal(err)
	}
	synthtest.SwitchSave(t, f.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "v2"})
	second := f.push()["eden/"+synthtest.TitleA]
	if !sent(second) {
		t.Fatalf("push after choosing the same profile: %+v, want pushed (no conflict)", second)
	}

	// P -> Q -> P: the base of P comes back.
	if _, err := f.ops.SetProfile(context.Background(), "eden", synthtest.ProfileB); err != nil {
		t.Fatal(err)
	}
	if it := f.push()["eden/"+synthtest.TitleB]; !sent(it) {
		t.Fatalf("push of Q: %+v", it)
	}
	if baseOf(synthtest.ProfileA, synthtest.TitleA) != nil {
		t.Error("the Binding of P is still bound while Q is chosen")
	}
	if _, err := f.ops.SetProfile(context.Background(), "eden", synthtest.ProfileA); err != nil {
		t.Fatal(err)
	}
	if base := baseOf(synthtest.ProfileA, synthtest.TitleA); base == nil || *base != second.Head {
		t.Fatalf("base of P after P -> Q -> P: %v, want %s", base, second.Head)
	}
	synthtest.SwitchSave(t, f.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "v3"})
	if third := f.push()["eden/"+synthtest.TitleA]; !sent(third) {
		t.Fatalf("push after P -> Q -> P: %+v, want pushed (no conflict)", third)
	}
}

// E02-REQ-22, OKR-6: Eden found by default, Lichii linked by hand.
func TestLinkRecordsManualDetection(t *testing.T) {
	f := newFixture(t)
	synthtest.SwitchSave(t, f.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "a"})
	portable := t.TempDir()
	synthtest.SwitchSave(t, portable, "lichii", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "a"})

	res, err := f.ops.Link(context.Background(), "lichii", filepath.Join(portable, "lichii"))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Emulators) != 2 || res.Emulators[1].Method != "manual" || len(res.Saves) != 1 || len(res.Saves[0].Bindings) != 2 {
		t.Errorf("after link: %+v", res)
	}
	st := f.state()
	if st.Detections["eden"] != "auto" || st.Detections["lichii"] != "manual" {
		t.Errorf("detections %v", st.Detections)
	}

	var opErr *daemon.OpError
	for _, c := range []struct{ adapter, path, code string }{
		{"no-such-emulator", portable, daemon.CodeUnknownAdapter},
		{"lichii", "relative/lichii", daemon.CodeInvalidPath},
		{"lichii", filepath.Join(portable, "missing"), daemon.CodeInvalidPath},
	} {
		if _, err := f.ops.Link(context.Background(), c.adapter, c.path); !errors.As(err, &opErr) || opErr.Code != c.code {
			t.Errorf("Link(%s, %s): %v, want %s", c.adapter, c.path, err, c.code)
		}
	}
}

func TestPushRequiresEnrolment(t *testing.T) {
	f := newFixture(t)
	var opErr *daemon.OpError
	if _, err := f.ops.Push(context.Background()); !errors.As(err, &opErr) || opErr.Code != daemon.CodeNotEnrolled {
		t.Errorf("push: %v", err)
	}
	if _, err := f.ops.Sync(context.Background()); !errors.As(err, &opErr) || opErr.Code != daemon.CodeNotEnrolled {
		t.Errorf("sync: %v", err)
	}
	if _, err := f.ops.Finish(context.Background(), ""); !errors.As(err, &opErr) || opErr.Code != daemon.CodeNotEnrolled {
		t.Errorf("finish: %v", err)
	}
	if _, err := f.ops.Finish(context.Background(), "no-such-emulator"); !errors.As(err, &opErr) || opErr.Code != daemon.CodeUnknownAdapter {
		t.Errorf("finish of an unknown emulator: %v", err)
	}
	if _, err := f.ops.Saves(context.Background()); !errors.As(err, &opErr) || opErr.Code != daemon.CodeNotEnrolled {
		t.Errorf("saves: %v", err)
	}
	// The loop of the Daemon does nothing before enrolment.
	f.tick()
	if _, err := os.Stat(filepath.Join(f.stateDir, "versions")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a tick before enrolment wrote archives: %v", err)
	}
}

func TestEnroll(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	var opErr *daemon.OpError
	for _, c := range []struct{ url, token, code string }{
		{"http://sync.example", servicetest.Token, daemon.CodeInvalidServerURL},
		{svc.URL, "ssd_short", daemon.CodeInvalidDeviceToken},
		{svc.URL, "ssd_" + strings.Repeat("Z", 43), daemon.CodeInvalidDeviceToken},
	} {
		if _, err := f.ops.Enroll(context.Background(), c.url, c.token); !errors.As(err, &opErr) || opErr.Code != c.code {
			t.Errorf("Enroll(%s): %v, want %s", c.url, err, c.code)
		}
	}
	if f.state().Enrolled() {
		t.Fatal("a failed enrolment was stored")
	}
	res, err := f.ops.Enroll(context.Background(), svc.URL+"/", " "+servicetest.Token+"\n")
	if err != nil {
		t.Fatal(err)
	}
	if res.PlayerID != servicetest.PlayerID || res.DeviceID != servicetest.DeviceID || res.ServerURL != svc.URL {
		t.Errorf("enroll result %+v", res)
	}
	st := f.state()
	if st.DeviceToken != servicetest.Token || st.PlayerID != servicetest.PlayerID {
		t.Errorf("state %+v", st)
	}
}

// E02-REQ-10, E02-REQ-11, E02-REQ-14: first sync sets the Heads, each
// Version is uploaded once; a second sync sends nothing; a stale base gives
// a conflict and keeps the base; the conflict is the same at the next sync.
func TestPushAndConflict(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	synthtest.EdenAndLichii(t, f.appdata)
	f.enroll(svc)
	f.scan()

	items := f.push()
	if len(items) != 4 {
		t.Fatalf("items %+v", items)
	}
	for k, it := range items {
		// Eden sends each Version; Lichii holds the same ones: nothing to do.
		wantAction := daemon.ActionUpload
		if it.Adapter == "lichii" {
			wantAction = daemon.ActionNothing
		}
		if it.State != daemon.StateUpToDate || it.Action != wantAction || it.VersionID == "" || it.Head != it.VersionID {
			t.Errorf("%s: %+v", k, it)
		}
	}
	if svc.Puts() != 2 || svc.Commits() != 2 {
		t.Errorf("%d archives uploaded and %d commits, want 2 (one per distinct Version)", svc.Puts(), svc.Commits())
	}
	headA, _ := svc.Head(keyA())
	if headA != items["eden/"+synthtest.TitleA].VersionID {
		t.Errorf("Head of A %s", headA)
	}

	for k, it := range f.push() {
		if it.State != daemon.StateUpToDate || it.Action != daemon.ActionNothing {
			t.Errorf("second push %s: %+v", k, it)
		}
	}
	if svc.Puts() != 2 || svc.Commits() != 2 {
		t.Errorf("second push sent again (%d archives, %d commits)", svc.Puts(), svc.Commits())
	}

	// Another Device moves the Head of A; Eden then saves new progress.
	other := "sha256:" + strings.Repeat("c", 64)
	svc.SetHead(keyA(), other)
	synthtest.SwitchSave(t, f.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "new progress"})
	edenBefore := snapshot(t, f.dir("eden", synthtest.TitleA))
	lichiiBefore := snapshot(t, f.dir("lichii", synthtest.TitleA))
	items = f.push()
	eden := items["eden/"+synthtest.TitleA]
	if eden.State != daemon.StateConflict || eden.Action != daemon.ActionConflict || eden.Head != other || eden.ConflictID == "" {
		t.Errorf("stale base: %+v", eden)
	}
	// The whole Save is in conflict; nothing is written in either folder.
	if lichii := items["lichii/"+synthtest.TitleA]; lichii.State != daemon.StateConflict || lichii.Written {
		t.Errorf("unchanged Lichii save: %+v", lichii)
	}
	if lichii := items["lichii/"+synthtest.TitleB]; lichii.State != daemon.StateUpToDate {
		t.Errorf("save B: %+v", lichii)
	}
	sameTree(t, edenBefore, snapshot(t, f.dir("eden", synthtest.TitleA)))
	sameTree(t, lichiiBefore, snapshot(t, f.dir("lichii", synthtest.TitleA)))
	for _, b := range f.state().Bindings {
		if b.TitleID == synthtest.TitleA && (b.BaseVersionID == nil || *b.BaseVersionID != headA) {
			t.Errorf("a conflict changed the base of %s: %v", b.Adapter, b.BaseVersionID)
		}
	}
	puts := svc.Puts()
	again := f.push()["eden/"+synthtest.TitleA]
	if again.State != daemon.StateConflict || again.ConflictID != eden.ConflictID {
		t.Errorf("repeated push: %+v, want the same conflict %s", again, eden.ConflictID)
	}
	if svc.Puts() != puts || len(svc.Conflicts(keyA())) != 1 {
		t.Errorf("repeated push: %d archives (want %d), conflicts %+v", svc.Puts(), puts, svc.Conflicts(keyA()))
	}
}

// E02-REQ-06, E02-REQ-07, INV-1, INV-2: keys and ROMs never leave the
// device; a folder with nothing to send is up to date ("empty"), also once
// the player deleted it; the versions folder keeps only the archive of the known Head.
func TestPushScopeEmptyAndAbsent(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	synthtest.SwitchSave(t, f.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{
		"save.bin": "progress", "prod.keys": "secret", "jeu.nsp": "rom",
	})
	onlyKeys := synthtest.SwitchSave(t, f.appdata, "eden", synthtest.ProfileA, synthtest.TitleB, map[string]string{"title.keys": "secret"})
	f.enroll(svc)
	f.scan()

	items := f.push()
	a := items["eden/"+synthtest.TitleA]
	if !sent(a) || a.ExcludedFiles != 2 {
		t.Errorf("save with keys and a ROM: %+v, want sent with 2 files left out", a)
	}
	if it := items["eden/"+synthtest.TitleB]; it.State != daemon.StateUpToDate || it.Cause != daemon.CauseEmpty || it.VersionID != "" || it.ExcludedFiles != 1 {
		t.Errorf("only keys: %+v, want up_to_date (empty) with 1 file left out", it)
	}
	if svc.Puts() != 1 {
		t.Errorf("%d archives uploaded, want 1", svc.Puts())
	}
	if err := os.RemoveAll(onlyKeys); err != nil {
		t.Fatal(err)
	}
	if it := f.push()["eden/"+synthtest.TitleB]; it.State != daemon.StateUpToDate || it.Cause != daemon.CauseEmpty {
		t.Errorf("removed folder: %+v", it)
	}
	if _, err := os.Stat(onlyKeys); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the removed folder came back: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(f.stateDir, "versions"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if want := strings.TrimPrefix(a.VersionID, "sha256:") + ".tar.zst"; len(names) != 1 || names[0] != want {
		t.Errorf("versions folder %v, want only the known Head %s", names, want)
	}
}

// sameTree reports every difference between two snapshots.
func sameTree(t *testing.T, before, after map[string]string) {
	t.Helper()
	if len(after) != len(before) {
		t.Errorf("the folder changed: %d entries before, %d after", len(before), len(after))
	}
	for p, v := range before {
		if after[p] != v {
			t.Errorf("%s changed", p)
		}
	}
}

func TestSaves(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	synthtest.EdenAndLichii(t, f.appdata)
	f.enroll(svc)
	f.scan()
	f.push()
	out, err := f.ops.Saves(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Saves) != 2 || out.Saves[0].Head == nil {
		t.Errorf("saves %+v", out)
	}
}
