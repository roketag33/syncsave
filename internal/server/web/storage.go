package web

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/roketag33/syncsave/internal/client/blobtargets"
	"github.com/roketag33/syncsave/internal/client/blobtargets/webdav"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/credentials"
	"github.com/roketag33/syncsave/internal/server/storageoauth"
	"github.com/roketag33/syncsave/internal/server/store"
)

// The Storage panel of the web account space (story 8.4, ECR-06): the state
// of the storage of the Player (connected, in error, not connected), its
// address and its user name, never its password; a form to connect a
// generic WebDAV, and the Nextcloud Login Flow v2 led by the Service. The
// Service tests the storage with the guarded client of story 8.3 (no
// internal address, no redirect followed) before it seals and keeps the
// credential as /v1 does (story 8.1). The password typed, or given by the
// Login Flow, is kept only in memory until it is sealed: never in a log, an
// address, a page or an error (INV-20).

// AccountStorageStore is the part of the database the Storage panel uses.
type AccountStorageStore interface {
	StorageConnection(ctx context.Context, playerID string) (store.StorageConnection, error)
	PutStorageConnection(ctx context.Context, c store.StorageConnection) (store.StorageConnection, error)
	StorageArchivesKept(ctx context.Context, playerID string) (bool, error)
}

// AccountStorage configures the Storage panel of the account space.
// Account.Storage nil: the panel is not shown and its forms answer 503.
type AccountStorage struct {
	// Store keeps the storage of the Players; nil: the forms answer 503.
	Store AccountStorageStore
	// Sealer seals the application passwords; nil (no key configured): the
	// panel shows the state, its forms answer 503.
	Sealer *credentials.Sealer
	// HTTPClient reaches the storage and the Nextcloud server; nil means
	// webdav.NewGuardedHTTPClient with no option: no loopback, private,
	// link-local nor CGNAT address, no redirect followed (E08-REQ-31).
	HTTPClient *http.Client
	// Attempts counts the failed connection tests per client address; nil:
	// the panel keeps its own, MaxWrongAttemptsPerHour on Now.
	Attempts *AttemptLimiter
	// Google is the OAuth client of the Service at Google (story 8.2); nil:
	// Google Drive is not shown (E08-REQ-47).
	Google *storageoauth.Google
	// Now is the clock of the Login Flow; nil means time.Now.
	Now func() time.Time

	// built, when not nil, receives the panel built from this
	// configuration: a probe for the tests.
	built func(*accountStorage)
}

const (
	// storageTestTimeout bounds a connection test, or one step of the
	// Login Flow.
	storageTestTimeout = 60 * time.Second
	// storageLoginTTL is how long a Login Flow started in the account space
	// waits for its approval.
	storageLoginTTL = 20 * time.Minute
	// maxStorageLogins bounds the Login Flows waiting at once.
	maxStorageLogins = 1000
)

// Values of storagePanel.State.
const (
	storageConnected    = "connected"
	storageInError      = "error"
	storageDisconnected = "disconnected"
)

// accountStorage is the Storage panel of an account server.
type accountStorage struct {
	st       AccountStorageStore
	sealer   *credentials.Sealer
	hc       *http.Client
	attempts *AttemptLimiter
	now      func() time.Time
	google   *storageoauth.Google

	mu sync.Mutex
	// flows are the connections to Google Drive waiting for their approval,
	// by the id of the web session that started them (storage_google.go).
	flows map[string]*googleFlow
	// logins are the Login Flows waiting for their approval, by the id of
	// the web session that started them; in memory only, never past
	// storageLoginTTL (follow-up review of story 8.4).
	logins map[string]*storageLogin
	// seq numbers the Login Flows started, so that the timer of one never
	// drops the next Login of the same session.
	seq uint64
	// afterFunc runs f after d: time.AfterFunc, replaced by the tests.
	afterFunc func(d time.Duration, f func())
}

// storageLogin is a Login Flow waiting for the approval of the player.
type storageLogin struct {
	login   *webdav.Login
	started time.Time
	confirm bool
	// seq is the number of this Login Flow (accountStorage.seq).
	seq uint64
	// cred is the credential of an approved Login whose connection was
	// refused for a reason worth retrying; nil until then.
	cred *webdav.Credentials
}

