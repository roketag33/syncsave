package localapi_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/localapi"
	"github.com/roketag33/syncsave/internal/protocol"
)

// fakeKey is a made-up licence key: no seller ever issued it.
const fakeKey = "FAKE-KEY0-LOCAL-0001"

// accountWebExec answers AccountLink and EnterLicenceKey with canned
// results and records the requests. The other operations are not called:
// the embedded Executor is nil.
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

func (f *accountWebExec) counts() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.links, len(f.keys)
}

// Story 7.3: POST /v1/account/link, without a body, gives the access link
// of the Daemon unchanged through Handler and Client, as {url,
// expires_at}; GET is refused.
func TestLocalAPIAccountLink(t *testing.T) {
	f := &accountWebExec{link: daemon.AccountLink{
		URL:       "https://sync.example/account/open?t=sal_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		ExpiresAt: "2026-12-10T12:10:00Z",
	}}
	c, srv := dialFake(t, f)
	got, err := c.AccountLink(context.Background())
	if err != nil || got != f.link {
		t.Errorf("account link through the local API = %+v, %v; want %+v", got, err, f.link)
	}
	resp := sendLocal(t, srv, http.MethodPost, "/v1/account/link", "")
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	want := `{"url":"` + f.link.URL + `","expires_at":"2026-12-10T12:10:00Z"}` + "\n"
	if resp.StatusCode != http.StatusOK || string(raw) != want {
		t.Errorf("POST /v1/account/link = %d %q; want %q", resp.StatusCode, raw, want)
	}
	resp = sendLocal(t, srv, http.MethodGet, "/v1/account/link", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get("Allow") != http.MethodPost {
		t.Errorf("GET /v1/account/link: status %d, Allow %q; want 405 POST", resp.StatusCode, resp.Header.Get("Allow"))
	}
	f.err = &daemon.OpError{Code: daemon.CodeNotEnrolled, Message: "this device is not linked to an account"}
	if p := problemOf(t, sendLocal(t, srv, http.MethodPost, "/v1/account/link", "")); p.Status != http.StatusConflict || p.Code != daemon.CodeNotEnrolled {
		t.Errorf("not_enrolled: %+v", p)
	}
	if links, _ := f.counts(); links != 3 {
		t.Errorf("%d operations called, want 3 (GET never reaches the Daemon)", links)
	}
}

// Story 7.3: POST /v1/licence/key passes its body to the Daemon and gives
// its result back; a body that is missing or holds an unknown field is
// refused before the Daemon; the refusals keep their code with their
// status (404, 409, 429); the log of the request holds no key.
func TestLocalAPIEnterLicenceKey(t *testing.T) {
	f := &accountWebExec{key: daemon.LicenceKeyResult{
		Outcome: protocol.KeyCreated, LicenceState: protocol.LicenceActive, ServerURL: "https://sync.example",
		PlayerID: "0190a1b2-c3d4-7e5f-8a9b-300000000009", DeviceID: "0190a1b2-c3d4-7e5f-8a9b-200000000010",
		DeviceName: "Deck", DeviceType: protocol.DeviceTypeSteamDeck,
	}}
	var logs bytes.Buffer
	srv := httptest.NewServer(localapi.Handler(f, fakeToken, slog.New(slog.NewJSONHandler(&logs, nil))))
	t.Cleanup(srv.Close)
	c, _ := dialFake(t, f)

	req := daemon.LicenceKeyRequest{ServerURL: "https://sync.example", DeviceName: "Deck", DeviceType: "steam_deck", LicenceKey: fakeKey}
	got, err := c.EnterLicenceKey(context.Background(), req)
	if err != nil || got != f.key {
		t.Errorf("licence key through the local API = %+v, %v; want %+v", got, err, f.key)
	}
	resp := sendLocal(t, srv, http.MethodPost, "/v1/licence/key", `{"licence_key":"`+fakeKey+`"}`)
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"created"`) {
		t.Errorf("POST /v1/licence/key = %d %s", resp.StatusCode, raw)
	}
	f.mu.Lock()
	recorded := append([]daemon.LicenceKeyRequest(nil), f.keys...)
	f.mu.Unlock()
	if len(recorded) != 2 || recorded[0] != req || recorded[1] != (daemon.LicenceKeyRequest{LicenceKey: fakeKey}) {
		t.Errorf("requests passed to the Daemon: %+v", recorded)
	}

	for _, body := range []string{"", `{"licence_key":"x","password":"p"}`, `[]`} {
		if p := problemOf(t, sendLocal(t, srv, http.MethodPost, "/v1/licence/key", body)); p.Status != http.StatusBadRequest || p.Code != daemon.CodeInvalidRequest {
			t.Errorf("body %q: %+v, want 400 invalid_request", body, p)
		}
	}
	if _, keys := f.counts(); keys != 2 {
		t.Errorf("refused bodies reached the Daemon: %d calls", keys)
	}

	for _, e := range []struct {
		code   string
		status int
	}{
		{daemon.CodeLicenceKeyInvalid, http.StatusNotFound},
		{daemon.CodeLicenceKeyOtherAccount, http.StatusConflict},
		{daemon.CodeTooManyKeyAttempts, http.StatusTooManyRequests},
	} {
		f.err = &daemon.OpError{Code: e.code, Message: "the Service refused to take the licence key"}
		if p := problemOf(t, sendLocal(t, srv, http.MethodPost, "/v1/licence/key", `{"licence_key":"`+fakeKey+`"}`)); p.Status != e.status || p.Code != e.code {
			t.Errorf("%s: %+v, want %d", e.code, p, e.status)
		}
		if _, err := c.EnterLicenceKey(context.Background(), req); codeOfErr(err) != e.code {
			t.Errorf("%s through the Client: %v", e.code, err)
		}
	}
	if out := logs.String(); !strings.Contains(out, `"route":"/v1/licence/key"`) || strings.Contains(out, fakeKey) {
		t.Errorf("log of the requests:\n%s", out)
	}
}

// sendLocal sends a request with the local token to srv; an empty body
// sends none.
func sendLocal(t *testing.T, srv *httptest.Server, method, path, body string) *http.Response {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, _ := http.NewRequest(method, srv.URL+path, r)
	req.Header.Set("Authorization", "Bearer "+fakeToken)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}
