// Package storageoauth is the OAuth 2.0 client of the Service for the
// storages of the Players that need one (story 8.2, AD-13): Google Drive.
// The Service alone holds the client secret and the refresh tokens; the
// Devices only get short access tokens.
//
// No error of this package holds a token, an authorization code, the client
// secret nor an answer of the provider: only a sentinel and the OAuth error
// code, taken from a fixed list.
package storageoauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/roketag33/syncsave/internal/client/blobtargets"
	"github.com/roketag33/syncsave/internal/client/blobtargets/gdrive"
)

// Addresses of Google, constants of the Service; only the tests replace
// them (Endpoints).
const (
	GoogleAuthURL  = "https://accounts.google.com/o/oauth2/v2/auth"
	GoogleTokenURL = "https://oauth2.googleapis.com/token"
)

// GoogleDriveScope is the only scope asked for: the files the application
// made, and no other file of the player.
const GoogleDriveScope = "https://www.googleapis.com/auth/drive.file"

// GoogleCallbackPath is the path of the return address under the public
// address of the Service.
const GoogleCallbackPath = "/oauth/google/callback"

const (
	maxAnswerBytes = 64 << 10
	requestTimeout = 30 * time.Second
)

// Errors of the OAuth client.
var (
	// ErrInvalidGrant: the refresh token was withdrawn or expired (the
	// player must connect again), or the authorization code served already.
	ErrInvalidGrant = errors.New("storageoauth: the grant is no longer valid")
	// ErrClient: the provider refuses the client of the Service: its
	// configuration is wrong. No storage of a player is at fault.
	ErrClient = errors.New("storageoauth: the provider refuses the configuration of this Service")
	// ErrUnavailable: the token server does not answer, or answers a
	// passing error.
	ErrUnavailable = errors.New("storageoauth: the token server does not answer")
	// ErrScope: the player did not grant the scope asked for.
	ErrScope = errors.New("storageoauth: the scope was not granted")
	// ErrNoRefreshToken: the answer holds no refresh token.
	ErrNoRefreshToken = errors.New("storageoauth: no refresh token in the answer")
)

// Endpoints replaces the addresses of Google, for tests only.
type Endpoints struct {
	AuthURL  string
	TokenURL string
	Drive    gdrive.Endpoints
}

// GoogleConfig is the OAuth application of the publisher at Google.
type GoogleConfig struct {
	ClientID     string
	ClientSecret string
	// PublicURL is the public address of the Service, without a trailing
	// slash; the return address is PublicURL + GoogleCallbackPath.
	PublicURL string
	// HTTPClient reaches Google; nil means a client that follows no
	// redirect, with time limits.
	HTTPClient *http.Client
	Endpoints  Endpoints
	// Sleep waits between two tries of the Google Drive client; nil means
	// the real time.
	Sleep func(ctx context.Context, d time.Duration) error
}

// Google is the OAuth client of the Service at Google.
type Google struct {
	cfg GoogleConfig
	hc  *http.Client
}

// NewGoogle returns the client of cfg; every field of the application is
// required.
func NewGoogle(cfg GoogleConfig) (*Google, error) {
	if cfg.ClientID == "" || cfg.ClientSecret == "" || cfg.PublicURL == "" {
		return nil, errors.New("storageoauth: the client id, the client secret and the public address are required")
	}
	if cfg.Endpoints.AuthURL == "" {
		cfg.Endpoints.AuthURL = GoogleAuthURL
	}
	if cfg.Endpoints.TokenURL == "" {
		cfg.Endpoints.TokenURL = GoogleTokenURL
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	return &Google{cfg: cfg, hc: hc}, nil
}

// String and GoString never show the client secret.
func (g *Google) String() string   { return "storageoauth.Google" }
func (g *Google) GoString() string { return g.String() }

// RandomToken is a fresh unguessable value: a state, or a PKCE verifier (43
// characters of the unreserved set, RFC 7636).
func RandomToken() string {
	var b [32]byte
	_, _ = rand.Read(b[:]) // crypto/rand.Read never fails.
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func (g *Google) redirectURL() string {
	return strings.TrimRight(g.cfg.PublicURL, "/") + GoogleCallbackPath
}

// AuthURL is the consent page of Google for state, with the S256 challenge
// of verifier (E08-REQ-49). access_type=offline and prompt=consent make
// Google give a refresh token every time.
func (g *Google) AuthURL(state, verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"client_id":             {g.cfg.ClientID},
		"redirect_uri":          {g.redirectURL()},
		"response_type":         {"code"},
		"scope":                 {GoogleDriveScope},
		"access_type":           {"offline"},
		"prompt":                {"consent"},
		"state":                 {state},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
	}
	return g.cfg.Endpoints.AuthURL + "?" + q.Encode()
}

// Access is a short access token with its validity from the answer, a
// duration (INV-16).
type Access struct {
	Token            string
	ExpiresInSeconds int64
}

// Grant is what an approved consent gives.
type Grant struct {
	Access
	RefreshToken string
}

// String and GoString never show a token.
func (Access) String() string   { return "storageoauth.Access" }
func (Access) GoString() string { return "storageoauth.Access" }
func (Grant) String() string    { return "storageoauth.Grant" }
func (Grant) GoString() string  { return "storageoauth.Grant" }

// Exchange trades an authorization code for the tokens of the player. An
// answer without the scope or without a refresh token is refused
// (E08-REQ-50).
func (g *Google) Exchange(ctx context.Context, code, verifier string) (Grant, error) {
	ans, err := g.post(ctx, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"code_verifier": {verifier},
		"redirect_uri":  {g.redirectURL()},
	})
	if err != nil {
		return Grant{}, err
	}
	if !slices.Contains(strings.Fields(ans.Scope), GoogleDriveScope) {
		return Grant{}, ErrScope
	}
	if ans.RefreshToken == "" {
		return Grant{}, ErrNoRefreshToken
	}
	return Grant{Access: Access{Token: ans.AccessToken, ExpiresInSeconds: ans.ExpiresIn}, RefreshToken: ans.RefreshToken}, nil
}

