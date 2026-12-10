package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/localapi"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// Tests of syncsave run (story 4.3). The command run is this test binary
// itself, copied under a folder whose path holds spaces: with
// helperOutEnv set, TestMain runs the helper instead of the tests.

// Environment of the helper.
const (
	helperOutEnv   = "SYNCSAVE_RUN_HELPER_OUT"   // file where the helper writes its report
	helperSaveEnv  = "SYNCSAVE_RUN_HELPER_SAVE"  // save file it reads at start, as an emulator does
	helperStateEnv = "SYNCSAVE_RUN_HELPER_STATE" // state.json it reads at start (optional)
	helperWriteEnv = "SYNCSAVE_RUN_HELPER_WRITE" // content it writes into the save file (optional)
	helperExitEnv  = "SYNCSAVE_RUN_HELPER_EXIT"  // its exit code
)

// helperReport is what the helper saw when it started.
type helperReport struct {
	Args        []string `json:"args"`
	Save        string   `json:"save"`
	SaveMissing bool     `json:"save_missing"`
	State       string   `json:"state"`
	StartedAt   int64    `json:"started_at"`
}

func TestMain(m *testing.M) {
	if os.Getenv(helperOutEnv) != "" {
		os.Exit(runHelper())
	}
	os.Exit(m.Run())
}

// runHelper is the simulated emulator: it reads the save file at start,
// reports its arguments and what it read, writes the save when asked and
// exits with the code asked.
func runHelper() int {
	rep := helperReport{Args: os.Args[1:], StartedAt: time.Now().UnixNano()}
	if rep.Args == nil {
		rep.Args = []string{}
	}
	save := os.Getenv(helperSaveEnv)
	if b, err := os.ReadFile(save); err != nil {
		rep.SaveMissing = true
	} else {
		rep.Save = string(b)
	}
	if p := os.Getenv(helperStateEnv); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			rep.State = string(b)
		}
	}
	raw, err := json.Marshal(rep)
	if err != nil {
		return 98
	}
	if err := os.WriteFile(os.Getenv(helperOutEnv), raw, 0o600); err != nil {
		return 98
	}
	if w := os.Getenv(helperWriteEnv); w != "" {
		if err := os.WriteFile(save, []byte(w), 0o644); err != nil {
			return 97
		}
	}
	code, err := strconv.Atoi(os.Getenv(helperExitEnv))
	if err != nil {
		return 0
	}
	return code
}

// helper copies this test binary as eden.exe under a folder whose path
// holds spaces, as an emulator installed in Program Files, and returns its
// path and the file of its report.
func helper(t *testing.T) (exe, out string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "Program Files (x86)", "Eden Emu")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	exe = filepath.Join(dir, "eden.exe")
	src, err := os.Open(self)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	dst, err := os.OpenFile(exe, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		t.Fatal(err)
	}
	if err := dst.Close(); err != nil {
		t.Fatal(err)
	}
	out = filepath.Join(t.TempDir(), "report.json")
	t.Setenv(helperOutEnv, out)
	t.Setenv(helperWriteEnv, "")
	t.Setenv(helperExitEnv, "0")
	t.Setenv(helperStateEnv, "")
	return exe, out
}

func readReport(t *testing.T, out string) helperReport {
	t.Helper()
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("the command did not run: %v", err)
	}
	var rep helperReport
	if err := json.Unmarshal(raw, &rep); err != nil {
		t.Fatal(err)
	}
	return rep
}

// enrollWith enrols dv with one of the device tokens of the fake Service.
func (dv *device) enrollWith(svc *servicetest.Service, token string) {
	dv.t.Helper()
	tokenFile := filepath.Join(dv.t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte(token), 0o600); err != nil {
		dv.t.Fatal(err)
	}
	if r := dv.run("", "enroll", "--server", svc.URL, "--token-file", tokenFile); r.code != 0 {
		dv.t.Fatalf("enroll (code %d): %s", r.code, r.stderr)
	}
}

// edenSave is the save file of TitleA in Eden on dv.
func (dv *device) edenSave() string {
	return filepath.Join(dv.appdata, "eden", filepath.FromSlash(synthtest.SaveRoot), synthtest.ProfileA, synthtest.TitleA, "save.bin")
}

