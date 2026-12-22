package web

import (
	"context"
	"crypto/hmac"
	"errors"
	"log/slog"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/client/blobtargets"
	"github.com/roketag33/syncsave/internal/client/blobtargets/gdrive"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/credentials"
	"github.com/roketag33/syncsave/internal/server/storageoauth"
	"github.com/roketag33/syncsave/internal/server/store"
)

// Google Drive in the Storage panel (story 8.2, AD-13): the player approves
// SyncSave at Google, the Service keeps the refresh token sealed.
//
// The session cookie is SameSite=Strict, so the browser does not send it
// when Google sends the player back. The return address therefore decides
// nothing: it renders a page whose form leads, within the same site, to the
// step tied to the session. That step alone trades the code, and only for
// the session that asked for it: the state serves once, at most
// storageLoginTTL after its issue (E08-REQ-48). An approval obtained from
// someone else by a link thus never reaches the account of the sender.
//
// The code, the state, the verifier and the tokens never go to a log
// (E08-REQ-63).

// googleFlow is a connection to Google Drive waiting for the approval of
// the player, in memory only.
type googleFlow struct {
	state    string
	verifier string
	started  time.Time
	confirm  bool
	lang     string
}

// oauthReturn is what Google gave to the return address, carried by the
// form of the page.
type oauthReturn struct {
	State  string
	Code   string
	Denied bool
	Failed bool
}

// Bounds of the values Google gives back.
const (
	oauthStateLength  = 43
	maxOAuthCodeBytes = 4096
)

// Keys of the messages of a refused connection to Google Drive.
const (
	googleInvalidKey     = "account.storage_google_invalid"
	googleExpiredKey     = "account.storage_google_expired"
	googleDeniedKey      = "account.storage_google_denied"
	googleFailedKey      = "account.storage_google_failed"
	googleScopeKey       = "account.storage_google_scope"
	googleNoRefreshKey   = "account.storage_google_no_refresh"
	googleUnavailableKey = "account.storage_google_unavailable"
	googleOtherKey       = "account.storage_google_other_account"
)

func (s *server) registerStorageGoogle(mux *http.ServeMux) {
	mux.HandleFunc("GET "+storageoauth.GoogleCallbackPath, s.handleGoogleReturn)
	mux.HandleFunc("POST /{lang}/account/storage/google", s.withSession(s.handleGoogleStart))
	mux.HandleFunc("POST /{lang}/account/storage/google/cancel", s.withSession(s.handleStorageCancel))
	mux.HandleFunc("POST /{lang}/account/storage/google/finish", s.handleGoogleFinish)
}

// startGoogle keeps a new flow for the session, replacing its former one;
// false when there is no room. It is forgotten storageLoginTTL later even
// when nobody comes back.
func (as *accountStorage) startGoogle(id string, f *googleFlow) bool {
	as.mu.Lock()
	defer as.mu.Unlock()
	as.purgeGoogleLocked()
	if _, ok := as.flows[id]; !ok && len(as.flows) >= maxStorageLogins {
		return false
	}
	as.flows[id] = f
	as.afterFunc(storageLoginTTL, func() {
		as.mu.Lock()
		defer as.mu.Unlock()
		if as.flows[id] == f {
			delete(as.flows, id)
		}
	})
	return true
}

func (as *accountStorage) purgeGoogleLocked() {
	now := as.now()
	for id, f := range as.flows {
		if now.Sub(f.started) >= storageLoginTTL {
			delete(as.flows, id)
		}
	}
}

// takeGoogle removes and returns the flow of the session when state is its
// own; nil otherwise, the flow of the session then staying: a state serves
// once, for one session.
func (as *accountStorage) takeGoogle(id, state string) *googleFlow {
	as.mu.Lock()
	defer as.mu.Unlock()
	f := as.flows[id]
	if f == nil || !hmac.Equal([]byte(f.state), []byte(state)) {
		return nil
	}
	delete(as.flows, id)
	return f
}

