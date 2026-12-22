package main

import (
	"context"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// cliPassword is the app password of these tests: it must never be printed.
const cliPassword = "nc-app-Zq8r-Wt4p-Kd2m-Jv6s"

const cliStorageURL = "https://cloud.example.test/remote.php/dav/files/alice/"

// storageCLIExec answers the storage operations with canned results and
// records the requests the commands passed. StorageStatus gives statuses
// in order, then the last one again. The other operations are not called:
// the embedded Executor is nil.
type storageCLIExec struct {
	daemon.Executor

	mu       sync.Mutex
	calls    []string
	reqs     []daemon.StorageRequest
	connect  daemon.StorageStatus
	err      error
	statuses []daemon.StorageStatus
	errs     []error
	polls    int
}

func (f *storageCLIExec) record(call string, req daemon.StorageRequest) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
	f.reqs = append(f.reqs, req)
}

func (f *storageCLIExec) recorded() ([]string, []daemon.StorageRequest) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls), slices.Clone(f.reqs)
}

func (f *storageCLIExec) ConnectStorage(_ context.Context, req daemon.StorageRequest) (daemon.StorageStatus, error) {
	f.record("connect", req)
	return f.connect, f.err
}

func (f *storageCLIExec) ReconnectStorage(_ context.Context, req daemon.StorageRequest) (daemon.StorageStatus, error) {
	f.record("reconnect", req)
	return f.connect, f.err
}

func (f *storageCLIExec) StorageStatus(context.Context) (daemon.StorageStatus, error) {
	f.record("status", daemon.StorageRequest{})
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.statuses) == 0 {
		return daemon.StorageStatus{}, f.err
	}
	i := min(f.polls, len(f.statuses)-1)
	f.polls++
	var err error
	if i < len(f.errs) {
		err = f.errs[i]
	}
	return f.statuses[i], err
}

// plainExec has no storage operations, as an older Daemon.
type plainExec struct{ daemon.Executor }

// noBrowser replaces openBrowser for one test and records the addresses.
func noBrowser(t *testing.T) *[]string {
	t.Helper()
	var opened []string
	saved := openBrowser
	openBrowser = func(address string) error {
		opened = append(opened, address)
		return nil
	}
	t.Cleanup(func() { openBrowser = saved })
	return &opened
}

func connected() daemon.StorageStatus {
	return daemon.StorageStatus{State: daemon.StorageConnected, Kind: "webdav", URL: cliStorageURL, Username: "alice"}
}

func checkNoPassword(t *testing.T, r result) {
	t.Helper()
	if strings.Contains(r.stdout+r.stderr, cliPassword) {
		t.Errorf("the app password is printed:\n%s%s", r.stdout, r.stderr)
	}
}

// E08-REQ-12: the storage commands refuse bad arguments with exit code 2
// before reading the password or creating the state folder; there is no
// --password flag; the help lists the commands.
func TestStorageUsage(t *testing.T) {
	dv := newDevice(t)
	f := &storageCLIExec{connect: connected()}
	for _, args := range [][]string{
		{"storage"},
		{"storage", "disconnect"},
		{"storage", "connect"},
		{"storage", "connect", "--url", cliStorageURL},
		{"storage", "connect", "--user", "alice"},
		{"storage", "connect", "--url", cliStorageURL, "--user", "alice", "--password", cliPassword},
		{"storage", "connect", "--url", cliStorageURL, "--user", "alice", "--password=" + cliPassword},
		{"storage", "reconnect", "--password", cliPassword},
		{"storage", "connect", "--nextcloud", "https://cloud.example.test", "--url", cliStorageURL},
		{"storage", "status", "extra"},
		{"storage", "status", "--url", cliStorageURL},
	} {
		r := dv.runDeps(deps{Executor: f, Stdin: strings.NewReader(cliPassword + "\n")}, args...)
		if r.code != 2 {
			t.Errorf("%q: exit code %d, want 2 (%s)", args, r.code, r.stderr)
		}
		if strings.Contains(r.stdout, cliPassword) {
			t.Errorf("%q: the app password is printed on stdout", args)
		}
	}
	r := dv.runDeps(deps{Executor: f}, "storage", "connect", "--url", cliStorageURL, "--user", "alice", "--password", "x")
	if !strings.Contains(r.stderr, "flag provided but not defined: -password") {
		t.Errorf("--password is not refused as an unknown flag:\n%s", r.stderr)
	}
	if calls, _ := f.recorded(); len(calls) != 0 {
		t.Errorf("operations ran on usage errors: %q", calls)
	}
	if _, err := os.Stat(dv.stateDir()); err == nil {
		t.Error("the state folder was created on a usage error")
	}
	for _, want := range []string{"syncsave storage connect --url URL --user N", "syncsave storage connect --nextcloud URL", "syncsave storage status", "syncsave storage reconnect"} {
		if !strings.Contains(usage, want) {
			t.Errorf("the help lacks %q", want)
		}
	}
	if strings.Contains(usage, "--password") {
		t.Error("the help names a --password flag")
	}
}