// twoPCs gives a PC that sent its saves to svc, and a second device of the
// same player whose Eden folder of TitleA is empty (a game never played
// there), enrolled and scanned.
func twoPCs(t *testing.T) (svc *servicetest.Service, b *device) {
	t.Helper()
	svc = servicetest.New(t)
	a := newDevice(t)
	synthtest.EdenAndLichii(t, a.appdata)
	a.enroll(svc)
	a.run("", "scan")
	if r := a.run("", "sync"); r.code != 0 {
		t.Fatalf("sync of the PC (code %d): %s %s", r.code, r.stdout, r.stderr)
	}
	b = newDevice(t)
	synthtest.SwitchSave(t, b.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, nil)
	b.enrollWith(svc, servicetest.Token2)
	if r := b.run("", "scan"); r.code != 0 {
		t.Fatalf("scan of the second device (code %d): %s", r.code, r.stderr)
	}
	return svc, b
}

// E04-REQ-99, E04-REQ-101, E04-REQ-102, story criteria: syncsave run
// writes the Head into the folder before the command starts (the helper
// reads it at start), passes the arguments as they are (spaces, quotes, a
// Windows path) to a command whose path holds spaces, exits with its code
// (0, then 3) and sends the save the command wrote, with the delay measured
// on the monotonic clock (OKR-4) and the session recorded (OKR-3).
func TestRunFetchesBeforeAndSendsAfter(t *testing.T) {
	svc, b := twoPCs(t)
	exe, out := helper(t)
	t.Setenv(helperSaveEnv, b.edenSave())
	args := []string{"two words", `say "hi"`, `C:\Program Files\Eden Emu\keys`, "", "--state-dir", "-x"}

	r := b.run("", append([]string{"run", "--"}, append([]string{exe}, args...)...)...)
	if r.code != 0 {
		t.Fatalf("run (code %d): %s %s", r.code, r.stdout, r.stderr)
	}
	rep := readReport(t, out)
	if !slices.Equal(rep.Args, args) {
		t.Errorf("arguments received %q, want %q", rep.Args, args)
	}
	if rep.SaveMissing || rep.Save != "progress of game A" {
		t.Errorf("the command read %q (missing %v) at start, want the Head of the PC", rep.Save, rep.SaveMissing)
	}

	t.Setenv(helperExitEnv, "3")
	t.Setenv(helperWriteEnv, "played through syncsave run")
	r = b.run("", "run", "--", exe)
	if r.code != 3 {
		t.Fatalf("run exited with %d, want 3 (the code of the command): %s %s", r.code, r.stdout, r.stderr)
	}
	m, err := version.Build(filepath.Dir(b.edenSave()), []string{"**"})
	if err != nil {
		t.Fatal(err)
	}
	played, err := m.ID()
	if err != nil {
		t.Fatal(err)
	}

	if head, _ := svc.Head(runKeyA); head != played {
		t.Errorf("Head %s after the command, want the save it wrote %s", head, played)
	}
	st := b.state()
	if n := len(st.UploadDelays); n == 0 || st.UploadDelays[n-1].VersionID != played || st.UploadDelays[n-1].Interrupted {
		t.Errorf("upload delays %+v, want a measured delay for %s", st.UploadDelays, played)
	}
	ss := st.Sessions
	if len(ss) != 2 {
		t.Fatalf("sessions %+v, want two", ss)
	}
	if s := ss[1]; s.Adapter != "eden" || s.Fetch != state.FetchOK || s.Upload != state.UploadSent || !s.Unattended || s.DurationMS == nil || s.Interrupted {
		t.Errorf("session of the second run %+v", s)
	}
	if len(st.OpenSessions) != 0 {
		t.Errorf("sessions left open %v", st.OpenSessions)
	}
	if s := r.stdout + r.stderr; strings.Contains(s, b.appdata) || strings.Contains(s, servicetest.Token2) {
		t.Errorf("the output of syncsave run holds a path or the token:\n%s", s)
	}
}

