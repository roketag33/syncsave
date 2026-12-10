package main

import (
	"bytes"
	"context"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/protocol"
)

// accountExec answers the operations of story 7.1 with canned results and
// records the arguments the CLI passed. JoinStatus gives statuses, then
// errs, in turn.
type accountExec struct {
	daemon.Executor

	mu    sync.Mutex
	calls []string

	account  daemon.AccountResult
	start    daemon.JoinStatus
	statuses []daemon.JoinStatus
	errs     []error
	pair     daemon.PairResult
	devices  daemon.DevicesResult
	device   daemon.DeviceResult
	err      error
}

func (f *accountExec) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
}

func (f *accountExec) recorded() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *accountExec) CreateAccount(_ context.Context, req daemon.AccountRequest) (daemon.AccountResult, error) {
	f.record("account " + req.ServerURL + " " + req.DeviceName + " " + req.DeviceType)
	return f.account, f.err
}

func (f *accountExec) StartJoin(_ context.Context, req daemon.AccountRequest) (daemon.JoinStatus, error) {
	f.record("join " + req.ServerURL + " " + req.DeviceName + " " + req.DeviceType)
	return f.start, f.err
}

func (f *accountExec) JoinStatus(context.Context) (daemon.JoinStatus, error) {
	f.record("status")
	f.mu.Lock()
	defer f.mu.Unlock()
	st, err := f.statuses[0], f.errs[0]
	if len(f.statuses) > 1 {
		f.statuses, f.errs = f.statuses[1:], f.errs[1:]
	}
	return st, err
}

func (f *accountExec) CancelJoin(context.Context) (daemon.JoinStatus, error) {
	f.record("cancel")
	return daemon.JoinStatus{State: daemon.JoinNone}, nil
}

func (f *accountExec) Pair(_ context.Context, code string) (daemon.PairResult, error) {
	f.record("pair " + code)
	return f.pair, f.err
}

func (f *accountExec) Devices(context.Context) (daemon.DevicesResult, error) {
	f.record("devices")
	return f.devices, f.err
}

func (f *accountExec) RenameDevice(_ context.Context, ref, name string) (daemon.DeviceResult, error) {
	f.record("rename " + ref + " " + name)
	return f.device, f.err
}

func (f *accountExec) RemoveDevice(_ context.Context, ref string) (daemon.DeviceResult, error) {
	f.record("remove " + ref)
	return f.device, f.err
}

// recordingClock is an instant monotonic clock that records its sleeps and
// can call a hook at each one.
type recordingClock struct {
	mu      sync.Mutex
	now     time.Duration
	slept   []time.Duration
	onSleep func(n int)
}

func (c *recordingClock) Now() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *recordingClock) Sleep(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	c.now += d
	c.slept = append(c.slept, d)
	n, hook := len(c.slept), c.onSleep
	c.mu.Unlock()
	if hook != nil {
		hook(n)
	}
	return ctx.Err()
}

// runDeps runs the command line on dv with the deps given; the streams,
// the environment and the OS are those of dv.
func (dv *device) runDeps(d deps, args ...string) result {
	dv.t.Helper()
	var stdout, stderr bytes.Buffer
	d.Stdout, d.Stderr, d.Getenv, d.GOOS, d.Processes = &stdout, &stderr, dv.getenv, "windows", noEmulator
	if d.Context == nil {
		d.Context = context.Background()
	}
	if d.Clock == nil {
		d.Clock = &instantClock{}
	}
	code := run(args, d)
	return result{code, stdout.String(), stderr.String()}
}