// Refresh gives a new access token (E08-REQ-45): ErrInvalidGrant once the
// player withdrew the access, ErrUnavailable or ErrClient for a cause that
// is not theirs (E08-REQ-52, E08-REQ-53).
func (g *Google) Refresh(ctx context.Context, refreshToken string) (Access, error) {
	ans, err := g.post(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}})
	if err != nil {
		return Access{}, err
	}
	return Access{Token: ans.AccessToken, ExpiresInSeconds: ans.ExpiresIn}, nil
}

type tokenAnswer struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
	Error        string `json:"error"`
}

// post sends form to the token endpoint, the client credentials in the
// body.
func (g *Google) post(ctx context.Context, form url.Values) (tokenAnswer, error) {
	form.Set("client_id", g.cfg.ClientID)
	form.Set("client_secret", g.cfg.ClientSecret)
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.cfg.Endpoints.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return tokenAnswer{}, fmt.Errorf("%w: invalid request", ErrUnavailable)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := g.hc.Do(req)
	if err != nil {
		return tokenAnswer{}, ErrUnavailable
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerBytes))
	if err != nil {
		return tokenAnswer{}, ErrUnavailable
	}
	var ans tokenAnswer
	jerr := json.Unmarshal(raw, &ans)
	switch {
	case resp.StatusCode == http.StatusOK:
		if jerr != nil || ans.AccessToken == "" || ans.ExpiresIn <= 0 {
			return tokenAnswer{}, fmt.Errorf("%w: invalid answer", ErrUnavailable)
		}
		return ans, nil
	case resp.StatusCode == http.StatusTooManyRequests, resp.StatusCode == http.StatusRequestTimeout, resp.StatusCode >= 500:
		return tokenAnswer{}, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	case jerr == nil && ans.Error == "invalid_grant":
		return tokenAnswer{}, ErrInvalidGrant
	case jerr == nil && slices.Contains(clientErrors, ans.Error):
		return tokenAnswer{}, fmt.Errorf("%w: %s", ErrClient, ans.Error)
	}
	return tokenAnswer{}, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
}

// clientErrors are the OAuth errors that name the configuration of the
// Service, for its operator.
var clientErrors = []string{"invalid_client", "unauthorized_client", "redirect_uri_mismatch", "invalid_request",
	"unsupported_grant_type", "invalid_scope", "org_internal", "admin_policy_enforced"}

// Drive opens the Google Drive the tokens of source reach.
func (g *Google) Drive(source gdrive.TokenSource) (*gdrive.Store, error) {
	return gdrive.New(gdrive.Config{Token: source, HTTPClient: g.cfg.HTTPClient, Endpoints: g.cfg.Endpoints.Drive, Sleep: g.cfg.Sleep})
}

// Source gives access tokens from a refresh token, renewed when Google
// refuses one. A withdrawn access wraps blobtargets.ErrUnauthorized and
// ErrInvalidGrant; any other failure blobtargets.ErrUnavailable.
func (g *Google) Source(refreshToken string) gdrive.TokenSource {
	var mu sync.Mutex
	token := ""
	return func(ctx context.Context, refused string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		if token != "" && token != refused {
			return token, nil
		}
		a, err := g.Refresh(ctx, refreshToken)
		switch {
		case errors.Is(err, ErrInvalidGrant):
			return "", fmt.Errorf("%w: %w", blobtargets.ErrUnauthorized, err)
		case err != nil:
			return "", fmt.Errorf("%w: %w", blobtargets.ErrUnavailable, err)
		}
		token = a.Token
		return token, nil
	}
}