// E08-REQ-01, E08-REQ-12: storage connect reads the app password on
// standard input, one line without its line end, and passes it to the
// operation; nothing printed holds it.
func TestStorageConnectReadsStandardInput(t *testing.T) {
	for _, input := range []string{cliPassword, cliPassword + "\n", cliPassword + "\r\n", cliPassword + "\nsecond line\n"} {
		dv := newDevice(t)
		f := &storageCLIExec{connect: connected()}
		r := dv.runDeps(deps{Executor: f, Stdin: strings.NewReader(input)}, "storage", "connect", "--url", cliStorageURL, "--user", "alice")
		if r.code != 0 {
			t.Fatalf("input %q: exit code %d: %s", input, r.code, r.stderr)
		}
		calls, reqs := f.recorded()
		if !slices.Equal(calls, []string{"connect"}) {
			t.Fatalf("input %q: calls %q", input, calls)
		}
		want := daemon.StorageRequest{URL: cliStorageURL, Username: "alice", Password: cliPassword}
		if reqs[0] != want {
			t.Errorf("input %q: request %v, want the password without its line end", input, reqs[0])
		}
		if !strings.Contains(r.stdout, "Storage connected: webdav "+cliStorageURL+" as alice.") {
			t.Errorf("input %q: output:\n%s", input, r.stdout)
		}
		checkNoPassword(t, r)
	}

	// An empty password is refused before any operation.
	dv := newDevice(t)
	f := &storageCLIExec{connect: connected()}
	for _, input := range []string{"", "\n", "\r\n"} {
		r := dv.runDeps(deps{Executor: f, Stdin: strings.NewReader(input)}, "storage", "connect", "--url", cliStorageURL, "--user", "alice")
		if r.code != 1 || !strings.Contains(r.stderr, "empty") {
			t.Errorf("input %q: exit %d, stderr %q", input, r.code, r.stderr)
		}
	}
	if calls, _ := f.recorded(); len(calls) != 0 {
		t.Errorf("operations ran without a password: %q", calls)
	}

	// A refusal of the storage is printed with its message, never the
	// password.
	refused := &storageCLIExec{err: &daemon.OpError{Code: daemon.CodeStorageAuthFailed, Message: "the storage refused the user name or the app password"}}
	r := dv.runDeps(deps{Executor: refused, Stdin: strings.NewReader(cliPassword)}, "storage", "connect", "--url", cliStorageURL, "--user", "alice")
	if r.code != 1 || !strings.Contains(r.stderr, "syncsave storage connect: the storage refused the user name or the app password") {
		t.Errorf("refused: exit %d, stderr %q", r.code, r.stderr)
	}
	checkNoPassword(t, r)
}