// The commands of story 7.1 refuse bad arguments with exit code 2 before
// the state folder is created; the help lists them.
func TestAccountUsage(t *testing.T) {
	dv := newDevice(t)
	for _, args := range [][]string{
		{"account"},
		{"account", "create"},
		{"account", "start"},
		{"account", "start", "--server", ""},
		{"account", "join"},
		{"account", "join", "--server", "http://127.0.0.1:1", "extra"},
		{"account", "start", "--server", "http://127.0.0.1:1", "--password", "p"},
		{"account", "--server", "http://127.0.0.1:1"},
		{"pair"},
		{"pair", "ABCD", "EFGH"},
		{"devices", "extra"},
		{"devices", "list"},
		{"devices", "rename", "0190a1b2"},
		{"devices", "rename", "0190a1b2", "Deck", "extra"},
		{"devices", "remove"},
		{"devices", "remove", "0190a1b2", "extra"},
		{"devices", "--name", "x"},
	} {
		if r := dv.run("", args...); r.code != 2 {
			t.Errorf("%v: exit code %d, want 2 (stderr %q)", args, r.code, r.stderr)
		}
	}
	if _, err := os.Stat(dv.stateDir()); !os.IsNotExist(err) {
		t.Errorf("a refused command created the state folder: %v", err)
	}
	help := dv.run("", "help").stdout
	for _, want := range []string{"syncsave account start --server URL", "syncsave account join --server URL", "syncsave pair <code>",
		"syncsave devices ", "syncsave devices rename <device> <name>", "syncsave devices remove <device>"} {
		if !strings.Contains(help, want) {
			t.Errorf("help lacks %q", want)
		}
	}
}

// E07-REQ-01, E07-REQ-19: account start passes the address, the name and
// the type, and prints the account; no token is printed.
func TestAccountStartOutput(t *testing.T) {
	dv := newDevice(t)
	started := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	f := &accountExec{account: daemon.AccountResult{
		ServerURL: "https://sync.example.test", PlayerID: servicetest.PlayerID, DeviceID: servicetest.DeviceID,
		DeviceName: "Salon", DeviceType: protocol.DeviceTypeSteamDeck, TrialStartedAt: started, TrialEndsAt: started.AddDate(0, 0, 14),
	}}
	r := dv.runWith(f, "account", "start", "--server", "https://sync.example.test", "--name", "Salon", "--device-type", "steam_deck")
	if r.code != 0 {
		t.Fatalf("exit code %d: %s", r.code, r.stderr)
	}
	for _, want := range []string{
		"Account created: player " + servicetest.PlayerID, `This device: "Salon" (steam_deck), ` + servicetest.DeviceID,
		"Trial from 2026-12-01T12:00:00Z to 2026-12-15T12:00:00Z.", "syncsave account join --server https://sync.example.test",
	} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, r.stdout)
		}
	}
	if got, want := f.recorded(), []string{"account https://sync.example.test Salon steam_deck"}; !slices.Equal(got, want) {
		t.Errorf("calls %q, want %q", got, want)
	}
	if strings.Contains(r.stdout+r.stderr, "ssd_") {
		t.Errorf("a token is printed:\n%s%s", r.stdout, r.stderr)
	}

	f.err = &daemon.OpError{Code: daemon.CodeAlreadyLinked, Message: "this device is already linked to an account"}
	r = dv.runWith(f, "account", "start", "--server", "https://sync.example.test")
	if r.code != 1 || !strings.Contains(r.stderr, "already linked") {
		t.Errorf("refusal: exit %d, stderr %q", r.code, r.stderr)
	}
}

