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
	"sync/atomic"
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

// Follow-up review of story 8.1 (M2): a player who logs in with another
// name than the id of the account (e-mail, LDAP, SSO) gets the WebDAV
// folder of the id, read from the OCS API; the credential works there.
func TestLoginFlowLoginNameDiffersFromUserID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := webdavtest.New(t)
	const loginName = "player@example.org"
	s.AddLoginName(loginName)
	appPassword := "app-" + rand.Text()
	s.LoginFlow(loginName, appPassword)
	l, err := webdav.StartLogin(ctx, s.Client(), s.Origin)
	if err != nil {
		t.Fatal(err)
	}
	s.ApproveLogin()
	gets := s.Requests(http.MethodGet)
	cred, done, err := l.Poll(ctx, s.Client())
	if err != nil || !done {
		t.Fatalf("Poll after approval = done %v, %v; want done", done, err)
	}
	if cred.URL != s.URL || cred.Username != loginName || cred.Password != appPassword {
		t.Fatalf("Credentials = {%q, %q}, want {%q, %q}: the folder of the user id, the login name", cred.URL, cred.Username, s.URL, loginName)
	}
	if s.Requests(http.MethodGet) != gets+1 {
		t.Errorf("%d GET for the user id, want 1", s.Requests(http.MethodGet)-gets)
	}
	s.SetPassword(appPassword)
	st, err := webdav.New(webdav.Config{URL: cred.URL, Username: cred.Username, Password: cred.Password, HTTPClient: s.Client()})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Test(ctx, player); err != nil {
		t.Errorf("Test with the credential of a login name = %v", err)
	}
}