func newAccountStorage(a *AccountStorage) *accountStorage {
	if a == nil {
		return nil
	}
	as := &accountStorage{st: a.Store, sealer: a.Sealer, hc: a.HTTPClient, attempts: a.Attempts, now: a.Now,
		google: a.Google, flows: map[string]*googleFlow{}, logins: map[string]*storageLogin{}, afterFunc: func(d time.Duration, f func()) { time.AfterFunc(d, f) }}
	if as.now == nil {
		as.now = time.Now
	}
	if as.hc == nil {
		as.hc = webdav.NewGuardedHTTPClient(webdav.GuardOptions{})
	}
	if as.attempts == nil {
		as.attempts = NewAttemptLimiter(MaxWrongAttemptsPerHour, as.now)
	}
	if a.built != nil {
		a.built(as)
	}
	return as
}

// purgeLocked forgets the Login Flows older than storageLoginTTL, with the
// app password an approved one may keep: nothing of a Login outlives it
// (follow-up review of story 8.4). as.mu is held.
func (as *accountStorage) purgeLocked(now time.Time) {
	for k, v := range as.logins {
		if now.Sub(v.started) >= storageLoginTTL {
			v.cred = nil
			delete(as.logins, k)
		}
	}
}

// takeLogin removes the Login Flow of the session and returns it, or nil:
// two clicks on "Continue" never poll the same Login together. An expired
// Login of the session is still returned once, so that the player learns
// that it expired; those of the other sessions are purged.
func (as *accountStorage) takeLogin(id string) *storageLogin {
	as.mu.Lock()
	defer as.mu.Unlock()
	l := as.logins[id]
	delete(as.logins, id)
	as.purgeLocked(as.now())
	return l
}

// forgetLogin removes the Login Flow of the session and the credential it
// may keep, and its connection to Google Drive: on "Cancel", and when the
// session is closed.
func (as *accountStorage) forgetLogin(id string) {
	as.mu.Lock()
	defer as.mu.Unlock()
	delete(as.flows, id)
	if l := as.logins[id]; l != nil {
		l.cred = nil
		delete(as.logins, id)
	}
}

// startLogin keeps a new Login Flow for the session, replacing its former
// one, and arms a timer that forgets it storageLoginTTL later even when
// nobody asks for it again; false when there is no room.
func (as *accountStorage) startLogin(id string, l *storageLogin) bool {
	as.mu.Lock()
	as.seq++
	l.seq = as.seq
	as.mu.Unlock()
	if !as.putLogin(id, l) {
		return false
	}
	seq := l.seq
	as.afterFunc(storageLoginTTL, func() { as.dropLogin(id, seq) })
	return true
}

// dropLogin forgets the Login Flow numbered seq of the session if it still
// waits; a later Login of the same session is left alone.
func (as *accountStorage) dropLogin(id string, seq uint64) {
	as.mu.Lock()
	defer as.mu.Unlock()
	if l := as.logins[id]; l != nil && l.seq == seq {
		l.cred = nil
		delete(as.logins, id)
	}
}

// putLogin keeps the Login Flow of the session, replacing its former one.
// The expired Logins are purged first, and an expired l is not kept;
// false when there is no room left (maxStorageLogins).
func (as *accountStorage) putLogin(id string, l *storageLogin) bool {
	as.mu.Lock()
	defer as.mu.Unlock()
	now := as.now()
	as.purgeLocked(now)
	if now.Sub(l.started) >= storageLoginTTL {
		l.cred = nil
		return true
	}
	if _, ok := as.logins[id]; !ok && len(as.logins) >= maxStorageLogins {
		return false
	}
	as.logins[id] = l
	return true
}

// loginURL is the address of the Login Flow of the session, or "" when none
// waits or it expired.
func (as *accountStorage) loginURL(id string) string {
	as.mu.Lock()
	defer as.mu.Unlock()
	if l := as.logins[id]; l != nil && as.now().Sub(l.started) < storageLoginTTL {
		return l.login.URL
	}
	return ""
}

// Messages of story 8.6: a storage that already serves another account, and
// a form sent without the confirmation of the account.
const (
	storageUsedKey = "account.storage_used_by_other"
	ownAccountKey  = "account.storage_own_required"
)

// ownAccountField is the box "this account and these devices are mine" of
// the forms that connect a storage. A session opened by the access link of
// someone else is in their account (story 8.6): the page names its Devices,
// and nothing starts without the box.
const ownAccountField = "own_account"

// ownAccount reports whether the box of the form is ticked; it renders the
// refusal otherwise.
func (s *server) ownAccount(w http.ResponseWriter, r *http.Request, lang string, sess *session, form storageForm) bool {
	if r.PostForm.Get(ownAccountField) != "" {
		return true
	}
	s.refuseStorage(w, r, lang, sess, storageCause{ownAccountKey, http.StatusConflict}, form)
	return false
}

