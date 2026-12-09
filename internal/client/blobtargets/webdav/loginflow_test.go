package webdav_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/client/blobtargets/webdav"
	"github.com/roketag33/syncsave/internal/client/blobtargets/webdav/webdavtest"
	"github.com/roketag33/syncsave/internal/protocol"
)

// E08-REQ-04: the Login Flow v2 against the fake Nextcloud: waiting, then
// the credential once, then waiting again; the credential works on the
// WebDAV.
func TestLoginFlow(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := webdavtest.New(t)
	appPassword := "app-" + rand.Text()
	s.LoginFlow(s.User, appPassword)

	l, err := webdav.StartLogin(ctx, s.Client(), s.Origin)
	if err != nil {
		t.Fatalf("StartLogin = %v", err)
	}
	if !strings.HasPrefix(l.URL, s.Origin+"/") {
		t.Errorf("login address %q does not start with %q", l.URL, s.Origin)
	}
	cred, done, err := l.Poll(ctx, s.Client())
	if err != nil || done || cred != (webdav.Credentials{}) {
		t.Fatalf("Poll before approval = %+v, %v, %v; want nothing, false, nil", cred.Username, done, err)
	}

	s.ApproveLogin()
	cred, done, err = l.Poll(ctx, s.Client())
	if err != nil || !done {
		t.Fatalf("Poll after approval = done %v, %v; want done", done, err)
	}
	want := webdav.Credentials{URL: s.URL, Username: s.User, Password: appPassword}
	if cred != want {
		t.Errorf("Credentials = {%q, %q, password equal: %v}, want {%q, %q}",
			cred.URL, cred.Username, cred.Password == appPassword, want.URL, want.Username)
	}
	// Nextcloud gives the credential once.
	if _, done, err := l.Poll(ctx, s.Client()); err != nil || done {
		t.Errorf("Poll after the credential was given = done %v, %v; want false, nil", done, err)
	}
	if n := s.Requests(http.MethodPost); n != 4 {
		t.Errorf("%d POST, want 4 (start and three polls)", n)
	}

	// The WebDAV accepts the app password.
	s.SetPassword(appPassword)
	st, err := webdav.New(webdav.Config{URL: cred.URL, Username: cred.Username, Password: cred.Password, HTTPClient: s.Client()})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Test(ctx, player); err != nil {
		t.Errorf("Test with the credential of the Login Flow = %v", err)
	}
}

// E08-REQ-05: a server address in plain http towards a public host is
// refused before any request.
func TestStartLoginRefusesAddress(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, tc := range []struct {
		url  string
		want error
		code string
	}{
		{"http://cloud.example", protocol.ErrStorageURLInsecure, protocol.CodeStorageURLInsecure},
		{"http://cloud.example/nextcloud/", protocol.ErrStorageURLInsecure, protocol.CodeStorageURLInsecure},
		{"cloud.example", protocol.ErrStorageURLInvalid, protocol.CodeStorageURLInvalid},
		{"https://cloud.example/?x=1", protocol.ErrStorageURLInvalid, protocol.CodeStorageURLInvalid},
	} {
		l, err := webdav.StartLogin(ctx, nil, tc.url)
		if !errors.Is(err, tc.want) || l != nil {
			t.Errorf("StartLogin(%q) = login %v, %v; want no login, %v", tc.url, l != nil, err, tc.want)
			continue
		}
		if code := webdav.Code(err); code != tc.code {
			t.Errorf("StartLogin(%q) code = %q, want %q", tc.url, code, tc.code)
		}
	}
}

// fakeFlow is a Login Flow server whose answers the test chooses: login and
// endpoint get the origin of the server; the poll answers pollStatus with
// pollBody. It checks the form token of the poll.
type fakeFlow struct {
	login, endpoint func(origin string) string
	pollStatus      int
	pollBody        string
}

const fakeToken = "poll-token-secret-0123456789"

func (f fakeFlow) start(t *testing.T) (origin string, hc *http.Client) {
	t.Helper()
	srv := httptest.NewUnstartedServer(nil)
	origin = "https://" + srv.Listener.Addr().String()
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index.php/login/v2":
			_, _ = io.Copy(io.Discard, r.Body)
			raw, _ := json.Marshal(map[string]any{
				"poll":  map[string]string{"token": fakeToken, "endpoint": f.endpoint(origin)},
				"login": f.login(origin),
			})
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(raw)
		case "/poll":
			if r.Method != http.MethodPost || r.ParseForm() != nil || r.PostForm.Get("token") != fakeToken {
				http.Error(w, "bad poll", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(f.pollStatus)
			_, _ = io.WriteString(w, f.pollBody)
		default:
			http.NotFound(w, r)
		}
	})
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return origin, srv.Client()
}

func sameOrigin(path string) func(string) string {
	return func(origin string) string { return origin + path }
}

func fixed(addr string) func(string) string {
	return func(string) string { return addr }
}