// E08-REQ-04: storage connect --nextcloud prints the login address, opens
// it at best, then asks every 2 seconds on the simulated clock until the
// login is approved; Nextcloud out of reach is said once.
func TestStorageConnectNextcloud(t *testing.T) {
	opened := noBrowser(t)
	dv := newDevice(t)
	const login = "https://cloud.example.test/login/v2/flow/0123456789abcdef"
	waiting := daemon.StorageStatus{State: daemon.StorageWaitingLogin, Kind: "webdav", LoginURL: login}
	away := waiting
	away.Code = daemon.CodeStorageUnavailable
	f := &storageCLIExec{
		connect:  waiting,
		statuses: []daemon.StorageStatus{waiting, away, away, waiting, connected()},
	}
	clock := &recordingClock{}
	r := dv.runDeps(deps{Executor: f, Clock: clock, Stdin: strings.NewReader("must not be read")}, "storage", "connect", "--nextcloud", "https://cloud.example.test")
	if r.code != 0 {
		t.Fatalf("exit code %d: %s", r.code, r.stderr)
	}
	calls, reqs := f.recorded()
	if want := []string{"connect", "status", "status", "status", "status", "status"}; !slices.Equal(calls, want) {
		t.Errorf("calls %q, want %q", calls, want)
	}
	if reqs[0] != (daemon.StorageRequest{Nextcloud: "https://cloud.example.test"}) {
		t.Errorf("request %v: the Nextcloud login reads no password", reqs[0])
	}
	if !slices.Equal(*opened, []string{login}) {
		t.Errorf("browser opened on %q, want the login address once", *opened)
	}
	for _, want := range []string{login + "\n", "Waiting for the approval", "Storage connected: webdav " + cliStorageURL + " as alice."} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, r.stdout)
		}
	}
	if n := strings.Count(r.stderr, "Nextcloud cannot be reached"); n != 1 {
		t.Errorf("Nextcloud out of reach is said %d times:\n%s", n, r.stderr)
	}
	if len(clock.slept) != 5 || slices.ContainsFunc(clock.slept, func(d time.Duration) bool { return d != 2*time.Second }) {
		t.Errorf("sleeps %v, want five of 2 s", clock.slept)
	}
}