// storageCause is the message and the status of a refused storage form.
type storageCause struct {
	key    string
	status int
}

// storageCauses maps the codes of a failed connection test, or of a failed
// step of the Login Flow, to their message (INV-9).
var storageCauses = map[string]storageCause{
	webdav.CodeAuthFailed:           {"failure.storage", http.StatusUnprocessableEntity},
	webdav.CodeUnavailable:          {"account.storage_unreachable", http.StatusUnprocessableEntity},
	webdav.CodeRefused:              {"account.storage_write_refused", http.StatusUnprocessableEntity},
	webdav.CodeTestFailed:           {"account.storage_test_failed", http.StatusUnprocessableEntity},
	protocol.CodeStorageURLInsecure: {"account.storage_not_https", http.StatusUnprocessableEntity},
	protocol.CodeStorageURLInvalid:  {"account.storage_url_invalid", http.StatusUnprocessableEntity},
	blobtargets.CodeOtherAccount:    {storageUsedKey, http.StatusConflict},
	webdav.CodeAddressForbidden:     {"account.storage_address_forbidden", http.StatusUnprocessableEntity},
}

// causeOfCode is the cause of a code of the webdav package.
func causeOfCode(code string) storageCause {
	if c, ok := storageCauses[code]; ok {
		return c
	}
	return storageCauses[webdav.CodeTestFailed]
}

// causeOfCheck is the cause of an error of credentials.CheckStorageURL or
// credentials.CheckStorageCredential.
func causeOfCheck(err error) storageCause {
	switch {
	case errors.Is(err, credentials.ErrStorageNotHTTPS):
		return storageCauses[protocol.CodeStorageURLInsecure]
	case errors.Is(err, credentials.ErrStorageURLInvalid):
		return storageCauses[protocol.CodeStorageURLInvalid]
	default:
		return storageCause{"account.storage_fields_invalid", http.StatusBadRequest}
	}
}

// storageForm is what a refused storage form gives back to the page: the
// address and the user name typed, never the password.
type storageForm struct {
	URL      string
	Username string
	Server   string
}

// storagePanel is the Storage panel of the dashboard.
type storagePanel struct {
	// State is storageConnected, storageInError or storageDisconnected.
	State string
	// URL and Username describe the storage kept; empty when none is.
	URL      string
	Username string
	// FormURL, FormUsername and FormServer fill the forms: what a refused
	// form typed, otherwise the storage kept.
	FormURL      string
	FormUsername string
	FormServer   string
	// ErrorKey is the cause of a refused storage form; NoticeKey a notice
	// of the Login Flow.
	ErrorKey  string
	NoticeKey string
	// LoginURL is the address of a Login Flow waiting for the approval of
	// the player; never its poll token.
	LoginURL string
	// Google: the storage kept is a Google Drive, whose account AccountLabel
	// names; URL and Username are then empty.
	Google       bool
	AccountLabel string
	// GoogleOffered: Google Drive can be connected here (E08-REQ-47).
	GoogleOffered bool
	// GoogleURL is the consent page of a connection waiting for the approval
	// of the player.
	GoogleURL string
	// Devices are the names of the Devices of the account, those removed
	// left out: they get the storage connected here (story 8.6).
	Devices []string
}

// Connected reports whether a storage is kept, connected or in error: the
// forms then ask for the confirmation of another address.
func (p *storagePanel) Connected() bool { return p.State != storageDisconnected }

func (s *server) registerStorage(mux *http.ServeMux) {
	mux.HandleFunc("POST /{lang}/account/storage/webdav", s.withSession(s.handleStorageWebDAV))
	mux.HandleFunc("POST /{lang}/account/storage/nextcloud", s.withSession(s.handleStorageNextcloud))
	mux.HandleFunc("POST /{lang}/account/storage/nextcloud/continue", s.withSession(s.handleStorageContinue))
	mux.HandleFunc("POST /{lang}/account/storage/nextcloud/cancel", s.withSession(s.handleStorageCancel))
	s.registerStorageGoogle(mux)
}

// storageReady returns the Storage panel when it can keep a credential: a
// store and a sealing key.
func (s *server) storageReady() *accountStorage {
	as := s.account.storage
	if as == nil || as.st == nil || as.sealer == nil {
		return nil
	}
	return as
}