// E07-REQ-04, E07-REQ-10, E07-REQ-19: account join shows the code and the
// command to type, asks every 2 seconds, shows a new code once, says once
// that the Service cannot be reached, then prints the link and its
// duration.
func TestAccountJoinOutput(t *testing.T) {
	dv := newDevice(t)
	duration := int64(40000)
	unreachable := &daemon.OpError{Code: daemon.CodeServiceUnreachable, Message: "the Service cannot be reached"}
	waiting := daemon.JoinStatus{State: daemon.JoinWaiting, PairingCode: "2345-6789", ExpiresInMS: 600000}
	renewed := daemon.JoinStatus{State: daemon.JoinWaiting, PairingCode: "ABCD-EFGH", ExpiresInMS: 600000}
	linked := daemon.JoinStatus{
		State: daemon.JoinLinked, ServerURL: "https://sync.example.test", PlayerID: servicetest.PlayerID,
		DeviceID: servicetest.DeviceID2, DeviceName: "Deck", PairingDurationMS: &duration,
	}
	f := &accountExec{
		start:    waiting,
		statuses: []daemon.JoinStatus{waiting, {}, {}, renewed, renewed, linked},
		errs:     []error{nil, unreachable, unreachable, nil, nil, nil},
	}
	clock := &recordingClock{}
	r := dv.runDeps(deps{Executor: f, Clock: clock}, "account", "join", "--server", "https://sync.example.test", "--name", "Deck", "--device-type", "steam_deck")
	if r.code != 0 {
		t.Fatalf("exit code %d: %s", r.code, r.stderr)
	}
	for _, want := range []string{
		"Pairing code: 2345-6789\n", "run: syncsave pair 2345-6789\n", "valid for 10 minutes",
		"The code expired; new pairing code: ABCD-EFGH\n", "run: syncsave pair ABCD-EFGH\n",
		`Linked: device "Deck" (` + servicetest.DeviceID2 + ") joined player " + servicetest.PlayerID + " with https://sync.example.test in 40 s.",
	} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, r.stdout)
		}
	}
	if n := strings.Count(r.stdout, "The code expired"); n != 1 {
		t.Errorf("the new code is announced %d times", n)
	}
	if n := strings.Count(r.stderr, "cannot be reached"); n != 1 {
		t.Errorf("the Service out of reach is said %d times:\n%s", n, r.stderr)
	}
	want := []string{"join https://sync.example.test Deck steam_deck", "status", "status", "status", "status", "status", "status"}
	if got := f.recorded(); !slices.Equal(got, want) {
		t.Errorf("calls %q, want %q", got, want)
	}
	if len(clock.slept) != 6 || slices.ContainsFunc(clock.slept, func(d time.Duration) bool { return d != 2*time.Second }) {
		t.Errorf("sleeps %v, want six of 2 s", clock.slept)
	}
	if strings.Contains(r.stdout+r.stderr, "ssw_") || strings.Contains(r.stdout+r.stderr, "ssd_") {
		t.Errorf("a token is printed:\n%s%s", r.stdout, r.stderr)
	}
}