// E04-REQ-100, INV-9: the Service takes every call and never answers: the
// command starts once the gate passed (shortened to 300 ms), the save is
// unverified (offline) when it starts, and syncsave run says so on stderr.
// The Service answers again only once the command has started: the command
// cannot owe its start to an answer, and the upload after it does not wait
// for the time limits of the calls.
func TestRunGatePassed(t *testing.T) {
	svc, b := twoPCs(t)
	exe, out := helper(t)
	t.Setenv(helperSaveEnv, b.edenSave())
	t.Setenv(helperStateEnv, filepath.Join(b.stateDir(), state.FileName))
	svc.Hang()
	defer svc.Up()
	done, watched := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(watched)
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		for {
			if _, err := os.Stat(out); err == nil {
				svc.Up()
				return
			}
			select {
			case <-done:
				return
			case <-tick.C:
			}
		}
	}()
	start := time.Now()
	r := b.runDeps(deps{RunGate: 300 * time.Millisecond}, "run", "--", exe)
	close(done)
	<-watched
	if r.code != 0 {
		t.Fatalf("run (code %d): %s %s", r.code, r.stdout, r.stderr)
	}
	rep := readReport(t, out)
	// Without the gate, the command would wait for the time limit of a call
	// to the Service (30 s); the margin leaves room for a slow start of the
	// process on a busy machine.
	if waited := time.Duration(rep.StartedAt - start.UnixNano()); waited > 20*time.Second {
		t.Errorf("the command started %v after syncsave run, want the gate of 300 ms", waited)
	}
	if !strings.Contains(r.stderr, "not verified") {
		t.Errorf("stderr does not say the saves are not verified:\n%s", r.stderr)
	}
	var st state.State
	if err := json.Unmarshal([]byte(rep.State), &st); err != nil {
		t.Fatalf("state seen by the command: %v", err)
	}
	found := false
	for _, bd := range st.Bindings {
		if bd.Adapter == "eden" && bd.TitleID == synthtest.TitleA {
			found = true
			if bd.State != daemon.StateUnverified || bd.Cause != daemon.CauseOffline {
				t.Errorf("Binding when the command started: %s (%s), want unverified (offline)", bd.State, bd.Cause)
			}
		}
	}
	if !found {
		t.Error("no Binding of Eden in the state seen by the command")
	}
	if !rep.SaveMissing {
		t.Errorf("something was written before the command: %q", rep.Save)
	}
}

// fakeLauncher is a running Daemon seen through its local API: the launch
// operations of story 4.3, Prepare and Finish. The other operations are
// not called: the embedded Executor is nil.
type fakeLauncher struct {
	daemon.Executor

	mu    sync.Mutex
	calls []string

	launch    daemon.LaunchResult
	launchErr error
	// waiting is the number of LaunchState answers that still wait.
	waiting int
	// onState runs at each LaunchState, with its rank from 1.
	onState   func(n int)
	states    int
	finishErr error
	// onLaunch runs in Launch, before its answer.
	onLaunch func()
	// hangState makes LaunchState wait for the end of its context, as a
	// Daemon that stopped answering.
	hangState bool
}

func (f *fakeLauncher) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
}

func (f *fakeLauncher) recorded() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *fakeLauncher) Launch(_ context.Context, req daemon.LaunchRequest) (daemon.LaunchResult, error) {
	f.record("launch " + req.Adapter + "|" + req.Executable)
	if f.onLaunch != nil {
		f.onLaunch()
	}
	return f.launch, f.launchErr
}

func (f *fakeLauncher) LaunchState(ctx context.Context, id string) (daemon.LaunchState, error) {
	f.mu.Lock()
	f.states++
	n := f.states
	hook := f.onState
	f.mu.Unlock()
	f.record("state " + id)
	if hook != nil {
		hook(n)
	}
	if f.hangState {
		<-ctx.Done()
		return daemon.LaunchState{}, ctx.Err()
	}
	if n <= f.waiting {
		return daemon.LaunchState{LaunchID: id, Waiting: true, Conflicts: []protocol.SaveKey{runKeyA}}, nil
	}
	return daemon.LaunchState{LaunchID: id, Conflicts: []protocol.SaveKey{}}, nil
}