// Every address the Login Flow answers passes ValidateStorageURL: https,
// or http towards a loopback address, even on another host.
func TestLoginFlowChecksAnsweredAddresses(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	const appPassword = "app-password-secret-xyz"

	t.Run("InsecureLoginAddress", func(t *testing.T) {
		origin, hc := fakeFlow{login: fixed("http://cloud.example/login/v2/flow/x"), endpoint: sameOrigin("/poll")}.start(t)
		_, err := webdav.StartLogin(ctx, hc, origin)
		if !errors.Is(err, protocol.ErrStorageURLInsecure) {
			t.Fatalf("StartLogin = %v, want ErrStorageURLInsecure", err)
		}
		if strings.Contains(err.Error(), fakeToken) {
			t.Error("the error message holds the poll token")
		}
	})

	t.Run("InsecurePollAddress", func(t *testing.T) {
		origin, hc := fakeFlow{login: sameOrigin("/flow"), endpoint: fixed("http://cloud.example/poll")}.start(t)
		if _, err := webdav.StartLogin(ctx, hc, origin); !errors.Is(err, protocol.ErrStorageURLInsecure) {
			t.Fatalf("StartLogin = %v, want ErrStorageURLInsecure", err)
		}
	})

	for _, tc := range []struct {
		name    string
		status  int
		body    string
		fails   bool  // Poll returns an error
		wantErr error // when not nil, the error Poll wraps
		// wantCred is the credential of a Poll that succeeds.
		wantCred webdav.Credentials
	}{
		{
			name:    "PublicHTTPServer",
			status:  http.StatusOK,
			body:    `{"server":"http://cloud.example","loginName":"bob","appPassword":"` + appPassword + `"}`,
			fails:   true,
			wantErr: protocol.ErrStorageURLInsecure,
		},
		{
			name:     "LoopbackHTTPServerOnAnotherHost",
			status:   http.StatusOK,
			body:     `{"server":"http://127.0.0.1:8081","loginName":"john doe","appPassword":"` + appPassword + `"}`,
			wantCred: webdav.Credentials{URL: "http://127.0.0.1:8081/remote.php/dav/files/john%20doe/", Username: "john doe", Password: appPassword},
		},
		{
			name:     "HTTPSServerInAFolder",
			status:   http.StatusOK,
			body:     `{"server":"https://cloud.example/nextcloud/","loginName":"bob","appPassword":"` + appPassword + `"}`,
			wantCred: webdav.Credentials{URL: "https://cloud.example/nextcloud/remote.php/dav/files/bob/", Username: "bob", Password: appPassword},
		},
		{
			name:   "MissingAppPassword",
			status: http.StatusOK,
			body:   `{"server":"https://cloud.example","loginName":"bob"}`,
			fails:  true,
		},
		{
			name:   "NotJSON",
			status: http.StatusOK,
			body:   `<html>` + appPassword + `</html>`,
			fails:  true,
		},
		{
			name:    "ServerError",
			status:  http.StatusServiceUnavailable,
			body:    `{}`,
			fails:   true,
			wantErr: webdav.ErrUnavailable,
		},
		{
			name:    "RefusedClient",
			status:  http.StatusForbidden,
			body:    `{}`,
			fails:   true,
			wantErr: webdav.ErrUnauthorized,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			origin, hc := fakeFlow{login: sameOrigin("/flow"), endpoint: sameOrigin("/poll"), pollStatus: tc.status, pollBody: tc.body}.start(t)
			l, err := webdav.StartLogin(ctx, hc, origin)
			if err != nil {
				t.Fatalf("StartLogin = %v", err)
			}
			if l.URL != origin+"/flow" {
				t.Errorf("login address = %q, want the one answered", l.URL)
			}
			cred, done, err := l.Poll(ctx, hc)
			if !tc.fails {
				if err != nil || !done || cred != tc.wantCred {
					t.Fatalf("Poll = {%q, %q, password equal: %v}, %v, %v; want {%q, %q}, done",
						cred.URL, cred.Username, cred.Password == tc.wantCred.Password, done, err, tc.wantCred.URL, tc.wantCred.Username)
				}
				return
			}
			if err == nil || done || cred != (webdav.Credentials{}) {
				t.Fatalf("Poll = done %v, %v; want an error and no credential", done, err)
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Errorf("Poll = %v, want %v", err, tc.wantErr)
			}
			if msg := err.Error(); strings.Contains(msg, appPassword) || strings.Contains(msg, fakeToken) || strings.Contains(msg, origin) {
				t.Errorf("the error message holds the app password, the token or an address: %q", msg)
			}
		})
	}
}

// A server out of reach gives ErrUnavailable; the flow goes on once it is
// back.
func TestLoginFlowServerDown(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := webdavtest.New(t)
	s.LoginFlow(s.User, "app-"+rand.Text())
	l, err := webdav.StartLogin(ctx, s.Client(), s.Origin)
	if err != nil {
		t.Fatal(err)
	}
	s.Down()
	if _, err := webdav.StartLogin(ctx, s.Client(), s.Origin); webdav.Code(err) != webdav.CodeUnavailable {
		t.Errorf("StartLogin with the server down = %v, want %q", err, webdav.CodeUnavailable)
	}
	if _, done, err := l.Poll(ctx, s.Client()); done || !errors.Is(err, webdav.ErrUnavailable) {
		t.Errorf("Poll with the server down = done %v, %v; want ErrUnavailable", done, err)
	}
	s.Up()
	if _, done, err := l.Poll(ctx, s.Client()); done || err != nil {
		t.Errorf("Poll once the server is back = done %v, %v; want false, nil", done, err)
	}
}

// A server without Login Flow answers 404 to its start.
func TestStartLoginWithoutLoginFlow(t *testing.T) {
	t.Parallel()
	s := webdavtest.New(t)
	_, err := webdav.StartLogin(context.Background(), s.Client(), s.Origin)
	if err == nil || webdav.Code(err) != webdav.CodeTestFailed {
		t.Errorf("StartLogin without Login Flow = %v (code %q), want %q", err, webdav.Code(err), webdav.CodeTestFailed)
	}
}