// Stopped by the player, account join forgets the pairing; an error other
// than out of reach ends the wait and forgets the pairing too (follow-up
// review), so that the next join asks for a new code.
func TestAccountJoinStops(t *testing.T) {
	dv := newDevice(t)
	waiting := daemon.JoinStatus{State: daemon.JoinWaiting, PairingCode: "2345-6789", ExpiresInMS: 600000}
	f := &accountExec{start: waiting, statuses: []daemon.JoinStatus{waiting}, errs: []error{nil}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	clock := &recordingClock{onSleep: func(n int) {
		if n == 3 {
			cancel()
		}
	}}
	r := dv.runDeps(deps{Executor: f, Clock: clock, Context: ctx}, "account", "join", "--server", "https://sync.example.test")
	if r.code != 1 || !strings.Contains(r.stderr, "pairing stopped") {
		t.Errorf("stop: exit %d, stderr %q", r.code, r.stderr)
	}
	if got, want := f.recorded(), []string{"join https://sync.example.test  ", "status", "status", "cancel"}; !slices.Equal(got, want) {
		t.Errorf("calls %q, want %q", got, want)
	}

	for _, err := range []error{
		&daemon.OpError{Code: daemon.CodeTooManyPairings, Message: "too many pairing codes"},
		&daemon.OpError{Code: daemon.CodeServiceError, Message: "the Service answered with a redirect"},
		&daemon.OpError{Code: daemon.CodeInvalidDeviceToken, Message: "the Service no longer knows the device token"},
	} {
		f = &accountExec{start: waiting, statuses: []daemon.JoinStatus{waiting, {}}, errs: []error{nil, err}}
		r = dv.runDeps(deps{Executor: f}, "account", "join", "--server", "https://sync.example.test")
		msg := err.(*daemon.OpError).Message
		if r.code != 1 || !strings.Contains(r.stderr, msg) || strings.Contains(r.stderr, "pairing stopped") {
			t.Errorf("error %q: exit %d, stderr %q", msg, r.code, r.stderr)
		}
		if got, want := f.recorded(), []string{"join https://sync.example.test  ", "status", "status", "cancel"}; !slices.Equal(got, want) {
			t.Errorf("error %q: calls %q, want %q: the wait must be cancelled", msg, got, want)
		}
	}

	f = &accountExec{start: waiting, statuses: []daemon.JoinStatus{{State: daemon.JoinNone}}, errs: []error{nil}}
	r = dv.runDeps(deps{Executor: f}, "account", "join", "--server", "https://sync.example.test")
	if r.code != 1 || !strings.Contains(r.stderr, "cancelled") {
		t.Errorf("cancelled elsewhere: exit %d, stderr %q", r.code, r.stderr)
	}
}

// E07-REQ-15 to E07-REQ-17: pair, devices, rename and remove print what the
// operations gave, one line per Device.
func TestPairAndDevicesOutput(t *testing.T) {
	dv := newDevice(t)
	seen := "2026-12-01T12:00:00Z"
	f := &accountExec{
		pair: daemon.PairResult{DeviceName: "Deck", DeviceType: protocol.DeviceTypeSteamDeck},
		devices: daemon.DevicesResult{Devices: []daemon.DeviceItem{
			{DeviceID: servicetest.DeviceID, Name: "PC", Type: protocol.DeviceTypePC, State: protocol.DeviceStateActive, LastSeenAt: &seen, Current: true},
			{DeviceID: servicetest.DeviceID2, Name: "Old VM", Type: protocol.DeviceTypePC, State: protocol.DeviceStateRemoved},
		}},
		device: daemon.DeviceResult{Device: daemon.DeviceItem{DeviceID: servicetest.DeviceID2, Name: "Old VM", Type: protocol.DeviceTypePC, State: protocol.DeviceStateRemoved}},
	}
	r := dv.runWith(f, "pair", "2345-6789")
	if r.code != 0 || !strings.Contains(r.stdout, `Code approved: device "Deck" (steam_deck) joins your account`) {
		t.Errorf("pair: exit %d, %q %q", r.code, r.stdout, r.stderr)
	}
	r = dv.runWith(f, "devices")
	wantLines := []string{
		servicetest.DeviceID + `  "PC"  pc  last active 2026-12-01T12:00:00Z  active  (this device)`,
		servicetest.DeviceID2 + `  "Old VM"  pc  never active  removed`,
	}
	if r.code != 0 || strings.TrimRight(r.stdout, "\n") != strings.Join(wantLines, "\n") {
		t.Errorf("devices: exit %d\n%s\nwant\n%s", r.code, r.stdout, strings.Join(wantLines, "\n"))
	}
	r = dv.runWith(f, "devices", "rename", "0190a1b2-c3d4", "Old VM")
	if r.code != 0 || !strings.Contains(r.stdout, "Device "+servicetest.DeviceID2+` renamed "Old VM"`) {
		t.Errorf("rename: exit %d, %q", r.code, r.stdout)
	}
	r = dv.runWith(f, "devices", "remove", "--state-dir", dv.stateDir(), servicetest.DeviceID2)
	if r.code != 0 || !strings.Contains(r.stdout, `Device "Old VM" (`+servicetest.DeviceID2+") removed") {
		t.Errorf("remove: exit %d, %q %q", r.code, r.stdout, r.stderr)
	}
	want := []string{"pair 2345-6789", "devices", "rename 0190a1b2-c3d4 Old VM", "remove " + servicetest.DeviceID2}
	if got := f.recorded(); !slices.Equal(got, want) {
		t.Errorf("calls %q, want %q", got, want)
	}
	if r := dv.runWith(&accountExec{}, "devices"); r.code != 0 || r.stdout != "No device.\n" {
		t.Errorf("no device: %q", r.stdout)
	}
	// Follow-up review of story 8.1 (M3): with a storage of the Player, the
	// removal tells to revoke the app password the removed Device holds.
	if r := dv.runWith(f, "devices", "remove", servicetest.DeviceID2); r.code != 0 || strings.Contains(r.stdout, "Storage:") {
		t.Errorf("remove without a storage: exit %d, %q", r.code, r.stdout)
	}
	f.device.StorageNotice = daemon.RemovedDeviceStorageNotice
	if r := dv.runWith(f, "devices", "remove", servicetest.DeviceID2); r.code != 0 || !strings.Contains(r.stdout, "Storage: "+daemon.RemovedDeviceStorageNotice+".") {
		t.Errorf("remove with a storage: exit %d, %q", r.code, r.stdout)
	}
	f.device.StorageNotice = ""

	f.err = &daemon.OpError{Code: daemon.CodeAmbiguousDevice, Message: "2 devices of this account start with 0190a1b2"}
	if r := dv.runWith(f, "devices", "remove", "0190a1b2"); r.code != 1 || !strings.Contains(r.stderr, "syncsave devices remove: 2 devices") {
		t.Errorf("refusal: exit %d, stderr %q", r.code, r.stderr)
	}
}

// syncBuffer is a buffer that a command running in a goroutine writes while
// the test reads it.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// gatedClock is a monotonic clock whose Sleep tells the test it sleeps,
// then waits until the test opens the gate: the test acts between two
// polls of account join without any real wait.
type gatedClock struct {
	mu     sync.Mutex
	now    time.Duration
	asleep chan struct{}
	gate   chan struct{}
}

func (c *gatedClock) Now() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *gatedClock) Sleep(ctx context.Context, d time.Duration) error {
	select {
	case c.asleep <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-c.gate:
	case <-ctx.Done():
		return ctx.Err()
	}
	c.mu.Lock()
	c.now += d
	c.mu.Unlock()
	return nil
}