func (f *fakeLauncher) Launches(context.Context) (daemon.LaunchesResult, error) {
	f.record("launches")
	return daemon.LaunchesResult{Launches: []daemon.LaunchState{}}, nil
}

func (f *fakeLauncher) ReleaseLaunch(_ context.Context, id string) (daemon.LaunchState, error) {
	f.record("release " + id)
	return daemon.LaunchState{LaunchID: id, Conflicts: []protocol.SaveKey{}}, nil
}

func (f *fakeLauncher) Prepare(_ context.Context, adapter string) (daemon.SyncResult, error) {
	f.record("prepare " + adapter)
	return daemon.SyncResult{Items: []daemon.SyncItem{}}, nil
}

func (f *fakeLauncher) Finish(_ context.Context, adapter string) (daemon.SyncResult, error) {
	f.record("finish " + adapter)
	return daemon.SyncResult{Items: []daemon.SyncItem{}}, f.finishErr
}

const runLaunchID = "fedcba9876543210fedcba9876543210"

// runKeyA is the key of the save of TitleA in Eden.
var runKeyA = protocol.SaveKey{System: "switch", TitleID: synthtest.TitleA, FormatFamily: "switch-save-fs", Slot: "account"}

// E04-REQ-103, E04-REQ-104: a Daemon holds the state folder and the launch
// waits for a choice in the application: syncsave run says so, polls the
// launch, starts the command only once the launch waits no more, then
// finishes the emulator the Daemon resolved from the executable.
func TestRunWaitsForTheChoice(t *testing.T) {
	dv := newDevice(t)
	exe, out := helper(t)
	t.Setenv(helperSaveEnv, dv.edenSave())
	f := &fakeLauncher{
		launch:  daemon.LaunchResult{LaunchID: runLaunchID, Adapter: "eden", Waiting: true, Conflicts: []protocol.SaveKey{runKeyA}, Sync: daemon.SyncResult{Items: []daemon.SyncItem{}}},
		waiting: 2,
	}
	f.onState = func(int) {
		if _, err := os.Stat(out); err == nil {
			t.Error("the command started while the launch waited")
		}
	}
	r := dv.runDeps(deps{Executor: f}, "run", "--", exe)
	if r.code != 0 {
		t.Fatalf("run (code %d): %s %s", r.code, r.stdout, r.stderr)
	}
	readReport(t, out)
	want := []string{"launch |eden.exe", "state " + runLaunchID, "state " + runLaunchID, "state " + runLaunchID, "finish eden"}
	if got := f.recorded(); !slices.Equal(got, want) {
		t.Errorf("operations %q, want %q", got, want)
	}
	if !strings.Contains(r.stderr, "choose one in the SyncSave window") {
		t.Errorf("stderr does not ask for the choice:\n%s", r.stderr)
	}

	// --emulator names the emulator; a Conflict without the application
	// waits for nothing and is reported.
	f2 := &fakeLauncher{launch: daemon.LaunchResult{Adapter: "lichii", Conflicts: []protocol.SaveKey{runKeyA}, Sync: daemon.SyncResult{Items: []daemon.SyncItem{}}}}
	r = dv.runDeps(deps{Executor: f2}, "run", "--emulator", "lichii", "--", exe)
	if r.code != 0 || !strings.Contains(r.stderr, "1 save of this game has two versions") {
		t.Errorf("run without the application (code %d):\n%s", r.code, r.stderr)
	}
	if got := f2.recorded(); !slices.Equal(got, []string{"launch lichii|eden.exe", "finish lichii"}) {
		t.Errorf("operations %q", got)
	}
}

