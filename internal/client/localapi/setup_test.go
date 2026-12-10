package localapi_test

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// setupExec answers the setup operations of story 4.5 with a canned state
// and records the calls. The other operations are not called.
type setupExec struct {
	daemon.Executor

	mu    sync.Mutex
	calls []string
	err   error
	res   daemon.SetupState
}

func (f *setupExec) record(call string) (daemon.SetupState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
	return f.res, f.err
}

func (f *setupExec) recorded() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *setupExec) Setup(context.Context) (daemon.SetupState, error) { return f.record("setup") }

func (f *setupExec) SetReportsConsent(_ context.Context, consent bool) (daemon.SetupState, error) {
	if consent {
		return f.record("consent on")
	}
	return f.record("consent off")
}

func (f *setupExec) ChooseStorage(_ context.Context, kind string) (daemon.SetupState, error) {
	return f.record("storage " + kind)
}

func (f *setupExec) RecordFirstLaunch(context.Context) (daemon.SetupState, error) {
	return f.record("launch")
}

func (f *setupExec) FinishSetup(context.Context) (daemon.SetupState, error) { return f.record("done") }

// Story 4.5: the five setup routes pass to the operations, the consent and
// the storage kind from the body, and answer the setup as it is.
func TestLocalAPISetupRoundTrip(t *testing.T) {
	ms := int64(240000)
	f := &setupExec{res: daemon.SetupState{
		Enrolled: true, SetupPending: true, StorageKinds: []string{daemon.StorageService},
		StorageChosen: true, FirstLaunchRecorded: true, FirstSyncDone: true, FirstSyncDurationMS: &ms,
	}}
	log := &lockedLog{}
	c, srv := dialStorage(t, f, log)
	ctx := context.Background()

	for name, call := range map[string]func() (daemon.SetupState, error){
		"setup":       func() (daemon.SetupState, error) { return c.Setup(ctx) },
		"consent on":  func() (daemon.SetupState, error) { return c.SetReportsConsent(ctx, true) },
		"consent off": func() (daemon.SetupState, error) { return c.SetReportsConsent(ctx, false) },
		"storage":     func() (daemon.SetupState, error) { return c.ChooseStorage(ctx, daemon.StorageService) },
		"launch":      func() (daemon.SetupState, error) { return c.RecordFirstLaunch(ctx) },
		"done":        func() (daemon.SetupState, error) { return c.FinishSetup(ctx) },
	} {
		got, err := call()
		if err != nil || !reflect.DeepEqual(got, f.res) {
			t.Errorf("%s = %+v, %v; want %+v", name, got, err, f.res)
		}
	}
	calls := f.recorded()
	slices.Sort(calls)
	if want := []string{"consent off", "consent on", "done", "launch", "setup", "storage service"}; !slices.Equal(calls, want) {
		t.Errorf("operations called %q, want %q", calls, want)
	}

	// The consent is required, true or false; a wrong method is refused.
	if status, body := rawStorage(t, srv, http.MethodPost, "/v1/setup/consent", `{}`); status != http.StatusBadRequest {
		t.Errorf("consent without a value: %d %s", status, body)
	}
	if status, body := rawStorage(t, srv, http.MethodPost, "/v1/setup/consent", `{"consent":true,"extra":1}`); status != http.StatusBadRequest {
		t.Errorf("consent with an unknown field: %d %s", status, body)
	}
	if status, _ := rawStorage(t, srv, http.MethodPost, "/v1/setup", ""); status != http.StatusMethodNotAllowed {
		t.Errorf("POST /v1/setup: %d, want 405", status)
	}
	if !strings.Contains(log.String(), "/v1/setup") {
		t.Errorf("the log of the local API has no line for the setup routes:\n%s", log.String())
	}
}

// The codes of the setup come back as an OpError; an executor without the
// setup answers 404 not_found.
func TestLocalAPISetupErrors(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		code   string
		status int
	}{
		{daemon.CodeStorageNotOffered, http.StatusBadRequest},
		{daemon.CodeNotEnrolled, http.StatusConflict},
	} {
		f := &setupExec{err: &daemon.OpError{Code: tc.code, Message: "refused"}}
		c, srv := dialStorage(t, f, &lockedLog{})
		_, err := c.ChooseStorage(ctx, "webdav")
		var oe *daemon.OpError
		if !errors.As(err, &oe) || oe.Code != tc.code {
			t.Errorf("%s: %v", tc.code, err)
		}
		if status, _ := rawStorage(t, srv, http.MethodPost, "/v1/setup/storage", `{"kind":"webdav"}`); status != tc.status {
			t.Errorf("%s: status %d, want %d", tc.code, status, tc.status)
		}
	}
	_, srv := dialStorage(t, &storageExec{}, &lockedLog{})
	if status, body := rawStorage(t, srv, http.MethodGet, "/v1/setup", ""); status != http.StatusNotFound || !strings.Contains(string(body), "not_found") {
		t.Errorf("without the setup: %d %s, want 404 not_found", status, body)
	}
}
