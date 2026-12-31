package localapi_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/localapi"
)

// updateExec answers the operations of story 4.1 with canned results; the
// other operations are not called.
type updateExec struct {
	daemon.Executor

	mu    sync.Mutex
	calls []string
	res   daemon.UpdateResult
	err   error
	// apply replaces the canned answer of UpdateApply.
	apply func(ctx context.Context)
}

func (f *updateExec) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
}

func (f *updateExec) UpdateCheck(context.Context) (daemon.UpdateResult, error) {
	f.record("check")
	return f.res, f.err
}

func (f *updateExec) UpdateApply(ctx context.Context) (daemon.UpdateResult, error) {
	f.record("apply")
	if f.apply != nil {
		f.apply(ctx)
	}
	return f.res, f.err
}

func (f *updateExec) UpdateApplyWith(_ context.Context, opts daemon.UpdateOptions) (daemon.UpdateResult, error) {
	f.record(fmt.Sprintf("apply %+v", opts))
	return f.res, f.err
}

func (f *updateExec) SetAutoUpdate(_ context.Context, on bool) (daemon.UpdateState, error) {
	f.record(fmt.Sprintf("automatic %v", on))
	return daemon.UpdateState{AvailableVersion: "0.3.0", Automatic: on}, f.err
}

// What the desktop application asks by itself, and the choice of the player.
func TestLocalAPIAutomaticUpdate(t *testing.T) {
	f := &updateExec{res: daemon.UpdateResult{State: daemon.UpdateAvailable}}
	c, srv := dialFake(t, f)
	ctx := context.Background()
	if _, err := c.UpdateApplyWith(ctx, daemon.UpdateOptions{Background: true, DownloadOnly: true}); err != nil {
		t.Fatal(err)
	}
	if got, err := c.SetAutoUpdate(ctx, false); err != nil || got.Automatic || got.AvailableVersion != "0.3.0" {
		t.Errorf("settings = %+v, %v", got, err)
	}
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/update/settings", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer "+fakeToken)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("settings without a choice = %d, want 400", resp.StatusCode)
	}
	want := []string{"apply {Background:true DownloadOnly:true}", "automatic false"}
	if !slices.Equal(f.calls, want) {
		t.Errorf("operations called: %q", f.calls)
	}
}

// E04-REQ-31 to E04-REQ-34: POST /v1/update/check and /v1/update/apply give
// the result of the operation unchanged, a refusal included, and refuse a
// body that is not an empty object.
func TestLocalAPIUpdateRoutes(t *testing.T) {
	f := &updateExec{res: daemon.UpdateResult{
		State: daemon.UpdateAvailable, CurrentVersion: "0.2.0", AvailableVersion: "0.3.0",
		Kind: "daemon", Target: "linux-amd64",
	}}
	c, srv := dialFake(t, f)
	ctx := context.Background()
	got, err := c.UpdateCheck(ctx)
	if err != nil || !reflect.DeepEqual(got, f.res) {
		t.Errorf("check = %+v, %v; want %+v", got, err, f.res)
	}
	f.res = daemon.UpdateResult{State: daemon.UpdateRefused, CurrentVersion: "0.2.0", Kind: "daemon", Target: "linux-amd64", Code: "update_invalid_signature"}
	got, err = c.UpdateApply(ctx)
	if err != nil || !reflect.DeepEqual(got, f.res) {
		t.Errorf("apply = %+v, %v; want %+v", got, err, f.res)
	}

	post := func(path, body, token string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(raw)
	}
	f.res = daemon.UpdateResult{State: daemon.UpdateDisabled, CurrentVersion: "0.2.0", Kind: "daemon", Target: "linux-amd64", Code: "update_no_trusted_key"}
	if code, body := post("/v1/update/check", "{}", fakeToken); code != http.StatusOK ||
		!strings.Contains(body, `"state":"disabled"`) || !strings.Contains(body, `"restart_required":false`) || strings.Contains(body, "available_version") {
		t.Errorf("POST /v1/update/check {} = %d %s", code, body)
	}
	for _, path := range []string{"/v1/update/check", "/v1/update/apply"} {
		if code, body := post(path, `{"force":true}`, fakeToken); code != http.StatusBadRequest || !strings.Contains(body, daemon.CodeInvalidRequest) {
			t.Errorf("POST %s with an unknown field = %d %s", path, code, body)
		}
		if code, _ := post(path, "", ""); code != http.StatusUnauthorized {
			t.Errorf("POST %s without the token = %d, want 401", path, code)
		}
		req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+fakeToken)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("GET %s = %d, want 405", path, resp.StatusCode)
		}
	}

	// A local failure is a problem, as for any operation.
	f.err = errors.New("state folder unreadable")
	if _, err := c.UpdateCheck(ctx); err == nil {
		t.Error("a failed check gave no error")
	}
	f.mu.Lock()
	calls := slices.Clone(f.calls)
	f.mu.Unlock()
	if !slices.Equal(calls, []string{"check", "apply", "check", "check"}) {
		t.Errorf("operations called: %q", calls)
	}
}

// The routes of story 4.1 are listed with the others.
func TestLocalAPIUpdateRoutesListed(t *testing.T) {
	want := map[string]bool{"POST /v1/update/check": false, "POST /v1/update/apply": false, "POST /v1/update/settings": false}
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

// Story 4.7: the application waits 10 minutes for an answer, a download may
// take 30 (updateDownloadTimeout). When it hangs up, the update goes on:
// otherwise a player on a slow line would never leave the first version.
func TestLocalAPIUpdateApplyOutlivesTheCaller(t *testing.T) {
	entered, hungUp, seen := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	f := &updateExec{apply: func(ctx context.Context) {
		close(entered)
		<-hungUp
		select {
		case <-ctx.Done():
			seen <- ctx.Err()
		case <-time.After(500 * time.Millisecond):
			seen <- nil
		}
	}}
	c, _ := dialFake(t, f)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := c.UpdateApply(ctx)
		done <- err
	}()
	<-entered
	cancel()
	if err := <-done; err == nil {
		t.Error("the caller got an answer after it hung up")
	}
	close(hungUp)
	if err := <-seen; err != nil {
		t.Errorf("the update was cancelled with its caller: %v", err)
	}
}