// Story 4.3: the command is never held back by SyncSave: a launch that
// fails starts the command with a warning; a Daemon older than story 4.3
// (404 not_found) gets a prepare; a finish that fails is a warning and the
// code of the command stays.
func TestRunNeverBlocksTheCommand(t *testing.T) {
	dv := newDevice(t)
	exe, out := helper(t)
	t.Setenv(helperSaveEnv, dv.edenSave())
	t.Setenv(helperExitEnv, "5")

	f := &fakeLauncher{launchErr: errors.New("cannot reach the SyncSave daemon"), finishErr: errors.New("cannot reach the SyncSave daemon")}
	r := dv.runDeps(deps{Executor: f}, "run", "--", exe, "x")
	if r.code != 5 {
		t.Errorf("run exited with %d, want 5: %s", r.code, r.stderr)
	}
	readReport(t, out)
	if !strings.Contains(r.stderr, warnUnverified) || !strings.Contains(r.stderr, "were not sent") {
		t.Errorf("stderr lacks the warnings:\n%s", r.stderr)
	}
	if got := f.recorded(); !slices.Equal(got, []string{"launch |eden.exe", "finish "}) {
		t.Errorf("operations %q", got)
	}

	if err := os.Remove(out); err != nil {
		t.Fatal(err)
	}
	old := &fakeLauncher{launchErr: &daemon.OpError{Code: localapi.CodeNotFound, Message: "not found"}}
	r = dv.runDeps(deps{Executor: old}, "run", "--emulator", "eden", "--", exe)
	if r.code != 5 {
		t.Errorf("run with an older Daemon exited with %d: %s", r.code, r.stderr)
	}
	readReport(t, out)
	if got := old.recorded(); !slices.Equal(got, []string{"launch eden|eden.exe", "prepare eden", "finish eden"}) {
		t.Errorf("operations with an older Daemon %q", got)
	}
}

