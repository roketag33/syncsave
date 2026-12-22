package api_test

// Story 8.2 with the real store and a fake Google: the short access tokens
// given to the Devices, and the pruning of the archives kept in Google
// Drive. Nothing reaches Google.

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/blobtargets/gdrive"
	"github.com/roketag33/syncsave/internal/client/blobtargets/gdrive/gdrivetest"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/credentials"
	"github.com/roketag33/syncsave/internal/server/storageoauth"
	"github.com/roketag33/syncsave/internal/server/store"
)

func googleClient(t *testing.T, g *gdrivetest.Server) *storageoauth.Google {
	t.Helper()
	c, err := storageoauth.NewGoogle(storageoauth.GoogleConfig{
		ClientID: gdrivetest.ClientID, ClientSecret: gdrivetest.ClientSecret, PublicURL: "https://syncsave.example",
		HTTPClient: g.Client(), Sleep: func(ctx context.Context, _ time.Duration) error { return ctx.Err() },
		Endpoints: storageoauth.Endpoints{AuthURL: g.AuthURL(), TokenURL: g.TokenURL(),
			Drive: gdrive.Endpoints{APIURL: g.APIURL(), UploadURL: g.UploadURL()}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// connectGoogle keeps the Google Drive of the account signed in at g for
// the Player, as the account space does, and returns the refresh token.
func connectGoogle(t *testing.T, st *store.Store, sealer *credentials.Sealer, c *storageoauth.Google, g *gdrivetest.Server, player string) string {
	t.Helper()
	ctx := context.Background()
	verifier := storageoauth.RandomToken()
	back, err := url.Parse(g.Approve(t, c.AuthURL(storageoauth.RandomToken(), verifier), gdrivetest.Consent{}))
	if err != nil {
		t.Fatal(err)
	}
	grant, err := c.Exchange(ctx, back.Query().Get("code"), verifier)
	if err != nil {
		t.Fatal(err)
	}
	acc := g.Account()
	sealed, err := sealer.Seal([]byte(grant.RefreshToken), credentials.OAuthStorageAAD(player, protocol.StorageKindGoogleDrive, acc.ID))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.PutStorageConnection(ctx, store.StorageConnection{PlayerID: player, Kind: protocol.StorageKindGoogleDrive,
		URL: protocol.GoogleDriveStorageURL, Username: acc.ID, AccountLabel: acc.Email, PasswordSealed: sealed}); err != nil {
		t.Fatal(err)
	}
	return grant.RefreshToken
}

// E08-REQ-45, E08-REQ-52, E08-REQ-53, E08-REQ-63: a Device gets a short
// token and its validity, never the refresh token; a failing token server or
// a wrong configuration is a passing 503 that marks nothing; a withdrawn
// access marks the storage, which Google is no longer asked about, until a
// new connection.
func TestGoogleAccessTokens(t *testing.T) {
	g := gdrivetest.New(t)
	c := googleClient(t, g)
	sealer := testSealer(t)
	e, logs := newStorageEnv(t, 0, sealer, func(o *api.Options) { o.Google = c })
	refresh := connectGoogle(t, e.st, sealer, c, g, e.player)
	get := func() response { return e.send(http.MethodGet, "/v1/storage", e.token, nil) }

	r := get()
	cred := decode[protocol.StorageCredential](t, r, http.StatusOK)
	acc := g.Account()
	if cred.Kind != protocol.StorageKindGoogleDrive || cred.URL != protocol.GoogleDriveStorageURL || cred.Username != acc.ID || cred.AccountLabel != acc.Email ||
		cred.Password != "" || !strings.HasPrefix(cred.AccessToken, "ya29.") || cred.ExpiresInSeconds != gdrivetest.TokenSeconds {
		t.Errorf("credential of kind %s, %d seconds", cred.Kind, cred.ExpiresInSeconds)
	}
	bodies := []string{string(r.body)}

	mark := func() string {
		t.Helper()
		conn, err := e.st.StorageConnection(context.Background(), e.player)
		if err != nil {
			t.Fatal(err)
		}
		return conn.ErrorCode
	}
	for _, f := range []struct {
		status int
		code   string
	}{{http.StatusServiceUnavailable, ""}, {http.StatusTooManyRequests, ""}, {http.StatusUnauthorized, "invalid_client"}} {
		g.FailTokens(f.status, f.code)
		r := get()
		problem(t, r, http.StatusServiceUnavailable, protocol.CodeStorageUnavailable)
		bodies = append(bodies, string(r.body))
		if m := mark(); m != "" {
			t.Errorf("token server %d %s: storage marked %q", f.status, f.code, m)
		}
	}
	if !strings.Contains(logs.String(), "invalid_client") {
		t.Error("the wrong configuration is not in the log of the operator")
	}
	g.FailTokens(0, "")

	// A Device cannot mark the storage: the Service learns from Google.
	if r := e.send(http.MethodPost, "/v1/storage/refusal", e.token, protocol.StorageRefusalRequest{CredentialDigest: strings.Repeat("0", 64)}); r.status != http.StatusNoContent || mark() != "" {
		t.Errorf("refusal reported: %d, marked %q", r.status, mark())
	}

	g.Withdraw()
	problem(t, get(), http.StatusConflict, protocol.CodeStorageAuthFailed)
	if m := mark(); m != store.StorageErrorAuthFailed {
		t.Errorf("after the withdrawal: marked %q", m)
	}
	asked := g.Requests("POST /token")
	problem(t, get(), http.StatusConflict, protocol.CodeStorageAuthFailed)
	if n := g.Requests("POST /token"); n != asked {
		t.Error("Google is asked again about a withdrawn access")
	}
	second := connectGoogle(t, e.st, sealer, c, g, e.player)
	bodies = append(bodies, string(get().body))
	if mark() != "" {
		t.Error("the new connection keeps the error")
	}

	for _, b := range bodies {
		if strings.Contains(b, refresh) || strings.Contains(b, second) || strings.Contains(b, gdrivetest.ClientSecret) {
			t.Error("an answer holds a refresh token or the client secret")
		}
	}
	for _, s := range g.Secrets() {
		if strings.Contains(logs.String(), s) {
			t.Error("a log holds a secret of the OAuth path")
		}
	}
}

// E08-REQ-47: the kinds offered follow the configuration.
func TestStorageKinds(t *testing.T) {
	g := gdrivetest.New(t)
	c := googleClient(t, g)
	for _, tc := range []struct {
		name   string
		sealed bool
		google *storageoauth.Google
		want   []string
	}{
		{"webdav alone", true, nil, []string{"webdav"}},
		{"with google", true, c, []string{"webdav", "google_drive"}},
		{"google without a key", false, c, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sealer *credentials.Sealer
			if tc.sealed {
				sealer = testSealer(t)
			}
			e, _ := newStorageEnv(t, 0, sealer, func(o *api.Options) { o.Google = tc.google })
			got := decode[protocol.StorageKindsResponse](t, e.send(http.MethodGet, "/v1/storage/kinds", e.token, nil), http.StatusOK)
			if !slices.Equal(got.Kinds, tc.want) {
				t.Errorf("kinds = %v, want %v", got.Kinds, tc.want)
			}
		})
	}
}

// A Player whose archives are in Google Drive while the operator removed the
// OAuth application: a passing failure, nothing marked.
func TestGoogleNoLongerConfigured(t *testing.T) {
	g := gdrivetest.New(t)
	c := googleClient(t, g)
	sealer := testSealer(t)
	e, _ := newStorageEnv(t, 0, sealer)
	connectGoogle(t, e.st, sealer, c, g, e.player)
	problem(t, e.send(http.MethodGet, "/v1/storage", e.token, nil), http.StatusServiceUnavailable, protocol.CodeStorageUnavailable)
}

// E08-REQ-57, E08-REQ-27 to E08-REQ-30: 15 Versions of 31 days kept in
// Google Drive, one of them twice: the 10 latest and the Head stay, every
// double of a pruned one goes; a refusal is tried again at the next pass; a
// withdrawn access marks the storage in error.
func TestPruneGoogleDrive(t *testing.T) {
	ctx := context.Background()
	p := newPlayerPruneEnv(t)
	g := gdrivetest.New(t)
	c := googleClient(t, g)
	connectGoogle(t, p.st, p.ps.Sealer, c, g, p.player)
	p.ps.Google = c
	created := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	n := 0
	p.place = func(key string, data []byte) {
		n++
		created = created.Add(time.Minute)
		g.Place("placed-"+string(rune('a'+n)), key, data, created)
	}
	ids := p.chain("progress", 15, nil)
	g.Place("double", p.key(ids[0]), []byte("double"), created)
	g.Place("foreign", "syncsave/notes.txt", []byte("a file of the player"), created)
	p.age(time.Now().Add(-31*24*time.Hour), ids...)

	if err := api.Prune(ctx, p.st, p.blobs, nil); err != nil {
		t.Fatal(err)
	}
	if err := api.PrunePlayerStorage(ctx, p.ps, p.log); err != nil {
		t.Fatalf("first pass: %v", err)
	}
	if g.Requests("DELETE ") != 0 {
		t.Error("the first pass deleted an archive")
	}
	p.aDayLater()

	// Refused: nothing is forgotten.
	g.Fail(1, "DELETE /drive/v3/files/", http.StatusForbidden, "insufficientFilePermissions")
	if err := api.PrunePlayerStorage(ctx, p.ps, p.log); err == nil {
		t.Error("a refused deletion is not reported")
	}
	if conn, err := p.st.StorageConnection(ctx, p.player); err != nil || conn.ErrorCode != "" {
		t.Errorf("a refused deletion marked the storage: %q %v", conn.ErrorCode, err)
	}
	if err := api.PrunePlayerStorage(ctx, p.ps, p.log); err != nil {
		t.Fatalf("next pass: %v", err)
	}
	for i, id := range ids {
		want := 0
		if i >= 5 {
			want = 1
		}
		if got := len(g.Named(p.key(id))); got != want {
			t.Errorf("version %d: %d files, want %d", i, got, want)
		}
		if p.records(id) != want {
			t.Errorf("version %d: %d records, want %d", i, p.records(id), want)
		}
	}
	if len(g.Named("syncsave/notes.txt")) != 1 {
		t.Error("a file SyncSave does not know was deleted")
	}

	// Withdrawn: the next Versions wait, the storage is in error.
	head := ids[14]
	more := p.chain("later", 3, &head)
	p.age(time.Now().Add(-31*24*time.Hour), append(slices.Clone(ids[5:]), more...)...)
	if err := api.Prune(ctx, p.st, p.blobs, nil); err != nil {
		t.Fatal(err)
	}
	if err := api.PrunePlayerStorage(ctx, p.ps, p.log); err != nil {
		t.Fatal(err)
	}
	p.aDayLater()
	g.Withdraw()
	if err := api.PrunePlayerStorage(ctx, p.ps, p.log); err == nil {
		t.Error("a withdrawn access is not reported")
	}
	if conn, err := p.st.StorageConnection(ctx, p.player); err != nil || conn.ErrorCode != store.StorageErrorAuthFailed {
		t.Errorf("after the withdrawal: %q %v", conn.ErrorCode, err)
	}
	if len(g.Named(p.key(ids[5]))) != 1 || p.records(ids[5]) != 1 {
		t.Error("an archive was forgotten although it could not be deleted")
	}
	for _, s := range append(g.Secrets(), g.URL, g.Account().ID, g.Account().Email) {
		if strings.Contains(p.logs.String(), s) {
			t.Error("the log of the pruner holds a secret or an account")
		}
	}
}
