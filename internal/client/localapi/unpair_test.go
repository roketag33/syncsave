package localapi_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// unpairExec answers Unpair with a canned result and counts the calls. The
// other operations are not called: the embedded Executor is nil.
type unpairExec struct {
	daemon.Executor

	mu    sync.Mutex
	calls int
	res   daemon.UnpairResult
	err   error
}

func (f *unpairExec) Unpair(context.Context) (daemon.UnpairResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.res, f.err
}

func (f *unpairExec) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// Story 6.3, E06-REQ-59: POST /v1/devices/unpair, without a body, gives the
// result of Ops.Unpair through Handler and Client as {unpaired,
// queue_length}; a body other than {} is refused before the Daemon, GET is
// refused, and service_unreachable keeps its code.
func TestLocalAPIUnpair(t *testing.T) {
	f := &unpairExec{res: daemon.UnpairResult{Unpaired: true, QueueLength: 2}}
	c, srv := dialFake(t, f)
	ctx := context.Background()
	if got, err := c.Unpair(ctx); err != nil || got != f.res {
		t.Errorf("unpair through the local API = %+v, %v; want %+v", got, err, f.res)
	}

	send := func(method, body string) *http.Response {
		t.Helper()
		req, _ := http.NewRequest(method, srv.URL+"/v1/devices/unpair", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+fakeToken)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	resp := send(http.MethodPost, "{}")
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if want := `{"unpaired":true,"queue_length":2}` + "\n"; resp.StatusCode != http.StatusOK || string(raw) != want {
		t.Errorf("POST /v1/devices/unpair = %d %q; want %q", resp.StatusCode, raw, want)
	}
	if p := problemOf(t, send(http.MethodPost, `{"device":"x"}`)); p.Status != http.StatusBadRequest {
		t.Errorf("unpair with a body: %+v", p)
	}
	resp = send(http.MethodGet, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET /v1/devices/unpair: status %d, want 405", resp.StatusCode)
	}

	f.err = &daemon.OpError{Code: daemon.CodeServiceUnreachable, Message: "the Service cannot be reached"}
	if _, err := c.Unpair(ctx); codeOfErr(err) != daemon.CodeServiceUnreachable {
		t.Errorf("service_unreachable through the Client: %v", err)
	}
	if n := f.count(); n != 3 {
		t.Errorf("%d operations called, want 3", n)
	}
}