// The wait for a Nextcloud login stops after 20 minutes on the simulated
// clock, on an expiry given by the Daemon, or when the player stops it.
func TestStorageNextcloudLoginEnds(t *testing.T) {
	noBrowser(t)
	dv := newDevice(t)
	waiting := daemon.StorageStatus{State: daemon.StorageWaitingLogin, Kind: "webdav", LoginURL: "https://cloud.example.test/login/v2/flow/x"}

	f := &storageCLIExec{connect: waiting, statuses: []daemon.StorageStatus{waiting}}
	clock := &recordingClock{}
	r := dv.runDeps(deps{Executor: f, Clock: clock}, "storage", "connect", "--nextcloud", "https://cloud.example.test")
	if r.code != 1 || !strings.Contains(r.stderr, "not approved within 20 minutes") {
		t.Errorf("timeout: exit %d, stderr %q", r.code, r.stderr)
	}
	if got := len(clock.slept); got != 600 {
		t.Errorf("%d polls before giving up, want 600 (20 minutes every 2 s)", got)
	}

	expired := &daemon.OpError{Code: daemon.CodeStorageLoginExpired, Message: "the Nextcloud login was not approved within 20 minutes: start it again"}
	f = &storageCLIExec{connect: waiting, statuses: []daemon.StorageStatus{waiting, {}}, errs: []error{nil, expired}}
	r = dv.runDeps(deps{Executor: f, Clock: &recordingClock{}}, "storage", "connect", "--nextcloud", "https://cloud.example.test")
	if r.code != 1 || !strings.Contains(r.stderr, "start it again") {
		t.Errorf("expired: exit %d, stderr %q", r.code, r.stderr)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f = &storageCLIExec{connect: waiting, statuses: []daemon.StorageStatus{waiting}}
	stop := &recordingClock{onSleep: func(n int) {
		if n == 2 {
			cancel()
		}
	}}
	r = dv.runDeps(deps{Executor: f, Clock: stop, Context: ctx}, "storage", "connect", "--nextcloud", "https://cloud.example.test")
	if r.code != 1 || !strings.Contains(r.stderr, "login stopped") {
		t.Errorf("stopped: exit %d, stderr %q", r.code, r.stderr)
	}
}

// storage status prints each state with what the player can do; storage
// reconnect without flags reads nothing, with --user it reads the new app
// password on standard input.
func TestStorageStatusAndReconnect(t *testing.T) {
	dv := newDevice(t)
	refused := connected()
	refused.State, refused.Code = daemon.StorageError, daemon.CodeStorageAuthFailed
	away := connected()
	away.State, away.Code = daemon.StorageError, daemon.CodeStorageUnavailable
	cases := []struct {
		status daemon.StorageStatus
		want   string
	}{
		{connected(), "Storage connected: webdav " + cliStorageURL + " as alice."},
		{refused, "syncsave storage reconnect --user <name>"},
		{away, "the saves wait on this device"},
		{daemon.StorageStatus{State: daemon.StorageNotConnected}, "No storage connected"},
		{daemon.StorageStatus{State: daemon.StorageNotConnected, Code: daemon.CodeServiceUnreachable}, "could not be asked"},
	}
	for _, c := range cases {
		f := &storageCLIExec{statuses: []daemon.StorageStatus{c.status}}
		r := dv.runDeps(deps{Executor: f}, "storage", "status")
		if r.code != 0 || !strings.Contains(r.stdout, c.want) {
			t.Errorf("status %+v: exit %d, output %q, want %q", c.status, r.code, r.stdout, c.want)
		}
	}

	f := &storageCLIExec{connect: connected()}
	r := dv.runDeps(deps{Executor: f, Stdin: strings.NewReader(cliPassword + "\n")}, "storage", "reconnect")
	if r.code != 0 {
		t.Fatalf("reconnect: exit %d: %s", r.code, r.stderr)
	}
	r = dv.runDeps(deps{Executor: f, Stdin: strings.NewReader(cliPassword + "\n")}, "storage", "reconnect", "--user", "alice")
	if r.code != 0 {
		t.Fatalf("reconnect --user: exit %d: %s", r.code, r.stderr)
	}
	checkNoPassword(t, r)
	_, reqs := f.recorded()
	want := []daemon.StorageRequest{{}, {Username: "alice", Password: cliPassword}}
	if !slices.Equal(reqs, want) {
		t.Errorf("reconnect requests %v, want %v", reqs, want)
	}

	// A reconnection that does not end connected fails.
	still := &storageCLIExec{connect: refused}
	if r := dv.runDeps(deps{Executor: still}, "storage", "reconnect"); r.code != 1 {
		t.Errorf("reconnect left in error: exit %d", r.code)
	}

	// An older Daemon without the storage operations.
	r = dv.runDeps(deps{Executor: plainExec{}}, "storage", "status")
	if r.code != 1 || !strings.Contains(r.stderr, "does not manage a storage") {
		t.Errorf("older daemon: exit %d, stderr %q", r.code, r.stderr)
	}
}

// E08-REQ-62 (story 8.2): storage connect --google shows and opens the link
// to the account space, asks for nothing, then tells the storage once it is
// connected; it takes no other flag.
func TestStorageConnectGoogle(t *testing.T) {
	opened := noBrowser(t)
	const link = "https://sync.example/account/open?t=acl_SYNTHETIC"
	waiting := daemon.StorageStatus{State: daemon.StorageWaitingLogin, Kind: "google_drive", LoginURL: link}
	f := &storageCLIExec{connect: waiting, statuses: []daemon.StorageStatus{waiting,
		{State: daemon.StorageConnected, Kind: "google_drive", AccountLabel: "player@example.test"}}}
	dv := newDevice(t)
	r := dv.runDeps(deps{Executor: f, Clock: &instantClock{}}, "storage", "connect", "--google")
	if r.code != 0 || !strings.Contains(r.stdout, link) || !strings.Contains(r.stdout, "Google Drive (player@example.test)") || strings.Contains(r.stdout, "Nextcloud") {
		t.Errorf("exit code %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if len(*opened) != 1 || (*opened)[0] != link {
		t.Errorf("opened %v", *opened)
	}
	if _, reqs := f.recorded(); reqs[0] != (daemon.StorageRequest{Kind: "google_drive"}) {
		t.Errorf("request %v", reqs[0])
	}
	for _, args := range [][]string{
		{"storage", "connect", "--google", "--nextcloud", "https://cloud.example.test"},
		{"storage", "reconnect", "--google", "--user", "alice"},
	} {
		if r := dv.runDeps(deps{Executor: f}, args...); r.code != 2 {
			t.Errorf("%q: exit code %d, want 2", args, r.code)
		}
	}
	f = &storageCLIExec{statuses: []daemon.StorageStatus{{State: daemon.StorageError, Code: daemon.CodeStorageKindUnsupported}}}
	if r := dv.runDeps(deps{Executor: f}, "storage", "status"); !strings.Contains(r.stdout, "update SyncSave") {
		t.Errorf("status of an unknown storage:\n%s", r.stdout)
	}
}