// refuseStorage renders the dashboard with the cause of a refused storage
// form and what it typed, never the password.
func (s *server) refuseStorage(w http.ResponseWriter, r *http.Request, lang string, sess *session, c storageCause, form storageForm) {
	s.renderDashboard(w, r, lang, c.status, sess, &accountPage{StorageErrorKey: c.key, storageForm: &form})
}

// admitStorage admits a connection test from the client of r: a blocked
// address is refused with 429 before any request leaves the Service. The
// returned function settles the attempt, failed or not.
func (s *server) admitStorage(w http.ResponseWriter, r *http.Request, as *accountStorage) (func(failed bool), bool) {
	key := clientKey(clientIP(r, s.trustedProxies))
	if ok, retry := as.attempts.Admit(key); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds(retry)))
		return nil, false
	}
	return func(failed bool) { as.attempts.Done(key, failed) }, true
}

// extendWriteDeadline lets the answer of a form wait for a connection test
// longer than the write timeout of the server.
func extendWriteDeadline(w http.ResponseWriter) {
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Now().Add(storageTestTimeout + 30*time.Second)) // not supported by every writer (tests)
}

// handleStorageWebDAV connects a generic WebDAV storage (E08-REQ-37).
func (s *server) handleStorageWebDAV(w http.ResponseWriter, r *http.Request, lang string, sess *session) {
	f := r.PostForm
	form := storageForm{URL: f.Get("url"), Username: f.Get("username")}
	if s.storageReady() != nil && !s.ownAccount(w, r, lang, sess, form) {
		return
	}
	s.connectStorage(w, r, lang, sess, f.Get("url"), f.Get("username"), f.Get("password"), f.Get("confirm_other") != "", form, nil)
}

// connectStorage tests the storage, then seals and keeps its credential
// (E08-REQ-37, E08-REQ-39 to E08-REQ-41). A storage that already serves
// another account is refused before anything is written there (E08-REQ-71). A refusal renders the dashboard
// with its cause, and records nothing. Another address or user name than
// the storage kept is refused while archives of the Player are kept in it
// (storage_change_unsupported), and needs the confirmation box otherwise.
// onRefuse, when not nil, is called with the message of a refusal just
// before the dashboard is rendered.
func (s *server) connectStorage(w http.ResponseWriter, r *http.Request, lang string, sess *session, rawURL, username, password string, confirm bool, form storageForm, onRefuse func(key string)) {
	refuse := func(c storageCause) {
		if onRefuse != nil {
			onRefuse(c.key)
		}
		s.refuseStorage(w, r, lang, sess, c, form)
	}
	as := s.storageReady()
	if as == nil {
		refuse(storageCause{"account.storage_unavailable_here", http.StatusServiceUnavailable})
		return
	}
	settle, ok := s.admitStorage(w, r, as)
	if !ok {
		refuse(storageCause{"account.storage_limit", http.StatusTooManyRequests})
		return
	}
	failed := false
	defer func() { settle(failed) }()
	storageURL, err := credentials.CheckStorageCredential(rawURL, username, password)
	if err != nil {
		refuse(causeOfCheck(err))
		return
	}
	player := sess.Device.PlayerID
	kept, err := as.st.StorageConnection(r.Context(), player)
	switch {
	case errors.Is(err, store.ErrStorageNotConnected):
	case err != nil:
		s.logError(r, "read storage connection", err)
		s.renderError(w, r, http.StatusInternalServerError, errGeneric)
		return
	case kept.URL != storageURL || kept.Username != username || kept.Kind != protocol.StorageKindWebDAV:
		archives, err := as.st.StorageArchivesKept(r.Context(), player)
		if err != nil {
			s.logError(r, "read storage archives", err)
			s.renderError(w, r, http.StatusInternalServerError, errGeneric)
			return
		}
		if archives {
			refuse(changeUnsupported(kept.Kind))
			return
		}
		if !confirm {
			refuse(storageCause{"account.storage_confirm_required", http.StatusConflict})
			return
		}
	}
	extendWriteDeadline(w)
	ctx, cancel := context.WithTimeout(r.Context(), storageTestTimeout)
	defer cancel()
	target, err := webdav.New(webdav.Config{URL: storageURL, Username: username, Password: password, HTTPClient: as.hc})
	if err == nil {
		// Before anything is written there.
		err = target.CheckAccount(ctx, player)
	}
	if err == nil {
		err = target.Test(ctx, player)
	}
	if err != nil {
		// The credential of a storage that serves another account is right.
		failed = !errors.Is(err, blobtargets.ErrOtherAccount)
		code := webdav.Code(err)
		// The code alone: the error of a transport may name the host.
		s.log.LogAttrs(r.Context(), slog.LevelInfo, "storage test failed",
			slog.String("request_id", RequestID(r.Context())),
			slog.String("code", code),
		)
		refuse(causeOfCode(code))
		return
	}
	plain := []byte(password)
	sealed, err := as.sealer.Seal(plain, credentials.StorageAAD(player, protocol.StorageKindWebDAV, storageURL, username))
	clear(plain)
	if err != nil {
		s.logError(r, "seal storage credential", err) // the error of Seal never holds the plaintext
		s.renderError(w, r, http.StatusInternalServerError, errGeneric)
		return
	}
	_, err = as.st.PutStorageConnection(r.Context(), store.StorageConnection{
		PlayerID: player, Kind: protocol.StorageKindWebDAV, URL: storageURL, Username: username, PasswordSealed: sealed,
	})
	if errors.Is(err, store.ErrStorageChangeUnsupported) {
		refuse(storageCause{"account.storage_change_unsupported", http.StatusConflict})
		return
	}
	if err != nil {
		s.logError(r, "put storage connection", err) // the store sees the sealed password only
		s.renderError(w, r, http.StatusInternalServerError, errGeneric)
		return
	}
	done(w, lang, "storage_connected")
}