// googleURL is the consent page of the flow of the session, "" when none
// waits.
func (as *accountStorage) googleURL(id string) string {
	as.mu.Lock()
	defer as.mu.Unlock()
	f := as.flows[id]
	if as.google == nil || f == nil || as.now().Sub(f.started) >= storageLoginTTL {
		return ""
	}
	return as.google.AuthURL(f.state, f.verifier)
}

// googleLang is the language in which the flow of state started, "" when
// unknown. It tells nothing else of the flow.
func (as *accountStorage) googleLang(state string) string {
	as.mu.Lock()
	defer as.mu.Unlock()
	for _, f := range as.flows {
		if hmac.Equal([]byte(f.state), []byte(state)) {
			return f.lang
		}
	}
	return ""
}

// googleReady returns the Storage panel when Google Drive can be connected
// here: an OAuth application, a store and a sealing key (E08-REQ-47).
func (s *server) googleReady() *accountStorage {
	as := s.storageReady()
	if as == nil || as.google == nil {
		return nil
	}
	return as
}

// refuseGoogle renders the dashboard with the cause of a refused connection.
func (s *server) refuseGoogle(w http.ResponseWriter, r *http.Request, lang string, sess *session, key string, status int) {
	s.refuseStorage(w, r, lang, sess, storageCause{key, status}, storageForm{})
}

// googleChange decides whether another storage than the one kept may be
// connected: it returns the refusal, or "" when the player may go on
// (E08-REQ-41, E08-REQ-59). account is the identity of the Google account,
// "" while it is not known yet.
func (as *accountStorage) googleChange(ctx context.Context, player, account string, confirm bool) (string, error) {
	kept, err := as.st.StorageConnection(ctx, player)
	if errors.Is(err, store.ErrStorageNotConnected) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if kept.Kind == protocol.StorageKindGoogleDrive && (account == "" || kept.Username == account) {
		return "", nil
	}
	archives, err := as.st.StorageArchivesKept(ctx, player)
	switch {
	case err != nil:
		return "", err
	case archives:
		return googleOtherKey, nil
	case !confirm:
		return "account.storage_confirm_required", nil
	}
	return "", nil
}

