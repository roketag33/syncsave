package localapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/localapi"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// accountExec answers the operations of story 7.1 with canned results and
// records the arguments the handler passed. The other operations are not
// called: the embedded Executor is nil.
type accountExec struct {
	daemon.Executor

	mu    sync.Mutex
	calls []string
	err   error

	account daemon.AccountResult
	join    daemon.JoinStatus
	pair    daemon.PairResult
	devices daemon.DevicesResult
	device  daemon.DeviceResult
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
	return f.join, f.err
}

func (f *accountExec) JoinStatus(context.Context) (daemon.JoinStatus, error) {
	f.record("status")
	return f.join, f.err
}

func (f *accountExec) CancelJoin(context.Context) (daemon.JoinStatus, error) {
	f.record("cancel")
	return daemon.JoinStatus{State: daemon.JoinNone}, f.err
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

// E07-REQ-19: every route of story 7.1 gives the result of the operation
// unchanged through Handler and Client, with the arguments the CLI passed.
func TestLocalAPIAccountRoutesRoundTrip(t *testing.T) {
	started := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	seen := "2026-12-01T12:00:00Z"
	duration := int64(40000)
	f := &accountExec{
		account: daemon.AccountResult{
			ServerURL: "https://sync.example.test", PlayerID: servicetest.PlayerID, DeviceID: servicetest.DeviceID,
			DeviceName: "PC", DeviceType: protocol.DeviceTypePC, TrialStartedAt: started, TrialEndsAt: started.AddDate(0, 0, 14),
		},
		join: daemon.JoinStatus{
			State: daemon.JoinLinked, ServerURL: "https://sync.example.test", PlayerID: servicetest.PlayerID,
			DeviceID: servicetest.DeviceID2, DeviceName: "Deck", PairingDurationMS: &duration,
		},
		pair: daemon.PairResult{DeviceName: "Deck", DeviceType: protocol.DeviceTypeSteamDeck},
		devices: daemon.DevicesResult{Devices: []daemon.DeviceItem{
			{DeviceID: servicetest.DeviceID, Name: "PC", Type: protocol.DeviceTypePC, State: protocol.DeviceStateActive, LastSeenAt: &seen, Current: true},
			{DeviceID: servicetest.DeviceID2, Name: "Deck", Type: protocol.DeviceTypeSteamDeck, State: protocol.DeviceStateRemoved},
		}},
		device: daemon.DeviceResult{Device: daemon.DeviceItem{DeviceID: servicetest.DeviceID2, Name: "Deck", Type: protocol.DeviceTypeSteamDeck, State: protocol.DeviceStateRemoved}},
	}
	c, _ := dialFake(t, f)
	ctx := context.Background()
	check := func(name string, got, want any, err error) {
		t.Helper()
		if err != nil {
			t.Errorf("%s: %v", name, err)
			return
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s through the local API differs:\n%+v\nwant\n%+v", name, got, want)
		}
	}
	req := daemon.AccountRequest{ServerURL: "https://sync.example.test", DeviceName: "Deck", DeviceType: protocol.DeviceTypeSteamDeck}
	account, err := c.CreateAccount(ctx, req)
	check("account", account, f.account, err)
	joined, err := c.StartJoin(ctx, req)
	check("join", joined, f.join, err)
	status, err := c.JoinStatus(ctx)
	check("join status", status, f.join, err)
	cancelled, err := c.CancelJoin(ctx)
	check("cancel", cancelled, daemon.JoinStatus{State: daemon.JoinNone}, err)
	paired, err := c.Pair(ctx, "abcd-efgh")
	check("pair", paired, f.pair, err)
	devices, err := c.Devices(ctx)
	check("devices", devices, f.devices, err)
	renamed, err := c.RenameDevice(ctx, "0190a1b2", "Deck du salon")
	check("rename", renamed, f.device, err)
	removed, err := c.RemoveDevice(ctx, servicetest.DeviceID2)
	check("remove", removed, f.device, err)

	want := []string{
		"account https://sync.example.test Deck steam_deck", "join https://sync.example.test Deck steam_deck",
		"status", "cancel", "pair abcd-efgh", "devices", "rename 0190a1b2 Deck du salon", "remove " + servicetest.DeviceID2,
	}
	if got := f.recorded(); !slices.Equal(got, want) {
		t.Errorf("operations called:\n%q\nwant\n%q", got, want)
	}
}

// The routes of story 7.1 refuse a bad request with a problem before any
// operation runs; /v1/join names its three methods in Allow.
func TestLocalAPIAccountRoutesRefuseBadRequests(t *testing.T) {
	f := &accountExec{}
	_, srv := dialFake(t, f)
	cases := []struct {
		method, path, body string
		status             int
		code               string
	}{
		{http.MethodGet, "/v1/account", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodPost, "/v1/account", "", http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/account", `{"server_url":"https://x.test","password":"p"}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPut, "/v1/join", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodPatch, "/v1/join", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodPost, "/v1/join", "{", http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/join", `{"email":"a@b.test"}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodGet, "/v1/approvals", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodPost, "/v1/approvals", `{"code":"ABCD-EFGH"}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/devices", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodGet, "/v1/devices/rename", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodPost, "/v1/devices/rename", `{"device":"0190a1b2"}{}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/devices/rename", `{"id":"0190a1b2","name":"x"}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodDelete, "/v1/devices/remove", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodPost, "/v1/devices/remove", `{"device":"` + strings.Repeat("a", 70<<10) + `"}`, http.StatusRequestEntityTooLarge, localapi.CodeRequestTooLarge},
	}
	for _, c := range cases {
		req, _ := http.NewRequest(c.method, srv.URL+c.path, strings.NewReader(c.body))
		req.Header.Set("Authorization", "Bearer "+fakeToken)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if c.path == "/v1/join" && resp.StatusCode == http.StatusMethodNotAllowed {
			if allow := resp.Header.Get("Allow"); allow != "DELETE, GET, POST" {
				t.Errorf("%s /v1/join: Allow %q", c.method, allow)
			}
		}
		if resp.StatusCode != c.status {
			t.Errorf("%s %s %.40q: status %d, want %d", c.method, c.path, c.body, resp.StatusCode, c.status)
		}
		if p := problemOf(t, resp); p.Code != c.code {
			t.Errorf("%s %s %.40q: code %q, want %q", c.method, c.path, c.body, p.Code, c.code)
		}
	}
	if calls := f.recorded(); len(calls) != 0 {
		t.Errorf("operations ran on refused requests: %q", calls)
	}
	// Without the token, the new routes answer 401 like the others.
	for _, path := range []string{"/v1/account", "/v1/join", "/v1/approvals", "/v1/devices"} {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if p := problemOf(t, resp); resp.StatusCode != http.StatusUnauthorized || p.Code != localapi.CodeInvalidLocalToken {
			t.Errorf("GET %s without the token: status %d, code %q", path, resp.StatusCode, p.Code)
		}
	}
}

// The error codes of story 7.1 have their HTTP status, and the Client gives
// them back as the *daemon.OpError the operation returned.
func TestLocalAPIAccountErrorCodes(t *testing.T) {
	cases := []struct {
		code   string
		status int
	}{
		{daemon.CodeAlreadyLinked, http.StatusConflict},
		{daemon.CodeAmbiguousDevice, http.StatusConflict},
		{daemon.CodePairingCodeUsed, http.StatusConflict},
		{daemon.CodeCurrentDevice, http.StatusConflict},
		{daemon.CodeNotEnrolled, http.StatusConflict},
		{daemon.CodeUnknownDevice, http.StatusNotFound},
		{daemon.CodePairingCodeInvalid, http.StatusNotFound},
		{daemon.CodeDeviceNotFound, http.StatusNotFound},
		{daemon.CodePairingCodeExpired, http.StatusGone},
		{daemon.CodeTooManyCodeAttempts, http.StatusTooManyRequests},
		{daemon.CodeTooManyAccounts, http.StatusTooManyRequests},
		{daemon.CodeTooManyPairings, http.StatusTooManyRequests},
		{daemon.CodeServiceUnreachable, http.StatusServiceUnavailable},
		{daemon.CodeServiceError, http.StatusBadGateway},
		{daemon.CodeInvalidServerURL, http.StatusBadRequest},
	}
	for _, c := range cases {
		const message = "a message for the player"
		f := &accountExec{err: &daemon.OpError{Code: c.code, Message: message}}
		client, srv := dialFake(t, f)

		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/approvals", strings.NewReader(`{"pairing_code":"ABCD-EFGH"}`))
		req.Header.Set("Authorization", "Bearer "+fakeToken)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != c.status {
			t.Errorf("%s: status %d, want %d", c.code, resp.StatusCode, c.status)
		}
		if p := problemOf(t, resp); p.Code != c.code || p.Detail != message {
			t.Errorf("%s: problem %+v", c.code, p)
		}

		ctx := context.Background()
		errs := map[string]error{}
		_, errs["account"] = client.CreateAccount(ctx, daemon.AccountRequest{ServerURL: "https://x.test"})
		_, errs["join"] = client.StartJoin(ctx, daemon.AccountRequest{ServerURL: "https://x.test"})
		_, errs["status"] = client.JoinStatus(ctx)
		_, errs["cancel"] = client.CancelJoin(ctx)
		_, errs["pair"] = client.Pair(ctx, "ABCD-EFGH")
		_, errs["devices"] = client.Devices(ctx)
		_, errs["rename"] = client.RenameDevice(ctx, "0190a1b2", "x")
		_, errs["remove"] = client.RemoveDevice(ctx, "0190a1b2")
		for name, err := range errs {
			var opErr *daemon.OpError
			if !errors.As(err, &opErr) || opErr.Code != c.code || opErr.Message != message {
				t.Errorf("%s: %s through the Client: %v", c.code, name, err)
			}
		}
	}
}

// stillClock is a monotonic clock that does not move: the countdowns of a
// call through the local API and of a direct call are the same.
type stillClock struct{}

func (stillClock) Now() time.Duration { return 0 }

func (stillClock) Sleep(ctx context.Context, _ time.Duration) error { return ctx.Err() }

// opsAndClient returns Ops on a new state folder and a Client of a local API
// that serves them.
func opsAndClient(t *testing.T) (*daemon.Ops, *localapi.Client) {
	t.Helper()
	appdata := t.TempDir()
	synthtest.EdenAndLichii(t, appdata)
	stateDir := t.TempDir()
	ops, err := daemon.New(daemon.Config{
		StateDir: stateDir, GOOS: "windows", Getenv: synthtest.Env(appdata), Clock: stillClock{},
		Hostname: func() (string, error) { return "test-host", nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(localapi.Handler(ops, fakeToken, nil))
	t.Cleanup(srv.Close)
	addr := strings.TrimPrefix(srv.URL, "http://")
	if err := os.WriteFile(filepath.Join(stateDir, localapi.AddrFile), []byte(addr+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, localapi.TokenFile), []byte(fakeToken+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := localapi.Dial(stateDir, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	return ops, c
}

// sameJSON compares two results as the CLI reads them, in JSON.
func sameJSON(t *testing.T, name string, viaAPI, direct any) {
	t.Helper()
	a, errA := json.Marshal(viaAPI)
	b, errB := json.Marshal(direct)
	if errA != nil || errB != nil {
		t.Fatalf("%s: %v %v", name, errA, errB)
	}
	if string(a) != string(b) {
		t.Errorf("%s through the local API differs:\n%s\ndirect\n%s", name, a, b)
	}
}

// sameCode checks that a call through the local API and a direct call fail
// with the same operation code.
func sameCode(t *testing.T, name string, viaAPI, direct error, want string) {
	t.Helper()
	var a, b *daemon.OpError
	if !errors.As(viaAPI, &a) || !errors.As(direct, &b) || a.Code != want || b.Code != want {
		t.Errorf("%s: through the local API %v, direct %v, want %s", name, viaAPI, direct, want)
	}
}

// E07-REQ-19: each operation of story 7.1 run through the local API gives
// what the same Ops give in process, on the fake Service.
func TestLocalAPIAccountOperationsMatchOps(t *testing.T) {
	svc := servicetest.New(t)
	ctx := context.Background()
	opsA, cA := opsAndClient(t)
	if _, err := opsA.Enroll(ctx, svc.URL, servicetest.Token); err != nil {
		t.Fatal(err)
	}
	opsB, cB := opsAndClient(t)
	opsC, cC := opsAndClient(t)

	// A linked Device neither creates nor joins.
	_, viaAPI := cA.CreateAccount(ctx, daemon.AccountRequest{ServerURL: svc.URL})
	_, direct := opsA.CreateAccount(ctx, daemon.AccountRequest{ServerURL: svc.URL})
	sameCode(t, "account while linked", viaAPI, direct, daemon.CodeAlreadyLinked)

	req := daemon.AccountRequest{ServerURL: svc.URL, DeviceName: "Deck", DeviceType: protocol.DeviceTypeSteamDeck}
	joinAPI, err := cB.StartJoin(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	joinDirect, err := opsB.StartJoin(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, "join", joinAPI, joinDirect)
	statusAPI, err := cB.JoinStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	statusDirect, err := opsB.JoinStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, "pending status", statusAPI, statusDirect)
	if statusAPI.State != daemon.JoinWaiting || statusAPI.PairingCode == "" {
		t.Errorf("pending status %+v", statusAPI)
	}

	paired, err := cA.Pair(ctx, joinAPI.PairingCode)
	if err != nil || paired != (daemon.PairResult{DeviceName: "Deck", DeviceType: protocol.DeviceTypeSteamDeck}) {
		t.Errorf("pair: %+v, %v", paired, err)
	}
	_, viaAPI = cA.Pair(ctx, joinAPI.PairingCode)
	_, direct = opsA.Pair(ctx, joinAPI.PairingCode)
	sameCode(t, "second approval", viaAPI, direct, daemon.CodePairingCodeUsed)
	_, viaAPI = cA.Pair(ctx, "not a code")
	_, direct = opsA.Pair(ctx, "not a code")
	sameCode(t, "malformed code", viaAPI, direct, daemon.CodePairingCodeInvalid)

	linkedAPI, err := cB.JoinStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	linkedDirect, err := opsB.JoinStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, "linked status", linkedAPI, linkedDirect)
	if linkedAPI.State != daemon.JoinLinked || linkedAPI.PlayerID != servicetest.PlayerID || linkedAPI.PairingDurationMS == nil {
		t.Errorf("linked status %+v", linkedAPI)
	}

	devicesAPI, err := cA.Devices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	devicesDirect, err := opsA.Devices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, "devices", devicesAPI, devicesDirect)
	if len(devicesAPI.Devices) != 3 {
		t.Errorf("devices %+v", devicesAPI)
	}

	renamedAPI, err := cA.RenameDevice(ctx, servicetest.DeviceID2, "Old VM")
	if err != nil {
		t.Fatal(err)
	}
	renamedDirect, err := opsA.RenameDevice(ctx, servicetest.DeviceID2, "Old VM")
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, "rename", renamedAPI, renamedDirect)
	_, viaAPI = cA.RenameDevice(ctx, "0190a1b2", "x")
	_, direct = opsA.RenameDevice(ctx, "0190a1b2", "x")
	sameCode(t, "ambiguous rename", viaAPI, direct, daemon.CodeAmbiguousDevice)

	removedAPI, err := cA.RemoveDevice(ctx, servicetest.DeviceID2)
	if err != nil {
		t.Fatal(err)
	}
	removedDirect, err := opsA.RemoveDevice(ctx, servicetest.DeviceID2)
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, "remove", removedAPI, removedDirect)
	if removedAPI.Device.State != protocol.DeviceStateRemoved {
		t.Errorf("removed %+v", removedAPI)
	}
	_, viaAPI = cA.RemoveDevice(ctx, servicetest.DeviceID)
	_, direct = opsA.RemoveDevice(ctx, servicetest.DeviceID)
	sameCode(t, "remove this device", viaAPI, direct, daemon.CodeCurrentDevice)

	cancelAPI, err := cB.CancelJoin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cancelDirect, err := opsB.CancelJoin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, "cancel", cancelAPI, cancelDirect)

	// A new account through the local API; the same Ops then refuse a second
	// one, linked.
	account, err := cC.CreateAccount(ctx, daemon.AccountRequest{ServerURL: svc.URL})
	if err != nil {
		t.Fatal(err)
	}
	devs := svc.Devices()
	if last := devs[len(devs)-1]; account.DeviceID != last.ID || account.DeviceName != "test-host" || account.PlayerID == servicetest.PlayerID {
		t.Errorf("account %+v, last Device %+v", account, last)
	}
	_, viaAPI = cC.CreateAccount(ctx, daemon.AccountRequest{ServerURL: svc.URL})
	_, direct = opsC.CreateAccount(ctx, daemon.AccountRequest{ServerURL: svc.URL})
	sameCode(t, "second account", viaAPI, direct, daemon.CodeAlreadyLinked)
}