// changeUnsupported is the refusal of another storage while archives are
// kept in the current one, whose kind is kept.
func changeUnsupported(kept string) storageCause {
	if kept == protocol.StorageKindGoogleDrive {
		return storageCause{googleOtherKey, http.StatusConflict}
	}
	return storageCause{"account.storage_change_unsupported", http.StatusConflict}
}

// handleStorageNextcloud starts a Nextcloud Login Flow v2 on the server the
// player gives (E08-REQ-38); the dashboard then shows its link. The flow
// waits in memory, for this web session, at most storageLoginTTL.
func (s *server) handleStorageNextcloud(w http.ResponseWriter, r *http.Request, lang string, sess *session) {
	form := storageForm{Server: r.PostForm.Get("server_url")}
	as := s.storageReady()
	if as == nil {
		s.refuseStorage(w, r, lang, sess, storageCause{"account.storage_unavailable_here", http.StatusServiceUnavailable}, form)
		return
	}
	if !s.ownAccount(w, r, lang, sess, form) {
		return
	}
	settle, ok := s.admitStorage(w, r, as)
	if !ok {
		s.refuseStorage(w, r, lang, sess, storageCause{"account.storage_limit", http.StatusTooManyRequests}, form)
		return
	}
	failed := false
	defer func() { settle(failed) }()
	server, err := credentials.CheckStorageURL(form.Server)
	if err != nil {
		s.refuseStorage(w, r, lang, sess, causeOfCheck(err), form)
		return
	}
	extendWriteDeadline(w)
	ctx, cancel := context.WithTimeout(r.Context(), storageTestTimeout)
	defer cancel()
	login, err := webdav.StartLogin(ctx, as.hc, server)
	if err != nil {
		failed = true
		code := webdav.Code(err)
		s.log.LogAttrs(r.Context(), slog.LevelInfo, "storage login failed",
			slog.String("request_id", RequestID(r.Context())),
			slog.String("code", code),
		)
		s.refuseStorage(w, r, lang, sess, causeOfCode(code), form)
		return
	}
	if !as.startLogin(sess.Device.ID, &storageLogin{login: login, started: as.now(), confirm: r.PostForm.Get("confirm_other") != ""}) {
		s.refuseStorage(w, r, lang, sess, storageCause{"account.storage_login_busy", http.StatusServiceUnavailable}, form)
		return
	}
	w.Header().Set("Location", "/"+lang+"/account")
	w.WriteHeader(http.StatusSeeOther)
}