// E07-REQ-19 (Verify): on the fake Service, A creates the account, B joins
// it by the code it shows and A approves, then A lists, renames and removes
// B, whose token then stops working.
func TestAccountCLIEndToEnd(t *testing.T) {
	svc := servicetest.New(t)
	a, b := newDevice(t), newDevice(t)

	r := a.run("", "account", "start", "--server", svc.URL, "--name", "PC du salon")
	if r.code != 0 {
		t.Fatalf("account start: exit %d: %s", r.code, r.stderr)
	}
	if st := a.state(); !st.Enrolled() || st.PlayerID == servicetest.PlayerID {
		t.Fatalf("A is not linked to a new account")
	}

	clock := &gatedClock{asleep: make(chan struct{}), gate: make(chan struct{})}
	var out, errOut syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan int, 1)
	go func() {
		done <- run([]string{"account", "join", "--server", svc.URL, "--name", "Deck", "--device-type", "steam_deck"}, deps{
			Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut, Getenv: b.getenv, GOOS: "windows",
			Context: ctx, Clock: clock, Processes: noEmulator,
		})
	}()

	// B shows its code, then sleeps before its first poll.
	var code int
	select {
	case <-clock.asleep:
	case code = <-done:
		t.Fatalf("account join ended with %d before its first poll: %s", code, errOut.String())
	}
	var shown string
	for _, line := range strings.Split(out.String(), "\n") {
		if c, ok := strings.CutPrefix(line, "Pairing code: "); ok {
			shown = c
		}
	}
	if len(shown) != 9 || shown != svc.PairingCodes()[0] {
		t.Fatalf("code shown %q, issued %v:\n%s", shown, svc.PairingCodes(), out.String())
	}
	if r := a.run("", "pair", strings.ToLower(shown)); r.code != 0 || !strings.Contains(r.stdout, `"Deck" (steam_deck)`) {
		t.Fatalf("pair: exit %d, %q %q", r.code, r.stdout, r.stderr)
	}
	// Open the gate until B returns.
	for finished := false; !finished; {
		select {
		case clock.gate <- struct{}{}:
		case <-clock.asleep:
		case code = <-done:
			finished = true
		}
	}
	if code != 0 || !strings.Contains(out.String(), `Linked: device "Deck"`) || !strings.Contains(out.String(), " in 2 s.") {
		t.Fatalf("account join: exit %d:\n%s\n%s", code, out.String(), errOut.String())
	}
	stA, stB := a.state(), b.state()
	if stB.PlayerID != stA.PlayerID || stB.DeviceID == stA.DeviceID || stB.DeviceToken == stA.DeviceToken {
		t.Errorf("B joined player %s, A is %s", stB.PlayerID, stA.PlayerID)
	}
	if stB.PairingDurationMS == nil || *stB.PairingDurationMS != 2000 {
		t.Errorf("pairing duration %v, want 2000", stB.PairingDurationMS)
	}

	r = a.run("", "devices")
	lines := strings.Split(strings.TrimRight(r.stdout, "\n"), "\n")
	if r.code != 0 || len(lines) != 2 || !strings.HasPrefix(lines[0], stA.DeviceID+`  "PC du salon"  pc  last active `) ||
		!strings.HasSuffix(lines[0], "active  (this device)") || !strings.HasPrefix(lines[1], stB.DeviceID+`  "Deck"  steam_deck  `) {
		t.Errorf("devices on A: exit %d:\n%s", r.code, r.stdout)
	}
	if r := a.run("", "devices", "rename", strings.ToUpper(stB.DeviceID), "Deck du salon"); r.code != 0 || !strings.Contains(r.stdout, `renamed "Deck du salon"`) {
		t.Errorf("rename: exit %d, %q %q", r.code, r.stdout, r.stderr)
	}
	if r := a.run("", "devices", "remove", stA.DeviceID); r.code != 1 || !strings.Contains(r.stderr, "cannot remove itself") {
		t.Errorf("remove A from A: exit %d, %q", r.code, r.stderr)
	}
	if r := a.run("", "devices", "remove", stB.DeviceID); r.code != 0 || !strings.Contains(r.stdout, `Device "Deck du salon"`) {
		t.Errorf("remove: exit %d, %q %q", r.code, r.stdout, r.stderr)
	}
	if r := b.run("", "devices"); r.code != 1 || !strings.Contains(r.stderr, "no longer knows the device token") {
		t.Errorf("devices on the removed B: exit %d, %q", r.code, r.stderr)
	}
	if r := a.run("", "devices"); r.code != 0 || !strings.Contains(r.stdout, `"Deck du salon"  steam_deck  last active `) || !strings.Contains(r.stdout, "  removed\n") {
		t.Errorf("devices after the removal:\n%s", r.stdout)
	}
	for _, s := range []string{"ssd_", "ssw_"} {
		if strings.Contains(out.String()+errOut.String(), s) {
			t.Errorf("account join printed %s", s)
		}
	}
}