// Story 4.3: a Ctrl+C while the launch waits starts nothing, releases the
// launch and exits with 130; a command that cannot start exits with 127
// without a finish.
func TestRunInterruptedAndCommandMissing(t *testing.T) {
	dv := newDevice(t)
	exe, out := helper(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f := &fakeLauncher{
		launch:  daemon.LaunchResult{LaunchID: runLaunchID, Adapter: "eden", Waiting: true, Conflicts: []protocol.SaveKey{runKeyA}, Sync: daemon.SyncResult{Items: []daemon.SyncItem{}}},
		waiting: 100,
		onState: func(n int) {
			if n == 2 {
				cancel()
			}
		},
	}
	r := dv.runDeps(deps{Executor: f, Context: ctx}, "run", "--", exe)
	if r.code != exitInterrupted {
		t.Errorf("run interrupted exited with %d, want 130: %s", r.code, r.stderr)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("the command started after a Ctrl+C")
	}
	calls := f.recorded()
	if len(calls) == 0 || calls[len(calls)-1] != "release "+runLaunchID || slices.Contains(calls, "finish eden") {
		t.Errorf("operations after a Ctrl+C %q", calls)
	}

	g := &fakeLauncher{launch: daemon.LaunchResult{Adapter: "eden", Conflicts: []protocol.SaveKey{}, Sync: daemon.SyncResult{Items: []daemon.SyncItem{}}}}
	missing := filepath.Join(t.TempDir(), "no such emulator.exe")
	r = dv.runDeps(deps{Executor: g}, "run", "--", missing)
	if r.code != exitCannotStart || !strings.Contains(r.stderr, "cannot start the command") {
		t.Errorf("missing command (code %d):\n%s", r.code, r.stderr)
	}
	if got := g.recorded(); !slices.Equal(got, []string{"launch |no such emulator.exe"}) {
		t.Errorf("operations for a missing command %q", got)
	}
}

// Story 4.3, follow-up review: the wait for a choice never holds the game
// back. A Daemon that stops answering a poll lets the command start once
// the gate passed; a Daemon that keeps a launch waiting past its own bound
// lets it start after runWaitCap on the monotonic clock, and the launch is
// released; a Ctrl+C that comes with the answer of the launch starts
// nothing and releases it.
func TestRunWaitNeverHoldsTheGame(t *testing.T) {
	dv := newDevice(t)
	exe, out := helper(t)
	waiting := daemon.LaunchResult{LaunchID: runLaunchID, Adapter: "eden", Waiting: true, Conflicts: []protocol.SaveKey{runKeyA}, Sync: daemon.SyncResult{Items: []daemon.SyncItem{}}}

	hung := &fakeLauncher{launch: waiting, hangState: true}
	r := dv.runDeps(deps{Executor: hung, RunGate: 50 * time.Millisecond}, "run", "--", exe)
	if r.code != 0 || !strings.Contains(r.stderr, "stopped answering") {
		t.Errorf("run with a Daemon that stopped answering (code %d):\n%s", r.code, r.stderr)
	}
	readReport(t, out)
	if got := hung.recorded(); !slices.Equal(got, []string{"launch |eden.exe", "state " + runLaunchID, "finish eden"}) {
		t.Errorf("operations with a Daemon that stopped answering %q", got)
	}

	if err := os.Remove(out); err != nil {
		t.Fatal(err)
	}
	clock := &instantClock{}
	stuck := &fakeLauncher{launch: waiting, waiting: 1 << 30}
	r = dv.runDeps(deps{Executor: stuck, Clock: clock, RunPoll: time.Minute}, "run", "--", exe)
	if r.code != 0 || !strings.Contains(r.stderr, "no choice was made in time") {
		t.Errorf("run with a launch that waits for ever (code %d):\n%s", r.code, r.stderr)
	}
	readReport(t, out)
	if waited := clock.Now(); waited <= runWaitCap || waited > runWaitCap+time.Minute {
		t.Errorf("the command started after %v of waiting, want just past %v", waited, runWaitCap)
	}
	calls := stuck.recorded()
	if n := len(calls); n < 3 || calls[n-2] != "release "+runLaunchID || calls[n-1] != "finish eden" {
		t.Errorf("operations with a launch that waits for ever %q", calls)
	}

	if err := os.Remove(out); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	late := &fakeLauncher{launch: waiting, onLaunch: cancel}
	r = dv.runDeps(deps{Executor: late, Context: ctx}, "run", "--", exe)
	if r.code != exitInterrupted {
		t.Errorf("Ctrl+C with the answer of the launch: exit %d, want 130: %s", r.code, r.stderr)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("the command started after a Ctrl+C")
	}
	if got := late.recorded(); !slices.Equal(got, []string{"launch |eden.exe", "release " + runLaunchID}) {
		t.Errorf("operations after a Ctrl+C with the answer %q", got)
	}
}

// Story 4.3: syncsave run needs a command after --.
func TestRunUsage(t *testing.T) {
	dv := newDevice(t)
	for _, args := range [][]string{{"run"}, {"run", "--"}, {"run", "eden.exe"}, {"run", "--nope", "--", "x"}, {"run", "extra", "--", "x"}} {
		if r := dv.runWith(&fakeLauncher{}, args...); r.code != 2 {
			t.Errorf("%q: exit code %d, want 2 (stderr %q)", args, r.code, r.stderr)
		}
	}
	if r := dv.run("", "help"); !strings.Contains(r.stdout, "syncsave run [--emulator ID] -- <command> [args...]") {
		t.Errorf("help lacks syncsave run:\n%s", r.stdout)
	}
	for _, c := range []struct{ path, goos, want string }{
		{`C:\Program Files\Eden Emu\eden.exe`, "windows", "eden.exe"},
		{"/opt/Eden Emu/eden", "linux", "eden"},
		{`dir\eden`, "linux", `dir\eden`},
		{"eden.exe", "windows", "eden.exe"},
	} {
		if got := baseName(c.path, c.goos); got != c.want {
			t.Errorf("baseName(%q, %s) = %q, want %q", c.path, c.goos, got, c.want)
		}
	}
}

// AD-16, story criterion: syncsave status leaves the sessions a restart
// cut out of the count, and says how many there are.
func TestStatusCountsInterruptedSessionsApart(t *testing.T) {
	var out bytes.Buffer
	printStatus(&out, daemon.StatusResult{Sessions: []state.Session{
		{Adapter: "eden", Fetch: state.FetchOK, Upload: state.UploadSent, DurationMS: ptr(int64(60000)), Unattended: true},
		{Adapter: "eden", Fetch: state.FetchOK, Upload: state.UploadNothing, Interrupted: true},
		{Adapter: "lichii", Fetch: state.FetchConflict, Upload: state.UploadNothing},
	}})
	s := out.String()
	if !strings.Contains(s, "\n2 sessions, 1 without intervention.\n") || !strings.Contains(s, "1 session interrupted by a restart of the daemon, left out of the count.\n") {
		t.Errorf("status:\n%s", s)
	}
}
