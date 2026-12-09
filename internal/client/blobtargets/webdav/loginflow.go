package webdav

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/roketag33/syncsave/internal/protocol"
)

// Nextcloud Login Flow v2 (E08-REQ-04): the player approves SyncSave in a
// browser and Nextcloud hands over an app password, never the password of
// the account. Every address the server sends back must pass
// protocol.ValidateStorageURL. The poll token and the app password appear
// in no error message, no URL and no log.

// maxLoginAnswer caps an answer of the Login Flow.
const maxLoginAnswer = 64 << 10

// Credentials is the WebDAV credential the Login Flow gives.
type Credentials struct {
	// URL is the WebDAV base folder of the account,
	// <server>/remote.php/dav/files/<escaped user id>/, checked by
	// protocol.ValidateStorageURL. The user id comes from the OCS API: it
	// differs from the login name for a login by e-mail, LDAP or SSO.
	URL string
	// Username is the login name of the account, the one HTTP Basic takes.
	Username string
	// Password is the app password.
	Password string
}

// Login is a started Login Flow, waiting for the approval of the player.
type Login struct {
	// URL is the address the player opens in a browser to approve SyncSave.
	URL string

	endpoint string // poll address
	token    string // poll token

	// got is the answer of an approved poll, kept in memory until the user
	// id of the account is read: Nextcloud gives it a single time.
	got *delivered
}

// delivered is what an approved poll gives.
type delivered struct {
	server, loginName, appPassword string
}

// ocsUserPath is the OCS endpoint that describes the account of the
// credential, relative to the server address.
const ocsUserPath = "ocs/v2.php/cloud/user?format=json"

// StartLogin starts a Login Flow v2 on the Nextcloud server at serverURL
// (https, or http towards a loopback address); hc nil means the default
// client. An address refused by protocol.ValidateStorageURL, given or
// answered, gives an error that wraps its sentinel.
func StartLogin(ctx context.Context, hc *http.Client, serverURL string) (*Login, error) {
	base, err := protocol.ValidateStorageURL(serverURL)
	if err != nil {
		return nil, fmt.Errorf("webdav login: server address: %w", err)
	}
	raw, status, err := postLogin(ctx, hc, "login", base+"index.php/login/v2", nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, loginStatusError("login", status)
	}
	var a struct {
		Poll struct {
			Token    string `json:"token"`
			Endpoint string `json:"endpoint"`
		} `json:"poll"`
		Login string `json:"login"`
	}
	// The error of json could quote a part of the answer: leave it out.
	if json.Unmarshal(raw, &a) != nil || a.Poll.Token == "" || a.Poll.Endpoint == "" || a.Login == "" {
		return nil, errors.New("webdav login: invalid answer")
	}
	if _, err := protocol.ValidateStorageURL(a.Login); err != nil {
		return nil, fmt.Errorf("webdav login: login address: %w", err)
	}
	if _, err := protocol.ValidateStorageURL(a.Poll.Endpoint); err != nil {
		return nil, fmt.Errorf("webdav login: poll address: %w", err)
	}
	return &Login{URL: a.Login, endpoint: a.Poll.Endpoint, token: a.Poll.Token}, nil
}

// Poll asks once whether the player approved SyncSave; hc nil means the
// default client. Until then it returns done false and no error. Once
// approved, it reads the user id of the account (OCS API) and returns the
// credential with done true. Nextcloud gives the app password a single
// time: when the user id cannot be read, the Login keeps it in memory and
// the next Poll only asks the OCS API again (an error that wraps
// ErrUnavailable is worth trying again).
func (l *Login) Poll(ctx context.Context, hc *http.Client) (cred Credentials, done bool, err error) {
	if l == nil || l.endpoint == "" || l.token == "" {
		return Credentials{}, false, errors.New("webdav login poll: no login started")
	}
	if l.got == nil {
		raw, status, err := postLogin(ctx, hc, "login poll", l.endpoint, url.Values{"token": {l.token}})
		if err != nil {
			return Credentials{}, false, err
		}
		switch status {
		case http.StatusOK:
		case http.StatusNotFound:
			return Credentials{}, false, nil
		default:
			return Credentials{}, false, loginStatusError("login poll", status)
		}
		var a struct {
			Server      string `json:"server"`
			LoginName   string `json:"loginName"`
			AppPassword string `json:"appPassword"`
		}
		if json.Unmarshal(raw, &a) != nil || a.LoginName == "" || a.AppPassword == "" {
			return Credentials{}, false, errors.New("webdav login poll: invalid answer")
		}
		server, err := protocol.ValidateStorageURL(a.Server)
		if err != nil {
			return Credentials{}, false, fmt.Errorf("webdav login poll: server address: %w", err)
		}
		l.got = &delivered{server: server, loginName: a.LoginName, appPassword: a.AppPassword}
	}
	g := l.got
	id, err := userID(ctx, hc, g.server, g.loginName, g.appPassword)
	if err != nil {
		if !errors.Is(err, ErrUnavailable) {
			// Nothing to try again: forget the app password.
			l.got = nil
		}
		return Credentials{}, false, err
	}
	l.got = nil
	dav, err := protocol.ValidateStorageURL(g.server + "remote.php/dav/files/" + url.PathEscape(id) + "/")
	if err != nil {
		return Credentials{}, false, fmt.Errorf("webdav login poll: storage address: %w", err)
	}
	return Credentials{URL: dav, Username: g.loginName, Password: g.appPassword}, true, nil
}