// accountWebExec answers the operations of story 7.3 with canned results
// and records the licence key requests. The other operations are not
// called.
type accountWebExec struct {
	daemon.Executor

	mu    sync.Mutex
	links int
	keys  []daemon.LicenceKeyRequest
	link  daemon.AccountLink
	key   daemon.LicenceKeyResult
	err   error
}

func (f *accountWebExec) AccountLink(context.Context) (daemon.AccountLink, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.links++
	return f.link, f.err
}

func (f *accountWebExec) EnterLicenceKey(_ context.Context, req daemon.LicenceKeyRequest) (daemon.LicenceKeyResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.keys = append(f.keys, req)
	return f.key, f.err
}

func (f *accountWebExec) calls() (int, []daemon.LicenceKeyRequest) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.links, slices.Clone(f.keys)
}

// Made-up licence keys: no seller ever issued them.
const (
	cliKey  = "FAKE-CLI0-KEY0-0001"
	cliKey2 = "FAKE-CLI0-KEY0-0002"
)

// Story 7.3: account web takes no argument nor --server; account key takes
// no positional argument (the key comes on standard input), refuses an
// empty key or one too long before the state folder is created, and never
// prints the key; the help lists both.
func TestAccountWebAndKeyUsage(t *testing.T) {
	dv := newDevice(t)
	f := &accountWebExec{}
	for _, args := range [][]string{
		{"account", "web", "extra"},
		{"account", "web", "--server", "http://127.0.0.1:1"},
		{"account", "web", "--name", "Deck"},
		{"account", "key", cliKey},
		{"account", "key", "--key", cliKey},
		{"account", "keys"},
	} {
		// A key given as an argument is refused without being printed back.
		if r := dv.runWith(f, args...); r.code != 2 || strings.Contains(r.stderr, cliKey) {
			t.Errorf("%v: exit code %d, want 2 without the key (stderr %q)", args, r.code, r.stderr)
		}
	}
	for _, stdin := range []string{"", "\n", "   \r\n", strings.Repeat("K", protocol.MaxLicenceKeyLength+1) + "\n"} {
		r := dv.runDeps(deps{Stdin: strings.NewReader(stdin), Executor: f}, "account", "key")
		if r.code != 1 || !strings.Contains(r.stderr, "licence key") {
			t.Errorf("key of %d bytes: exit %d, stderr %q", len(stdin), r.code, r.stderr)
		}
	}
	if links, keys := f.calls(); links != 0 || len(keys) != 0 {
		t.Errorf("a refused command reached the Daemon: %d links, %d keys", links, len(keys))
	}
	if _, err := os.Stat(dv.stateDir()); !os.IsNotExist(err) {
		t.Errorf("a refused command created the state folder: %v", err)
	}
	help := dv.run("", "help").stdout
	for _, want := range []string{"syncsave account web", "syncsave account key [--server URL] [--name N] [--device-type T]"} {
		if !strings.Contains(help, want) {
			t.Errorf("help lacks %q", want)
		}
	}
	if r := dv.run("", "account"); !strings.Contains(r.stderr, "give start, join, web or key") {
		t.Errorf("account without a subcommand: %q", r.stderr)
	}
}

