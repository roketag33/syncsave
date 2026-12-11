package localapi_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/protocol"
)

// licenceExec answers the operations of story 7.2 with canned results and
// records the arguments the handler passed. The other operations are not
// called: the embedded Executor is nil.
type licenceExec struct {
	daemon.Executor

	mu    sync.Mutex
	calls []string
	err   error

	export daemon.ExportResult
	status daemon.StatusResult
}

func (f *licenceExec) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
}

func (f *licenceExec) recorded() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *licenceExec) Export(_ context.Context, out string) (daemon.ExportResult, error) {
	f.record("export " + out)
	return f.export, f.err
}

func (f *licenceExec) Status(context.Context) (daemon.StatusResult, error) {
	f.record("status")
	return f.status, f.err
}

// E07-REQ-39: POST /v1/exports passes the folder to the Daemon and gives
// its result unchanged through Handler and Client; an unknown field or
// GET is refused, and export_target_not_empty is a 409 that keeps its
// code.
func TestLocalAPIExportRoundTrip(t *testing.T) {
	out := "/home/player/export"
	f := &licenceExec{export: daemon.ExportResult{Out: out, Saves: []daemon.ExportedSave{
		{Key: keyA, VersionID: versionA, Folder: out + "/switch/switch-save-fs/" + keyA.TitleID + "--account"},
	}}}
	c, srv := dialFake(t, f)
	ctx := context.Background()
	got, err := c.Export(ctx, out)
	if err != nil || !reflect.DeepEqual(got, f.export) {
		t.Errorf("export through the local API = %+v, %v; want %+v", got, err, f.export)
	}

	post := func(method, body string) (*http.Response, protocol.Problem) {
		t.Helper()
		req, _ := http.NewRequest(method, srv.URL+"/v1/exports", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+fakeToken)
		req.Header.Set("Content-Type", "application/json")
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		var p protocol.Problem
		_ = json.Unmarshal(raw, &p)
		return resp, p
	}
	if resp, p := post(http.MethodPost, `{"out":"/x","extra":1}`); resp.StatusCode != http.StatusBadRequest || p.Code != daemon.CodeInvalidRequest {
		t.Errorf("unknown field: %d %+v", resp.StatusCode, p)
	}
	if resp, _ := post(http.MethodGet, ""); resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET /v1/exports: status %d, want 405", resp.StatusCode)
	}

	f.err = &daemon.OpError{Code: daemon.CodeExportTargetNotEmpty, Message: "the export folder is not empty"}
	if resp, p := post(http.MethodPost, `{"out":"/x"}`); resp.StatusCode != http.StatusConflict || p.Code != daemon.CodeExportTargetNotEmpty {
		t.Errorf("non-empty target: %d %+v", resp.StatusCode, p)
	}
	if _, err := c.Export(ctx, "/x"); codeOfErr(err) != daemon.CodeExportTargetNotEmpty {
		t.Errorf("non-empty target through the Client: %v", err)
	}
	if got := f.recorded(); !slices.Equal(got, []string{"export " + out, "export /x", "export /x"}) {
		t.Errorf("operations called: %q", got)
	}
}

// E07-REQ-34: GET /v1/status carries the licence object: suspended upload
// and its cause, the dates of the token as null without one.
func TestLocalAPIStatusCarriesLicence(t *testing.T) {
	until := "2026-12-15T12:00:00Z"
	f := &licenceExec{status: daemon.StatusResult{
		Saves: []daemon.StatusSave{}, Licence: daemon.LicenceStatus{
			Checked: true, UploadSuspended: true, Cause: protocol.CodeLicenceExpired,
			LicenceState: protocol.LicenceTrial, ExpiresAt: ptr("2026-12-31T12:00:00Z"), UploadUntil: &until,
		},
	}}
	c, srv := dialFake(t, f)
	got, err := c.Status(context.Background())
	if err != nil || !reflect.DeepEqual(got.Licence, f.status.Licence) {
		t.Errorf("licence through the local API = %+v, %v; want %+v", got.Licence, err, f.status.Licence)
	}
	f.status.Licence = daemon.LicenceStatus{}
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/status", nil)
	req.Header.Set("Authorization", "Bearer "+fakeToken)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	want := `"licence":{"checked":false,"upload_suspended":false,"expires_at":null,"upload_until":null,"hosting_until":null,"trial_days_left":null,"hosting_ended":false,"hosting_kept_until":null}`
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), want) {
		t.Errorf("GET /v1/status = %d %s; want %s", resp.StatusCode, raw, want)
	}
}

// codeOfErr is the code of an operation error, "" for another error.
func codeOfErr(err error) string {
	if oe, ok := err.(*daemon.OpError); ok {
		return oe.Code
	}
	return ""
}