// Follow-up review of story 8.1 (M2): Nextcloud gives the app password once;
// when the OCS API does not answer, the next Poll asks it again without
// polling again, and the credential arrives.
func TestLoginFlowUserIDTriedAgain(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	const appPassword = "app-password-secret-retry"
	failures, polls := &atomic.Int32{}, &atomic.Int32{}
	failures.Store(1)
	origin, _, hc := fakeFlow{
		login: sameOrigin("/flow"), endpoint: sameOrigin("/poll"), pollStatus: http.StatusOK,
		pollBody:    `{"server":"{origin}","loginName":"bob","appPassword":"` + appPassword + `"}`,
		ocsFailures: failures, polls: polls,
	}.start(t)
	l, err := webdav.StartLogin(ctx, hc, origin)
	if err != nil {
		t.Fatal(err)
	}
	cred, done, err := l.Poll(ctx, hc)
	if done || !errors.Is(err, webdav.ErrUnavailable) || cred != (webdav.Credentials{}) {
		t.Fatalf("Poll with the OCS API in maintenance = done %v, %v; want ErrUnavailable", done, err)
	}
	if strings.Contains(err.Error(), appPassword) {
		t.Error("the error message holds the app password")
	}
	cred, done, err = l.Poll(ctx, hc)
	if err != nil || !done || cred.URL != origin+"/remote.php/dav/files/bob/" || cred.Password != appPassword {
		t.Fatalf("second Poll = {%q}, done %v, %v; want the credential", cred.URL, done, err)
	}
	if n := polls.Load(); n != 1 {
		t.Errorf("%d polls, want 1: the app password is kept while the user id is read again", n)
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
// pollBody, where {origin} and {plain} stand for the address of this server
// and of a plain http server on 127.0.0.1. It checks the form token of the
// poll. Both servers answer the OCS user endpoint under any folder: the id
// is ocsID, or the login name of the request when ocsID is empty; the
// first ocsFailures answers are 503 when it is not nil. polls counts the
// polls when not nil.
type fakeFlow struct {
	login, endpoint func(origin string) string
	pollStatus      int
	pollBody        string
	ocsID           string
	ocsFailures     *atomic.Int32
	polls           *atomic.Int32
}

const fakeToken = "poll-token-secret-0123456789"

func (f fakeFlow) start(t *testing.T) (origin, plain string, hc *http.Client) {
	t.Helper()
	ocs := func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		switch {
		case r.Method != http.MethodGet || r.Header.Get("OCS-APIRequest") != "true" || r.URL.Query().Get("format") != "json":
			http.Error(w, "bad ocs request", http.StatusBadRequest)
			return
		case !ok || user == "" || pass == "":
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		case f.ocsFailures != nil && f.ocsFailures.Add(-1) >= 0:
			http.Error(w, "maintenance", http.StatusServiceUnavailable)
			return
		}
		id := f.ocsID
		if id == "" {
			id = user
		}
		raw, _ := json.Marshal(map[string]any{"ocs": map[string]any{"data": map[string]string{"id": id}}})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(raw)
	}
	plainSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/ocs/v2.php/cloud/user") {
			ocs(w, r)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(plainSrv.Close)
	plain = plainSrv.URL
	srv := httptest.NewUnstartedServer(nil)
	origin = "https://" + srv.Listener.Addr().String()
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch p := r.URL.Path; {
		case p == "/index.php/login/v2":
			_, _ = io.Copy(io.Discard, r.Body)
			raw, _ := json.Marshal(map[string]any{
				"poll":  map[string]string{"token": fakeToken, "endpoint": f.endpoint(origin)},
				"login": f.login(origin),
			})
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(raw)
		case p == "/poll":
			if r.Method != http.MethodPost || r.ParseForm() != nil || r.PostForm.Get("token") != fakeToken {
				http.Error(w, "bad poll", http.StatusBadRequest)
				return
			}
			if f.polls != nil {
				f.polls.Add(1)
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(f.pollStatus)
			_, _ = io.WriteString(w, strings.NewReplacer("{origin}", origin, "{plain}", plain).Replace(f.pollBody))
		case strings.HasSuffix(p, "/ocs/v2.php/cloud/user"):
			ocs(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return origin, plain, srv.Client()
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
		origin, _, hc := fakeFlow{login: fixed("http://cloud.example/login/v2/flow/x"), endpoint: sameOrigin("/poll")}.start(t)
		_, err := webdav.StartLogin(ctx, hc, origin)
		if !errors.Is(err, protocol.ErrStorageURLInsecure) {
			t.Fatalf("StartLogin = %v, want ErrStorageURLInsecure", err)
		}
		if strings.Contains(err.Error(), fakeToken) {
			t.Error("the error message holds the poll token")
		}
	})

	t.Run("InsecurePollAddress", func(t *testing.T) {
		origin, _, hc := fakeFlow{login: sameOrigin("/flow"), endpoint: fixed("http://cloud.example/poll")}.start(t)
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
		// ocsID is the user id the OCS API answers; "" is the login name.
		ocsID string
		// wantCred is the credential of a Poll that succeeds; {origin} and
		// {plain} in its URL stand for the addresses of the fake servers.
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
			body:     `{"server":"{plain}","loginName":"john doe","appPassword":"` + appPassword + `"}`,
			wantCred: webdav.Credentials{URL: "{plain}/remote.php/dav/files/john%20doe/", Username: "john doe", Password: appPassword},
		},
		{
			name:     "HTTPSServerInAFolder",
			status:   http.StatusOK,
			body:     `{"server":"{origin}/nextcloud/","loginName":"bob","appPassword":"` + appPassword + `"}`,
			wantCred: webdav.Credentials{URL: "{origin}/nextcloud/remote.php/dav/files/bob/", Username: "bob", Password: appPassword},
		},
		{
			// Follow-up review of story 8.1 (M2): the folder is named by
			// the user id the OCS API gives, not by the login name.
			name:     "LoginNameIsNotTheUserID",
			status:   http.StatusOK,
			body:     `{"server":"{origin}","loginName":"bob@example.org","appPassword":"` + appPassword + `"}`,
			ocsID:    "5f0c2a9e-ldap-bob",
			wantCred: webdav.Credentials{URL: "{origin}/remote.php/dav/files/5f0c2a9e-ldap-bob/", Username: "bob@example.org", Password: appPassword},
		},
		{
			name:    "InvalidUserID",
			status:  http.StatusOK,
			body:    `{"server":"{origin}","loginName":"bob","appPassword":"` + appPassword + `"}`,
			ocsID:   "..",
			fails:   true,
			wantErr: nil,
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
			origin, plain, hc := fakeFlow{login: sameOrigin("/flow"), endpoint: sameOrigin("/poll"), pollStatus: tc.status, pollBody: tc.body, ocsID: tc.ocsID}.start(t)
			l, err := webdav.StartLogin(ctx, hc, origin)
			if err != nil {
				t.Fatalf("StartLogin = %v", err)
			}
			if l.URL != origin+"/flow" {
				t.Errorf("login address = %q, want the one answered", l.URL)
			}
			cred, done, err := l.Poll(ctx, hc)
			if !tc.fails {
				want := tc.wantCred
				want.URL = strings.NewReplacer("{origin}", origin, "{plain}", plain).Replace(want.URL)
				if err != nil || !done || cred != want {
					t.Fatalf("Poll = {%q, %q, password equal: %v}, %v, %v; want {%q, %q}, done",
						cred.URL, cred.Username, cred.Password == want.Password, done, err, want.URL, want.Username)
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
