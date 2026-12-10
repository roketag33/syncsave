package localapi_test

import (
	"context"
	"io"
	"net/http"
	"sync"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// purchaseExec answers PurchaseLink with a canned result and counts the
// calls. The other operations are not called: the embedded Executor is
// nil.
type purchaseExec struct {
	daemon.Executor

	mu    sync.Mutex
	calls int
	link  daemon.PurchaseLink
	err   error
}

func (f *purchaseExec) PurchaseLink(context.Context) (daemon.PurchaseLink, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.link, f.err
}

func (f *purchaseExec) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// Story 7.4: POST /v1/purchases, without a body, gives the purchase link
// of the Daemon unchanged through Handler and Client, as {url, expires_at};
// GET is refused, and purchase_unavailable is a 503 that keeps its code
// and its message.
func TestLocalAPIPurchaseLink(t *testing.T) {
	f := &purchaseExec{link: daemon.PurchaseLink{
		URL:       "https://sync.example/base/buy?ref=spr_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		ExpiresAt: "2026-12-02T12:00:00Z",
	}}
	c, srv := dialFake(t, f)
	ctx := context.Background()
	got, err := c.PurchaseLink(ctx)
	if err != nil || got != f.link {
		t.Errorf("purchase link through the local API = %+v, %v; want %+v", got, err, f.link)
	}

	send := func(method string) *http.Response {
		t.Helper()
		req, _ := http.NewRequest(method, srv.URL+"/v1/purchases", nil)
		req.Header.Set("Authorization", "Bearer "+fakeToken)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	resp := send(http.MethodPost)
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	want := `{"url":"` + f.link.URL + `","expires_at":"2026-12-02T12:00:00Z"}` + "\n"
	if resp.StatusCode != http.StatusOK || string(raw) != want {
		t.Errorf("POST /v1/purchases = %d %q; want %q", resp.StatusCode, raw, want)
	}
	resp = send(http.MethodGet)
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get("Allow") != http.MethodPost {
		t.Errorf("GET /v1/purchases: status %d, Allow %q; want 405 POST", resp.StatusCode, resp.Header.Get("Allow"))
	}

	message := "this Service sells nothing: its administrator has not configured a payment provider"
	f.err = &daemon.OpError{Code: daemon.CodePurchaseUnavailable, Message: message}
	if p := problemOf(t, send(http.MethodPost)); p.Status != http.StatusServiceUnavailable || p.Code != daemon.CodePurchaseUnavailable || p.Detail != message {
		t.Errorf("purchase_unavailable: %+v", p)
	}
	if _, err := c.PurchaseLink(ctx); codeOfErr(err) != daemon.CodePurchaseUnavailable || err.Error() != message {
		t.Errorf("purchase_unavailable through the Client: %v", err)
	}
	if n := f.count(); n != 4 {
		t.Errorf("%d operations called, want 4 (GET never reaches the Daemon)", n)
	}
}