// Story 7.3: account web prints the single-use link of the Daemon and its
// expiry; a refusal exits 1 with its message.
func TestAccountWebOutput(t *testing.T) {
	dv := newDevice(t)
	f := &accountWebExec{link: daemon.AccountLink{
		URL:       "https://sync.example.test/account/open?t=sal_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		ExpiresAt: "2026-12-10T12:10:00Z",
	}}
	r := dv.runWith(f, "account", "web")
	want := "Open this link in a browser to manage your account:\n" + f.link.URL +
		"\nThe link works once and expires at 2026-12-10T12:10:00Z.\n"
	if r.code != 0 || r.stdout != want {
		t.Errorf("account web (code %d):\n%q\nwant\n%q\n%s", r.code, r.stdout, want, r.stderr)
	}
	f.err = &daemon.OpError{Code: daemon.CodeNotEnrolled, Message: "this device is not linked to an account"}
	if r := dv.runWith(f, "account", "web"); r.code != 1 || !strings.Contains(r.stderr, "not linked") || r.stdout != "" {
		t.Errorf("not_enrolled (code %d): %q %q", r.code, r.stdout, r.stderr)
	}
}

// Story 7.3: account key reads one line of standard input, passes the key
// trimmed with the flags, and prints each outcome; no output holds the key.
func TestAccountKeyOutput(t *testing.T) {
	dv := newDevice(t)
	for _, c := range []struct {
		res  daemon.LicenceKeyResult
		want string
	}{
		{daemon.LicenceKeyResult{Outcome: protocol.KeyJoined, LicenceState: protocol.LicenceActive, ServerURL: "https://sync.example.test", PlayerID: servicetest.PlayerID},
			"Licence key accepted: this device joined the account of player " + servicetest.PlayerID + " on https://sync.example.test.\n"},
		{daemon.LicenceKeyResult{Outcome: protocol.KeyCreated, LicenceState: protocol.LicenceActive, ServerURL: "https://sync.example.test", PlayerID: servicetest.PlayerID},
			"Licence key accepted: account created for player " + servicetest.PlayerID + " on https://sync.example.test, licence active, no trial.\n"},
		{daemon.LicenceKeyResult{Outcome: protocol.KeyAttached, LicenceState: protocol.LicenceActive},
			"Licence key attached to your account: licence active.\n"},
		{daemon.LicenceKeyResult{Outcome: protocol.KeyAlreadyAttached, LicenceState: protocol.LicenceActive},
			"This licence key is already attached to your account: licence active.\n"},
	} {
		f := &accountWebExec{key: c.res}
		r := dv.runDeps(deps{Stdin: strings.NewReader("  " + cliKey + " \r\nignored\n"), Executor: f},
			"account", "key", "--server", "https://sync.example.test", "--name", "Deck", "--device-type", "steam_deck")
		if r.code != 0 || r.stdout != c.want {
			t.Errorf("%s (code %d):\n%q\nwant\n%q\n%s", c.res.Outcome, r.code, r.stdout, c.want, r.stderr)
		}
		_, keys := f.calls()
		want := daemon.LicenceKeyRequest{ServerURL: "https://sync.example.test", DeviceName: "Deck", DeviceType: "steam_deck", LicenceKey: cliKey}
		if len(keys) != 1 || keys[0] != want {
			t.Errorf("requests %+v, want %+v", keys, want)
		}
		if strings.Contains(r.stdout+r.stderr, cliKey) {
			t.Errorf("the key is printed:\n%s%s", r.stdout, r.stderr)
		}
	}

	// --server is not required: the Daemon knows the Service, or says so.
	f := &accountWebExec{err: &daemon.OpError{Code: daemon.CodeLicenceKeyInvalid, Message: "the Service refused to take the licence key: this key isn't recognized; check the seller's email"}}
	r := dv.runDeps(deps{Stdin: strings.NewReader(cliKey), Executor: f}, "account", "key")
	if r.code != 1 || !strings.Contains(r.stderr, "isn't recognized") || r.stdout != "" || strings.Contains(r.stderr, cliKey) {
		t.Errorf("licence_key_invalid (code %d): %q %q", r.code, r.stdout, r.stderr)
	}
	if _, keys := f.calls(); len(keys) != 1 || keys[0] != (daemon.LicenceKeyRequest{LicenceKey: cliKey}) {
		t.Errorf("requests without flags: %+v", keys)
	}
}