// userID reads the id of the account of a credential from the OCS API of
// the Nextcloud server at server: the name of its WebDAV folder
// (remote.php/dav/files/<id>/), which differs from the login name for a
// login by e-mail, LDAP or SSO. The answer is bounded to maxLoginAnswer.
func userID(ctx context.Context, hc *http.Client, server, loginName, appPassword string) (string, error) {
	const op = "login user"
	if hc == nil {
		hc = defaultHTTPClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server+ocsUserPath, http.NoBody)
	if err != nil {
		// The error of NewRequest holds the URL: leave it out.
		return "", fmt.Errorf("webdav %s: invalid request", op)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("OCS-APIRequest", "true")
	req.SetBasicAuth(loginName, appPassword)
	resp, err := hc.Do(req)
	if err != nil {
		return "", unavailable(op, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxDrainBytes))
		return "", loginStatusError(op, resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxLoginAnswer+1))
	if err != nil {
		return "", unavailable(op, err)
	}
	if len(raw) > maxLoginAnswer {
		return "", fmt.Errorf("webdav %s: answer larger than %d bytes", op, maxLoginAnswer)
	}
	var a struct {
		OCS struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		} `json:"ocs"`
	}
	// The error of json could quote a part of the answer: leave it out.
	if json.Unmarshal(raw, &a) != nil || !validUserID(a.OCS.Data.ID) {
		return "", errors.New("webdav login user: invalid answer")
	}
	return a.OCS.Data.ID, nil
}

// validUserID reports whether id can name a WebDAV folder: not empty, at
// most 256 bytes, not "." nor "..", without a control character.
func validUserID(id string) bool {
	if id == "" || len(id) > 256 || id == "." || id == ".." {
		return false
	}
	for _, r := range id {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// postLogin sends one POST of the Login Flow, with form as its body when
// not nil. It returns the body of a 200 answer, at most maxLoginAnswer
// bytes, and the status.
func postLogin(ctx context.Context, hc *http.Client, op, target string, form url.Values) ([]byte, int, error) {
	if hc == nil {
		hc = defaultHTTPClient
	}
	var body io.Reader = http.NoBody
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, body)
	if err != nil {
		// The error of NewRequest holds the URL: leave it out.
		return nil, 0, fmt.Errorf("webdav %s: invalid request", op)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, 0, unavailable(op, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxDrainBytes))
		return nil, resp.StatusCode, nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxLoginAnswer+1))
	if err != nil {
		return nil, 0, unavailable(op, err)
	}
	if len(raw) > maxLoginAnswer {
		return nil, 0, fmt.Errorf("webdav %s: answer larger than %d bytes", op, maxLoginAnswer)
	}
	return raw, resp.StatusCode, nil
}

// loginStatusError maps an unexpected status of the Login Flow: there a 403
// refuses this client for good (ErrUnauthorized), unlike a 403 on a write
// of the storage (ErrRefused, statusError); another 4xx is a server
// without Login Flow, or an answer this client does not understand (no
// sentinel: storage_test_failed); 401 and 5xx follow statusError.
func loginStatusError(op string, status int) error {
	switch {
	case status == http.StatusForbidden:
		return fmt.Errorf("webdav %s: storage answered %d: %w", op, status, ErrUnauthorized)
	case status == http.StatusUnauthorized, status >= 500:
		return statusError(op, status)
	default:
		return fmt.Errorf("webdav %s: storage answered %d", op, status)
	}
}