// handleStorageContinue asks the Nextcloud server once whether the player
// approved SyncSave. Not yet: the Login waits again. Approved: its
// credential follows the common connection, with the confirmation given
// when the Login started. A Login older than storageLoginTTL answers 410.
func (s *server) handleStorageContinue(w http.ResponseWriter, r *http.Request, lang string, sess *session) {
	as := s.storageReady()
	if as == nil {
		s.refuseStorage(w, r, lang, sess, storageCause{"account.storage_unavailable_here", http.StatusServiceUnavailable}, storageForm{})
		return
	}
	id := sess.Device.ID
	l := as.takeLogin(id)
	if l == nil {
		s.refuseStorage(w, r, lang, sess, storageCause{"account.storage_login_none", http.StatusConflict}, storageForm{})
		return
	}
	if as.now().Sub(l.started) >= storageLoginTTL {
		l.cred = nil
		s.refuseStorage(w, r, lang, sess, storageCause{"account.storage_login_expired", http.StatusGone}, storageForm{})
		return
	}
	extendWriteDeadline(w)
	busy := storageCause{"account.storage_login_busy", http.StatusServiceUnavailable}
	if l.cred == nil {
		ctx, cancel := context.WithTimeout(r.Context(), storageTestTimeout)
		cred, approved, err := l.login.Poll(ctx, as.hc)
		cancel()
		switch {
		case err != nil:
			code := webdav.Code(err)
			// Worth trying again: the Login keeps what it received.
			if errors.Is(err, webdav.ErrUnavailable) && !as.putLogin(id, l) {
				s.refuseStorage(w, r, lang, sess, busy, storageForm{})
				return
			}
			s.log.LogAttrs(r.Context(), slog.LevelInfo, "storage login poll failed",
				slog.String("request_id", RequestID(r.Context())),
				slog.String("code", code),
			)
			s.refuseStorage(w, r, lang, sess, causeOfCode(code), storageForm{})
			return
		case !approved:
			if !as.putLogin(id, l) {
				s.refuseStorage(w, r, lang, sess, busy, storageForm{})
				return
			}
			s.renderDashboard(w, r, lang, http.StatusOK, sess, &accountPage{StorageNoticeKey: "account.storage_login_pending"})
			return
		}
		// Nextcloud gives the app password once: it is kept with the Login,
		// in memory only, until it is sealed or the Login ends.
		l.cred = &cred
	}
	// The box may be ticked at the start or on "Continue".
	confirm := l.confirm || r.PostForm.Get("confirm_other") != ""
	c := *l.cred
	s.connectStorage(w, r, lang, sess, c.URL, c.Username, c.Password, confirm,
		storageForm{URL: c.URL, Username: c.Username}, func(key string) {
			// A refusal worth retrying keeps the credential received, so
			// that the next "Continue" connects without polling again.
			if storageLoginRetry[key] && !as.putLogin(id, l) {
				s.log.LogAttrs(r.Context(), slog.LevelWarn, "storage login dropped: no room left",
					slog.String("request_id", RequestID(r.Context())))
			}
		})
}

// storageLoginRetry are the refusals after which an approved Login Flow
// keeps its credential: the limiter of failed tests, a missing
// confirmation and a storage out of reach for now.
var storageLoginRetry = map[string]bool{
	"account.storage_limit":            true,
	"account.storage_confirm_required": true,
	"account.storage_unreachable":      true,
}

// handleStorageCancel forgets the Login Flow of the session.
func (s *server) handleStorageCancel(w http.ResponseWriter, r *http.Request, lang string, sess *session) {
	if as := s.account.storage; as != nil {
		as.forgetLogin(sess.Device.ID)
	}
	w.Header().Set("Location", "/"+lang+"/account")
	w.WriteHeader(http.StatusSeeOther)
}

// storagePanelOf builds the Storage panel of the dashboard; nil when the
// account space has no Storage panel.
func (s *server) storagePanelOf(r *http.Request, sess *session, page *accountPage) (*storagePanel, error) {
	as := s.account.storage
	if as == nil || as.st == nil {
		return nil, nil
	}
	p := &storagePanel{State: storageDisconnected, ErrorKey: page.StorageErrorKey, NoticeKey: page.StorageNoticeKey,
		LoginURL: as.loginURL(sess.Device.ID), GoogleURL: as.googleURL(sess.Device.ID), GoogleOffered: s.googleReady() != nil}
	kept, err := as.st.StorageConnection(r.Context(), sess.Device.PlayerID)
	switch {
	case errors.Is(err, store.ErrStorageNotConnected):
	case err != nil:
		return nil, err
	default:
		p.State, p.URL, p.Username = storageConnected, kept.URL, kept.Username
		if kept.ErrorCode != "" {
			p.State = storageInError
		}
		if kept.Kind == protocol.StorageKindGoogleDrive {
			p.Google, p.AccountLabel = true, kept.AccountLabel
			p.URL, p.Username = "", ""
			break
		}
		p.FormURL, p.FormUsername = kept.URL, kept.Username
	}
	if f := page.storageForm; f != nil {
		if f.URL != "" || f.Username != "" {
			p.FormURL, p.FormUsername = f.URL, f.Username
		}
		p.FormServer = f.Server
	}
	return p, nil
}
