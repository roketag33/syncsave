package localapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/localapi"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// launchExec answers the launch operations of story 4.3 with canned
// results and records what the handler passed. The other operations are
// not called: the embedded Executor is nil.
type launchExec struct {
	daemon.Executor

	mu    sync.Mutex
	calls []string
	reqs  []daemon.LaunchRequest
	res   daemon.LaunchResult
	state daemon.LaunchState
	list  daemon.LaunchesResult
	err   error
}

func (f *launchExec) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
}

func (f *launchExec) recorded() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *launchExec) Launch(_ context.Context, req daemon.LaunchRequest) (daemon.LaunchResult, error) {
	f.record("launch")
	f.mu.Lock()
	f.reqs = append(f.reqs, req)
	f.mu.Unlock()
	return f.res, f.err
}

func (f *launchExec) LaunchState(_ context.Context, id string) (daemon.LaunchState, error) {
	f.record("state " + id)
	return f.state, f.err
}

func (f *launchExec) Launches(context.Context) (daemon.LaunchesResult, error) {
	f.record("launches")
	return f.list, f.err
}

func (f *launchExec) ReleaseLaunch(_ context.Context, id string) (daemon.LaunchState, error) {
	f.record("release " + id)
	return daemon.LaunchState{LaunchID: id, Conflicts: []protocol.SaveKey{}}, f.err
}

const launchID = "0123456789abcdef0123456789abcdef"

func launchKey() protocol.SaveKey {
	return protocol.SaveKey{System: "switch", TitleID: synthtest.TitleA, FormatFamily: "switch-save-fs", Slot: "account"}
}

// Story 4.3: the four routes pass the request to the operations and the
// Client gets the same answers back.
func TestLocalAPILaunchRoundTrip(t *testing.T) {
	f := &launchExec{
		res:   daemon.LaunchResult{LaunchID: launchID, Adapter: "eden", Waiting: true, Conflicts: []protocol.SaveKey{launchKey()}, Sync: daemon.SyncResult{Items: []daemon.SyncItem{}}},
		state: daemon.LaunchState{LaunchID: launchID, Waiting: true, Conflicts: []protocol.SaveKey{launchKey()}},
		list:  daemon.LaunchesResult{Launches: []daemon.LaunchState{{LaunchID: launchID, Waiting: true, Conflicts: []protocol.SaveKey{launchKey()}}}},
	}
	c, _ := dialStorage(t, f, &lockedLog{})
	ctx := context.Background()

	res, err := c.Launch(ctx, daemon.LaunchRequest{Executable: "eden.exe"})
	if err != nil || res.LaunchID != launchID || !res.Waiting || res.Adapter != "eden" || len(res.Conflicts) != 1 || res.Conflicts[0] != launchKey() {
		t.Fatalf("Launch = %+v, %v", res, err)
	}
	f.mu.Lock()
	reqs := slices.Clone(f.reqs)
	f.mu.Unlock()
	if len(reqs) != 1 || reqs[0] != (daemon.LaunchRequest{Executable: "eden.exe"}) {
		t.Errorf("requests passed %+v", reqs)
	}
	st, err := c.LaunchState(ctx, launchID)
	if err != nil || !st.Waiting || st.LaunchID != launchID {
		t.Errorf("LaunchState = %+v, %v", st, err)
	}
	list, err := c.Launches(ctx)
	if err != nil || len(list.Launches) != 1 || list.Launches[0].LaunchID != launchID {
		t.Errorf("Launches = %+v, %v", list, err)
	}
	rel, err := c.ReleaseLaunch(ctx, launchID)
	if err != nil || rel.Waiting || rel.LaunchID != launchID {
		t.Errorf("ReleaseLaunch = %+v, %v", rel, err)
	}
	want := []string{"launch", "state " + launchID, "launches", "release " + launchID}
	if got := f.recorded(); !slices.Equal(got, want) {
		t.Errorf("operations called %q, want %q", got, want)
	}

	// An operation error keeps its code.
	f.err = &daemon.OpError{Code: daemon.CodeNotEnrolled, Message: "not enrolled"}
	var oe *daemon.OpError
	if _, err := c.Launch(ctx, daemon.LaunchRequest{}); !errors.As(err, &oe) || oe.Code != daemon.CodeNotEnrolled {
		t.Errorf("Launch error = %v, want not_enrolled", err)
	}
}