// Story 7.3, on a real state folder: a device without an account joins the
// account of a key, then prints a link to the account space of its Service
// and attaches a second key to its account.
func TestAccountKeyAndWebEndToEnd(t *testing.T) {
	svc := servicetest.New(t)
	svc.AddLicenceKey(cliKey, servicetest.PlayerID, false)
	svc.AddLicenceKey(cliKey2, "", false)
	dv := newDevice(t)

	r := dv.run(cliKey+"\n", "account", "key", "--server", svc.URL, "--name", "Deck", "--device-type", "steam_deck")
	want := "Licence key accepted: this device joined the account of player " + servicetest.PlayerID + " on " + svc.URL + ".\n"
	if r.code != 0 || r.stdout != want {
		t.Fatalf("account key (code %d):\n%q\nwant\n%q\n%s", r.code, r.stdout, want, r.stderr)
	}
	st := dv.state()
	devs := svc.Devices()
	last := devs[len(devs)-1]
	if st.DeviceID != last.ID || st.PlayerID != servicetest.PlayerID || last.Name != "Deck" || last.Type != protocol.DeviceTypeSteamDeck {
		t.Errorf("state %s %s; last Device %+v", st.DeviceID, st.PlayerID, last)
	}

	r = dv.run("", "account", "web")
	tokens := svc.AccountLinks()
	if r.code != 0 || len(tokens) != 1 {
		t.Fatalf("account web (code %d): %s %s; tokens %q", r.code, r.stdout, r.stderr, tokens)
	}
	expires := svc.Now().UTC().Truncate(time.Second).Add(servicetest.AccountLinkValidity).Format(time.RFC3339)
	if !strings.Contains(r.stdout, "\n"+svc.URL+"/account/open?t="+tokens[0]+"\n") || !strings.Contains(r.stdout, "expires at "+expires+".") {
		t.Errorf("account web:\n%s", r.stdout)
	}

	r = dv.run(cliKey2+"\n", "account", "key")
	if r.code != 0 || r.stdout != "Licence key attached to your account: licence active.\n" {
		t.Errorf("second key (code %d): %q %q", r.code, r.stdout, r.stderr)
	}
	if p, _ := svc.LicenceKeyPlayer(cliKey2); p != servicetest.PlayerID {
		t.Errorf("the second key is attached to %q", p)
	}
	if r := dv.run(cliKey2+"\n", "account", "key"); r.code != 0 || !strings.Contains(r.stdout, "already attached") {
		t.Errorf("second key again (code %d): %q %q", r.code, r.stdout, r.stderr)
	}
}