// handleGoogleStart starts a connection to Google Drive with a fresh state
// and PKCE verifier (E08-REQ-49); the dashboard then shows the link to
// Google: a link, since form-action 'self' stops a form from leading there.
func (s *server) handleGoogleStart(w http.ResponseWriter, r *http.Request, lang string, sess *session) {
	as := s.googleReady()
	if as == nil {
		s.refuseGoogle(w, r, lang, sess, "account.storage_unavailable_here", http.StatusServiceUnavailable)
		return
	}
	if !s.ownAccount(w, r, lang, sess, storageForm{}) {
		return
	}
	confirm := r.PostForm.Get("confirm_other") != ""
	refusal, err := as.googleChange(r.Context(), sess.Device.PlayerID, "", confirm)
	if err != nil {
		s.logError(r, "read storage connection", err)
		s.renderError(w, r, http.StatusInternalServerError, errGeneric)
		return
	}
	if refusal != "" {
		s.refuseGoogle(w, r, lang, sess, refusal, http.StatusConflict)
		return
	}
	if !as.startGoogle(sess.Device.ID, &googleFlow{state: storageoauth.RandomToken(), verifier: storageoauth.RandomToken(),
		started: as.now(), confirm: confirm, lang: lang}) {
		s.refuseGoogle(w, r, lang, sess, googleUnavailableKey, http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Location", "/"+lang+"/account")
	w.WriteHeader(http.StatusSeeOther)
}

// handleGoogleReturn is the return address given to Google. The browser
// sends no session cookie here: the page only carries what Google gave to
// the step of the session, by a form of the same site. It checks nothing
// but the form of the values, and records nothing.
func (s *server) handleGoogleReturn(w http.ResponseWriter, r *http.Request) {
	accountHeaders(w)
	as := s.googleReady()
	if as == nil {
		s.renderError(w, r, http.StatusNotFound, errNotFound)
		return
	}
	q := r.URL.Query()
	back := &oauthReturn{State: q.Get("state"), Code: q.Get("code")}
	if q.Has("error") {
		back.Code = ""
		back.Denied = q.Get("error") == "access_denied"
		back.Failed = !back.Denied
	}
	lang := as.googleLang(back.State)
	if !i18n.Supported(lang) {
		lang = negotiateLanguage(r.Header.Get("Accept-Language"))
	}
	if len(back.State) != oauthStateLength || len(back.Code) > maxOAuthCodeBytes || (back.Code == "" && !back.Denied && !back.Failed) {
		s.renderError(w, r, http.StatusBadRequest, errBadRequest)
		return
	}
	s.renderAccount(w, r, lang, http.StatusOK, &accountPage{OAuthReturn: back})
}

// handleGoogleFinish ends the connection for the session that started it.
// The state of the form stands for the anti-forgery token: it is known to
// this session only. Any refusal records nothing.
func (s *server) handleGoogleFinish(w http.ResponseWriter, r *http.Request) {
	lang, ok := s.accountLang(w, r)
	if !ok {
		return
	}
	accountHeaders(w)
	if err := r.ParseForm(); err != nil {
		s.formError(w, r, err)
		return
	}
	sess, err := s.readSession(w, r)
	if err != nil {
		s.logError(r, "read web session", err)
		s.renderError(w, r, http.StatusInternalServerError, errGeneric)
		return
	}
	if sess == nil {
		w.Header().Set("Location", "/"+lang+"/account")
		w.WriteHeader(http.StatusSeeOther)
		return
	}
	refuse := func(key string, status int) { s.refuseGoogle(w, r, lang, sess, key, status) }
	as := s.googleReady()
	if as == nil {
		refuse("account.storage_unavailable_here", http.StatusServiceUnavailable)
		return
	}
	flow := as.takeGoogle(sess.Device.ID, r.PostForm.Get("state"))
	if flow == nil {
		refuse(googleInvalidKey, http.StatusConflict)
		return
	}
	if as.now().Sub(flow.started) >= storageLoginTTL {
		refuse(googleExpiredKey, http.StatusGone)
		return
	}
	switch r.PostForm.Get("error") {
	case "":
	case "access_denied":
		refuse(googleDeniedKey, http.StatusUnprocessableEntity)
		return
	default:
		refuse(googleFailedKey, http.StatusUnprocessableEntity)
		return
	}
	code := r.PostForm.Get("code")
	if code == "" || len(code) > maxOAuthCodeBytes {
		refuse(googleInvalidKey, http.StatusConflict)
		return
	}
	settle, ok := s.admitStorage(w, r, as)
	if !ok {
		refuse("account.storage_limit", http.StatusTooManyRequests)
		return
	}
	failed := false
	defer func() { settle(failed) }()
	extendWriteDeadline(w)
	ctx, cancel := context.WithTimeout(r.Context(), storageTestTimeout)
	defer cancel()
	grant, err := as.google.Exchange(ctx, code, flow.verifier)
	if err != nil {
		failed = true
		s.refuseGrant(w, r, lang, sess, err)
		return
	}
	conn, key, err := s.testGoogle(ctx, as, sess.Device.PlayerID, grant, flow.confirm)
	if err != nil {
		failed = true
		code := blobtargets.Code(err)
		s.log.LogAttrs(r.Context(), slog.LevelInfo, "storage test failed",
			slog.String("request_id", RequestID(r.Context())),
			slog.String("code", code),
		)
		refuse(googleCause(code), http.StatusUnprocessableEntity)
		return
	}
	if key != "" {
		refuse(key, http.StatusConflict)
		return
	}
	if conn, err = sealGoogle(as, conn, grant.RefreshToken); err == nil {
		_, err = as.st.PutStorageConnection(r.Context(), conn)
	}
	switch {
	case errors.Is(err, store.ErrStorageChangeUnsupported):
		refuse(googleOtherKey, http.StatusConflict)
		return
	case err != nil:
		s.logError(r, "put storage connection", err) // no error here holds the token
		s.renderError(w, r, http.StatusInternalServerError, errGeneric)
		return
	}
	done(w, lang, "storage_connected")
}

// googleCause is the message of a failed test of Google Drive.
func googleCause(code string) string {
	switch code {
	case blobtargets.CodeRefused:
		return "account.storage_write_refused"
	case blobtargets.CodeAuthFailed:
		return "failure.storage"
	}
	return googleUnavailableKey
}

// refuseGrant tells the player why Google gave no usable grant (E08-REQ-50).
// A wrong configuration of the Service is logged for its operator; the
// error of the OAuth client holds no secret.
func (s *server) refuseGrant(w http.ResponseWriter, r *http.Request, lang string, sess *session, err error) {
	switch {
	case errors.Is(err, storageoauth.ErrScope):
		s.refuseGoogle(w, r, lang, sess, googleScopeKey, http.StatusUnprocessableEntity)
	case errors.Is(err, storageoauth.ErrNoRefreshToken):
		s.refuseGoogle(w, r, lang, sess, googleNoRefreshKey, http.StatusUnprocessableEntity)
	case errors.Is(err, storageoauth.ErrInvalidGrant):
		s.refuseGoogle(w, r, lang, sess, googleInvalidKey, http.StatusConflict)
	default:
		if errors.Is(err, storageoauth.ErrClient) {
			s.logError(r, "google refuses the oauth client", err)
		} else {
			s.log.LogAttrs(r.Context(), slog.LevelWarn, "google gives no token",
				slog.String("request_id", RequestID(r.Context())), slog.String("error", err.Error()))
		}
		s.refuseGoogle(w, r, lang, sess, googleUnavailableKey, http.StatusServiceUnavailable)
	}
}

// testGoogle reads the account of the grant, applies the rules of another
// storage, and of a storage that serves another account (E08-REQ-71), before
// anything is written there, then writes, reads back
// and deletes a test file (E08-REQ-51, E08-REQ-59). It returns the
// connection to keep, or the message of a refusal.
func (s *server) testGoogle(ctx context.Context, as *accountStorage, player string, grant storageoauth.Grant, confirm bool) (store.StorageConnection, string, error) {
	var none store.StorageConnection
	drive, err := as.google.Drive(gdrive.StaticToken(grant.Token))
	if err != nil {
		return none, "", err
	}
	account, err := drive.Account(ctx)
	if err != nil {
		return none, "", err
	}
	if !credentials.ValidStorageUsername(account.ID) {
		return none, "", errors.New("web: google gives an unusable account id")
	}
	refusal, err := as.googleChange(ctx, player, account.ID, confirm)
	if err != nil || refusal != "" {
		return none, refusal, err
	}
	switch err := drive.CheckAccount(ctx, player); {
	case errors.Is(err, blobtargets.ErrOtherAccount):
		return none, storageUsedKey, nil
	case err != nil:
		return none, "", err
	}
	if err := drive.Test(ctx, player); err != nil {
		return none, "", err
	}
	label := account.Email
	if utf8.RuneCountInString(label) > 320 {
		label = "" // for display only
	}
	return store.StorageConnection{PlayerID: player, Kind: protocol.StorageKindGoogleDrive, URL: protocol.GoogleDriveStorageURL,
		Username: account.ID, AccountLabel: label}, "", nil
}

// sealGoogle seals the refresh token for the Player, the kind and the
// account of conn.
func sealGoogle(as *accountStorage, conn store.StorageConnection, refreshToken string) (store.StorageConnection, error) {
	plain := []byte(refreshToken)
	defer clear(plain)
	sealed, err := as.sealer.Seal(plain, credentials.OAuthStorageAAD(conn.PlayerID, conn.Kind, conn.Username))
	conn.PasswordSealed = sealed
	return conn, err
}