// Story 4.3: the bodies and the query of the launch routes are checked
// before the operations run.
func TestLocalAPILaunchRequests(t *testing.T) {
	f := &launchExec{
		res:   daemon.LaunchResult{Conflicts: []protocol.SaveKey{}, Sync: daemon.SyncResult{Items: []daemon.SyncItem{}}},
		state: daemon.LaunchState{LaunchID: launchID, Conflicts: []protocol.SaveKey{}},
		list:  daemon.LaunchesResult{Launches: []daemon.LaunchState{}},
	}
	_, srv := dialStorage(t, f, &lockedLog{})

	// An empty body launches every emulator.
	if code, body := rawStorage(t, srv, http.MethodPost, "/v1/launches", ""); code != http.StatusOK {
		t.Errorf("POST /v1/launches without a body: %d %s", code, body)
	}
	if code, _ := rawStorage(t, srv, http.MethodPost, "/v1/launches", `{"adapter":"eden","extra":1}`); code != http.StatusBadRequest {
		t.Errorf("POST /v1/launches with an unknown field: %d", code)
	}
	code, body := rawStorage(t, srv, http.MethodGet, "/v1/launches", "")
	var list daemon.LaunchesResult
	if code != http.StatusOK || json.Unmarshal(body, &list) != nil || list.Launches == nil {
		t.Errorf("GET /v1/launches: %d %s", code, body)
	}
	for _, c := range []struct{ method, path, body string }{
		{http.MethodGet, "/v1/launches/state", ""},
		{http.MethodGet, "/v1/launches/state?launch_id=", ""},
		{http.MethodPost, "/v1/launches/release", "{}"},
		{http.MethodPost, "/v1/launches/release", `{"launch_id":"  "}`},
		{http.MethodPost, "/v1/launches/release", ""},
	} {
		code, body := rawStorage(t, srv, c.method, c.path, c.body)
		var p protocol.Problem
		if code != http.StatusBadRequest || json.Unmarshal(body, &p) != nil || p.Code != daemon.CodeInvalidRequest {
			t.Errorf("%s %s %q: %d %s, want 400 invalid_request", c.method, c.path, c.body, code, body)
		}
	}
	if code, body := rawStorage(t, srv, http.MethodGet, "/v1/launches/state?launch_id="+launchID, ""); code != http.StatusOK {
		t.Errorf("GET /v1/launches/state: %d %s", code, body)
	}
	if code, _ := rawStorage(t, srv, http.MethodDelete, "/v1/launches", ""); code != http.StatusMethodNotAllowed {
		t.Errorf("DELETE /v1/launches: %d, want 405", code)
	}
	want := []string{"launch", "launches", "state " + launchID}
	if got := f.recorded(); !slices.Equal(got, want) {
		t.Errorf("operations called %q, want %q", got, want)
	}

	// Follow-up review: a body over 64 KiB is refused with 413, and every
	// launch route answers 401 without the token, before any operation.
	huge := `{"executable":"` + strings.Repeat("a", 70<<10) + `"}`
	for _, path := range []string{"/v1/launches", "/v1/launches/release"} {
		if code, body := rawStorage(t, srv, http.MethodPost, path, huge); code != http.StatusRequestEntityTooLarge {
			t.Errorf("POST %s with 70 KiB: %d %s, want 413", path, code, body)
		}
	}
	for _, c := range []struct{ method, path string }{
		{http.MethodPost, "/v1/launches"},
		{http.MethodGet, "/v1/launches"},
		{http.MethodGet, "/v1/launches/state?launch_id=" + launchID},
		{http.MethodPost, "/v1/launches/release"},
	} {
		req, err := http.NewRequest(c.method, srv.URL+c.path, strings.NewReader(`{"launch_id":"`+launchID+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s without the token: %d, want 401", c.method, c.path, resp.StatusCode)
		}
	}
	if got := f.recorded(); !slices.Equal(got, want) {
		t.Errorf("operations called by refused requests %q, want none more than %q", got, want)
	}
}

// Story 4.3: an executor without the launch operations answers 404
// not_found on the four routes, which syncsave run reads as "prepare
// without any wait".
func TestLocalAPILaunchWithoutTheOperations(t *testing.T) {
	type plain struct{ daemon.Executor }
	_, srv := dialStorage(t, plain{}, &lockedLog{})
	for _, c := range []struct{ method, path, body string }{
		{http.MethodPost, "/v1/launches", ""},
		{http.MethodGet, "/v1/launches", ""},
		{http.MethodGet, "/v1/launches/state?launch_id=" + launchID, ""},
		{http.MethodPost, "/v1/launches/release", `{"launch_id":"` + launchID + `"}`},
	} {
		code, body := rawStorage(t, srv, c.method, c.path, c.body)
		var p protocol.Problem
		if code != http.StatusNotFound || json.Unmarshal(body, &p) != nil || p.Code != localapi.CodeNotFound {
			t.Errorf("%s %s: %d %s, want 404 not_found", c.method, c.path, code, body)
		}
	}
}

// Story 4.3: the routes are listed with the others, so the contract test
// checks them.
func TestLocalAPILaunchRoutesListed(t *testing.T) {
	want := map[string]bool{"POST /v1/launches": false, "GET /v1/launches": false, "GET /v1/launches/state": false, "POST /v1/launches/release": false}
	for _, r := range localapi.Routes() {
		if _, ok := want[r.Method+" "+r.Path]; ok {
			want[r.Method+" "+r.Path] = true
		}
	}
	for route, ok := range want {
		if !ok {
			t.Errorf("%s is not listed by Routes", route)
		}
	}
}
