package web

import (
	"archive/zip"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/core/licence"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/blob"
	"github.com/roketag33/syncsave/internal/server/store"
)

// The web account space (story 7.3, ECR-06): the licence, the Devices, the
// pairing code, the licence key and the export of every Save, without a
// password nor an email address (INV-20). A browser enters it by a
// single-use access link issued to a linked Device, or by the key of an
// attached licence; it then holds a web session, a Device of type web
// outside the three seats (AD-14). The pages hold no script and load
// nothing from another origin. The session token travels in an HttpOnly,
// SameSite=Strict cookie only, never in an address; every form carries an
// anti-forgery token. The account space stays open whatever the licence
// (INV-15).

// AccountStore is the part of the database the account space uses.
type AccountStore interface {
	OpenAccountLink(ctx context.Context, link, session [32]byte) (store.WebSession, error)
	WebSession(ctx context.Context, session [32]byte) (store.WebSession, error)
	WebSessionByKey(ctx context.Context, key string, session [32]byte) (store.WebSession, error)
	CloseWebSession(ctx context.Context, deviceID string) error
	RedeemLicenceKey(ctx context.Context, playerID, key string) (store.KeyResult, error)
	Entitlement(ctx context.Context, playerID, deviceID string) (store.Entitlement, error)
	Devices(ctx context.Context, playerID string) ([]store.DeviceDetails, error)
	RenameDevice(ctx context.Context, playerID, deviceID, name string) (store.DeviceDetails, error)
	RemoveDevice(ctx context.Context, playerID, deviceID, currentDeviceID string) (store.DeviceDetails, error)
	ApprovePairing(ctx context.Context, codeSHA256 []byte, approver store.Device, minLeft time.Duration) (store.PairingInfo, error)
	Saves(ctx context.Context, playerID string) ([]protocol.SaveInfo, error)
	Blob(ctx context.Context, playerID, versionID string) (store.BlobRecord, error)
}

// Account configures the web account space. Options.Account nil: the
// account space does not exist.
type Account struct {
	Store AccountStore
	// Blobs stores the archives of the Versions; nil (synchronisation not
	// configured): the export answers 503.
	Blobs blob.Store
	// KeyAttempts counts the unknown licence keys per client address,
	// shared with /v1 (E07-REQ-75); nil: the account space keeps its own.
	KeyAttempts *AttemptLimiter
	// PairAttempts counts the wrong pairing codes typed in the account
	// space; nil: the account space keeps its own.
	PairAttempts *AttemptLimiter
	// MaxVersionBytes caps a Version read by the export; 0 means 512 MiB,
	// the default of /v1.
	MaxVersionBytes int64

	// Storage is the Storage panel (story 8.4); nil: no panel.
	Storage *AccountStorage

	// exportSem replaces the bound of the exports at once, for tests.
	exportSem chan struct{}
}

const (
	sessionCookie = "ss_session"
	csrfCookie    = "ss_csrf"
	csrfField     = "csrf"
	// csrfLabel is the message of the HMAC that derives the anti-forgery
	// token of a session from its token.
	csrfLabel = "syncsave-csrf-v1"
	// PairingMinLeft is the validity a pairing code must have left to be
	// approved in the account space: the value of /v1 (api.MinApprovalLeft).
	PairingMinLeft = 12 * time.Second
	// maxConcurrentExports bounds the exports streamed at once.
	maxConcurrentExports = 2
	// exportTimeout bounds the writing of one export.
	exportTimeout = 30 * time.Minute
	// defaultExportMaxVersion is the cap of a Version without
	// Account.MaxVersionBytes.
	defaultExportMaxVersion = 512 << 20
	// exportMissingName is the text file of the export that lists the
	// Saves kept in the storage of the player.
	exportMissingName = "export-missing.txt"
)

// accountDone are the notices shown after a successful form, by the value
// of the done parameter; no other value is shown.
var accountDone = map[string]string{
	"key_attached":      "account.done_key_attached",
	"key_already":       "account.done_key_already",
	"paired":            "account.done_paired",
	"renamed":           "account.done_renamed",
	"removed":           "account.done_removed",
	"storage_connected": "account.done_storage_connected",
}

var errAccountForbidden = &errorPage{TitleKey: "account.forbidden_title", BodyKey: "account.forbidden_body"}

// accountPage is the state of the account page.
type accountPage struct {
	// CSRF is the anti-forgery token of every form of the page.
	CSRF string
	// Session: the dashboard of an open session; otherwise the entry.
	Session bool
	// Confirm is the access link token of the confirmation page.
	Confirm string
	// Gone: the access link is unknown, used or expired.
	Gone bool
	// ErrorKey is the message of a refused form, or empty.
	ErrorKey string
	// DoneKey is the notice of a successful form, or empty.
	DoneKey string

	LicenceKey    string
	TrialLine     string
	HostingLine   string
	ExportBlocked bool
	Devices       []accountDevice

	// Storage is the Storage panel, or nil (story 8.4).
	Storage *storagePanel
	// StorageErrorKey is the cause of a refused storage form and
	// StorageNoticeKey a notice of the Login Flow, or empty; storageForm is
	// what a refused storage form typed, never its password.
	StorageErrorKey  string
	StorageNoticeKey string
	storageForm      *storageForm

	// OAuthReturn is the page that leads from Google to the step of the
	// session, or nil (story 8.2).
	OAuthReturn *oauthReturn
}

// accountDevice is a Device as the account page lists it.
type accountDevice struct {
	ID       string
	Name     string
	TypeKey  string
	Removed  bool
	LastSeen string
}

type accountServer struct {
	st        AccountStore
	blobs     blob.Store
	keys      *AttemptLimiter
	pairs     *AttemptLimiter
	maxSize   int64
	exportSem chan struct{}
	// storage is the Storage panel; nil without one.
	storage *accountStorage
}

func newAccountServer(a *Account) *accountServer {
	as := &accountServer{st: a.Store, blobs: a.Blobs, keys: a.KeyAttempts, pairs: a.PairAttempts,
		maxSize: a.MaxVersionBytes, exportSem: a.exportSem, storage: newAccountStorage(a.Storage)}
	if as.exportSem == nil {
		as.exportSem = make(chan struct{}, maxConcurrentExports)
	}
	if as.keys == nil {
		as.keys = NewAttemptLimiter(MaxWrongAttemptsPerHour, nil)
	}
	if as.pairs == nil {
		as.pairs = NewAttemptLimiter(MaxWrongAttemptsPerHour, nil)
	}
	if as.maxSize <= 0 {
		as.maxSize = defaultExportMaxVersion
	}
	return as
}

func (s *server) registerAccount(mux *http.ServeMux) {
	if s.account == nil {
		return
	}
	mux.HandleFunc("GET /account", s.handleAccountRoot)
	mux.HandleFunc("GET /account/open", s.handleAccountRoot)
	// The consoles and the Steam Deck show this address, as text and as a QR
	// code, for the player to type a pairing code.
	mux.HandleFunc("GET /pair", s.handleAccountRoot)
	mux.HandleFunc("GET /{lang}/account", s.handleAccount)
	mux.HandleFunc("GET /{lang}/account/open", s.handleAccountOpenPage)
	mux.HandleFunc("POST /{lang}/account/open", s.handleAccountOpen)
	mux.HandleFunc("POST /{lang}/account/login", s.handleAccountLogin)
	mux.HandleFunc("POST /{lang}/account/key", s.withSession(s.handleAccountKey))
	mux.HandleFunc("POST /{lang}/account/pair", s.withSession(s.handleAccountPair))
	mux.HandleFunc("POST /{lang}/account/devices/{id}/rename", s.withSession(s.handleAccountRename))
	mux.HandleFunc("POST /{lang}/account/devices/{id}/remove", s.withSession(s.handleAccountRemove))
	mux.HandleFunc("POST /{lang}/account/export", s.withSession(s.handleAccountExport))
	mux.HandleFunc("POST /{lang}/account/logout", s.withSession(s.handleAccountLogout))
	s.registerStorage(mux)
}

// accountHeaders are the headers of every answer of the account space: no
// cache, no Referer.
func accountHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
}

// handleAccountRoot redirects /account and /account/open to the account
// space in the language the browser prefers, keeping the query; /pair leads
// to /account, where a pairing code is typed.
func (s *server) handleAccountRoot(w http.ResponseWriter, r *http.Request) {
	lang := negotiateLanguage(r.Header.Get("Accept-Language"))
	accountHeaders(w)
	w.Header().Add("Vary", "Accept-Language")
	path := r.URL.Path
	if path == "/pair" {
		path = "/account"
	}
	w.Header().Set("Location", withQuery("/"+lang+path, r.URL.RawQuery))
	w.WriteHeader(http.StatusFound)
}

// accountLang checks the language of the path; an unknown one answers 404.
func (s *server) accountLang(w http.ResponseWriter, r *http.Request) (string, bool) {
	lang := r.PathValue("lang")
	if !i18n.Supported(lang) {
		accountHeaders(w)
		s.renderError(w, r, http.StatusNotFound, errNotFound)
		return "", false
	}
	return lang, true
}

// session is an open web session of a request, with its token.
type session struct {
	store.WebSession
	token string
}

// readSession returns the open web session of the cookie of r. A cookie of
// an unknown, closed or expired session is cleared.
func (s *server) readSession(w http.ResponseWriter, r *http.Request) (*session, error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return nil, nil
	}
	if !wellFormedSession(c.Value) {
		s.clearCookie(w, sessionCookie)
		return nil, nil
	}
	ws, err := s.account.st.WebSession(r.Context(), HashToken(c.Value))
	if errors.Is(err, store.ErrUnknownToken) {
		s.clearCookie(w, sessionCookie)
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &session{WebSession: ws, token: c.Value}, nil
}

func (s *server) setCookie(w http.ResponseWriter, name, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   s.secureCookie,
		SameSite: http.SameSiteStrictMode,
	})
}

func (s *server) clearCookie(w http.ResponseWriter, name string) { s.setCookie(w, name, "", -1) }

// openSession sets the cookie of a new session and sends the browser to
// the account space (303).
func (s *server) openSession(w http.ResponseWriter, lang, token string) {
	s.setCookie(w, sessionCookie, token, int(store.WebSessionTTL/time.Second))
	s.clearCookie(w, csrfCookie)
	accountHeaders(w)
	w.Header().Set("Location", "/"+lang+"/account")
	w.WriteHeader(http.StatusSeeOther)
}

// sessionCSRF is the anti-forgery token of a session: an HMAC of a fixed
// label keyed by its token.
func sessionCSRF(token string) string {
	m := hmac.New(sha256.New, []byte(token))
	m.Write([]byte(csrfLabel))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// entryCSRF returns the anti-forgery token of a browser without a session,
// from its cookie, setting a new one when it is missing.
func (s *server) entryCSRF(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie(csrfCookie); err == nil && len(c.Value) == randomTokenLength {
		return c.Value
	}
	var b [32]byte
	_, _ = rand.Read(b[:]) // crypto/rand.Read never fails.
	v := base64.RawURLEncoding.EncodeToString(b[:])
	s.setCookie(w, csrfCookie, v, int(store.WebSessionTTL/time.Second))
	return v
}

// validCSRF compares the field of the form with want, in constant time.
func validCSRF(r *http.Request, want string) bool {
	got := r.PostForm.Get(csrfField)
	return want != "" && got != "" && hmac.Equal([]byte(got), []byte(want))
}

// entryFormOK parses a form of a browser without a session and checks its
// anti-forgery token against the cookie; it answers 400 or 403 itself.
func (s *server) entryFormOK(w http.ResponseWriter, r *http.Request) bool {
	accountHeaders(w)
	if err := r.ParseForm(); err != nil {
		s.formError(w, r, err)
		return false
	}
	c, err := r.Cookie(csrfCookie)
	if err != nil || !validCSRF(r, c.Value) {
		s.renderError(w, r, http.StatusForbidden, errAccountForbidden)
		return false
	}
	return true
}

// withSession runs h for a POST of an open session whose anti-forgery
// token is valid (E07-REQ-76). Without a session the browser goes back to
// the entry (303); a missing or wrong token answers 403 and changes
// nothing.
func (s *server) withSession(h func(http.ResponseWriter, *http.Request, string, *session)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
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
		if !validCSRF(r, sessionCSRF(sess.token)) {
			s.renderError(w, r, http.StatusForbidden, errAccountForbidden)
			return
		}
		h(w, r, lang, sess)
	}
}

// done sends the browser back to the account space with a notice.
func done(w http.ResponseWriter, lang, action string) {
	w.Header().Set("Location", "/"+lang+"/account?done="+action)
	w.WriteHeader(http.StatusSeeOther)
}

// handleAccount renders the account space: the dashboard of an open
// session, else the entry. An expired session is closed and its cookie
// cleared (E07-REQ-64).
func (s *server) handleAccount(w http.ResponseWriter, r *http.Request) {
	lang, ok := s.accountLang(w, r)
	if !ok {
		return
	}
	accountHeaders(w)
	sess, err := s.readSession(w, r)
	if err != nil {
		s.logError(r, "read web session", err)
		s.renderError(w, r, http.StatusInternalServerError, errGeneric)
		return
	}
	if sess == nil {
		s.renderAccount(w, r, lang, http.StatusOK, &accountPage{CSRF: s.entryCSRF(w, r)})
		return
	}
	page := &accountPage{DoneKey: accountDone[r.URL.Query().Get("done")]}
	s.renderDashboard(w, r, lang, http.StatusOK, sess, page)
}

// handleAccountOpenPage renders the confirmation of an access link: the
// GET consumes nothing, so that the preview of a messaging app does not
// burn the link. A malformed link answers 410.
func (s *server) handleAccountOpenPage(w http.ResponseWriter, r *http.Request) {
	lang, ok := s.accountLang(w, r)
	if !ok {
		return
	}
	accountHeaders(w)
	t := r.URL.Query().Get("t")
	if !WellFormedAccountLink(t) {
		s.renderAccount(w, r, lang, http.StatusGone, &accountPage{Gone: true})
		return
	}
	s.renderAccount(w, r, lang, http.StatusOK, &accountPage{CSRF: s.entryCSRF(w, r), Confirm: t})
}

// handleAccountOpen consumes the access link and opens a web session on
// the account of its issuing Device (E07-REQ-62). A link unknown, used,
// expired or whose Device was removed answers 410 and opens nothing.
func (s *server) handleAccountOpen(w http.ResponseWriter, r *http.Request) {
	lang, ok := s.accountLang(w, r)
	if !ok || !s.entryFormOK(w, r) {
		return
	}
	t := r.PostForm.Get("t")
	if !WellFormedAccountLink(t) {
		s.renderAccount(w, r, lang, http.StatusGone, &accountPage{Gone: true})
		return
	}
	token, digest := newSessionToken()
	_, err := s.account.st.OpenAccountLink(r.Context(), HashToken(t), digest)
	if errors.Is(err, store.ErrAccountLinkInvalid) {
		s.renderAccount(w, r, lang, http.StatusGone, &accountPage{Gone: true})
		return
	}
	if err != nil {
		s.logError(r, "open access link", err)
		s.renderError(w, r, http.StatusInternalServerError, errGeneric)
		return
	}
	s.openSession(w, lang, token)
}

// admitKey admits a licence key from the client of r: a blocked address is
// refused with 429 before anything is read (E07-REQ-75).
func (s *server) admitKey(w http.ResponseWriter, r *http.Request) (func(bool), time.Duration, bool) {
	key := clientKey(clientIP(r, s.trustedProxies))
	if ok, retry := s.account.keys.Admit(key); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds(retry)))
		return nil, retry, false
	}
	return func(wrong bool) { s.account.keys.Done(key, wrong) }, 0, true
}

// handleAccountLogin opens a web session by the key of an attached licence
// (E07-REQ-63), even refunded (INV-15). An unknown key answers 404 with
// licence.key_invalid and counts as a wrong key; a key attached to no
// account answers 422 and sends the player to a Device.
func (s *server) handleAccountLogin(w http.ResponseWriter, r *http.Request) {
	lang, ok := s.accountLang(w, r)
	if !ok || !s.entryFormOK(w, r) {
		return
	}
	entry := &accountPage{CSRF: r.PostForm.Get(csrfField)}
	settle, _, ok := s.admitKey(w, r)
	if !ok {
		entry.ErrorKey = "account.key_limit"
		s.renderAccount(w, r, lang, http.StatusTooManyRequests, entry)
		return
	}
	wrong := false
	defer func() { settle(wrong) }()
	token, digest := newSessionToken()
	_, err := s.account.st.WebSessionByKey(r.Context(), r.PostForm.Get("licence_key"), digest)
	switch {
	case errors.Is(err, store.ErrLicenceKeyUnknown):
		wrong = true
		entry.ErrorKey = "licence.key_invalid"
		s.renderAccount(w, r, lang, http.StatusNotFound, entry)
		return
	case errors.Is(err, store.ErrLicenceKeyNotAttached):
		entry.ErrorKey = "account.key_not_attached"
		s.renderAccount(w, r, lang, http.StatusUnprocessableEntity, entry)
		return
	case err != nil:
		s.logError(r, "open web session by key", err)
		s.renderError(w, r, http.StatusInternalServerError, errGeneric)
		return
	}
	s.openSession(w, lang, token)
}

// handleAccountKey attaches a licence key to the account of the session
// (E07-REQ-71, E07-REQ-72).
func (s *server) handleAccountKey(w http.ResponseWriter, r *http.Request, lang string, sess *session) {
	settle, _, ok := s.admitKey(w, r)
	if !ok {
		s.renderDashboard(w, r, lang, http.StatusTooManyRequests, sess, &accountPage{ErrorKey: "account.key_limit"})
		return
	}
	wrong := false
	defer func() { settle(wrong) }()
	res, err := s.account.st.RedeemLicenceKey(r.Context(), sess.Device.PlayerID, r.PostForm.Get("licence_key"))
	switch {
	case errors.Is(err, store.ErrLicenceKeyUnknown):
		wrong = true
		s.renderDashboard(w, r, lang, http.StatusNotFound, sess, &accountPage{ErrorKey: "licence.key_invalid"})
		return
	case errors.Is(err, store.ErrLicenceKeyOtherAccount):
		s.renderDashboard(w, r, lang, http.StatusConflict, sess, &accountPage{ErrorKey: "account.key_other_account"})
		return
	case err != nil:
		s.logError(r, "redeem licence key", err)
		s.renderError(w, r, http.StatusInternalServerError, errGeneric)
		return
	}
	if res.Outcome == protocol.KeyAlreadyAttached {
		done(w, lang, "key_already")
		return
	}
	done(w, lang, "key_attached")
}

// handleAccountPair approves, for the account of the session, the pairing
// code a joining Device shows (E07-REQ-67). A wrong, used or expired code
// counts as a wrong code: 10 an hour per address at most.
func (s *server) handleAccountPair(w http.ResponseWriter, r *http.Request, lang string, sess *session) {
	key := clientKey(clientIP(r, s.trustedProxies))
	if ok, retry := s.account.pairs.Admit(key); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds(retry)))
		s.renderDashboard(w, r, lang, http.StatusTooManyRequests, sess, &accountPage{ErrorKey: "account.pair_limit"})
		return
	}
	wrong := false
	defer func() { s.account.pairs.Done(key, wrong) }()
	refuse := func(status int, msg string) {
		wrong = true
		s.renderDashboard(w, r, lang, status, sess, &accountPage{ErrorKey: msg})
	}
	code, ok := protocol.NormalizePairingCode(r.PostForm.Get("pairing_code"))
	if !ok {
		refuse(http.StatusNotFound, "account.pair_invalid")
		return
	}
	digest := sha256.Sum256([]byte(code))
	_, err := s.account.st.ApprovePairing(r.Context(), digest[:], sess.Device, PairingMinLeft)
	switch {
	case errors.Is(err, store.ErrPairingNotFound):
		refuse(http.StatusNotFound, "account.pair_invalid")
		return
	case errors.Is(err, store.ErrPairingUsed):
		refuse(http.StatusConflict, "account.pair_used")
		return
	case errors.Is(err, store.ErrPairingExpired):
		refuse(http.StatusGone, "account.pair_expired")
		return
	case err != nil:
		s.logError(r, "approve pairing", err)
		s.renderError(w, r, http.StatusInternalServerError, errGeneric)
		return
	}
	done(w, lang, "paired")
}

// handleAccountRename renames a Device of the account (E07-REQ-66).
func (s *server) handleAccountRename(w http.ResponseWriter, r *http.Request, lang string, sess *session) {
	name, ok := protocol.CleanDeviceName(r.PostForm.Get("name"))
	if !ok {
		s.renderDashboard(w, r, lang, http.StatusBadRequest, sess, &accountPage{ErrorKey: "account.rename_invalid"})
		return
	}
	_, err := s.account.st.RenameDevice(r.Context(), sess.Device.PlayerID, r.PathValue("id"), name)
	if errors.Is(err, store.ErrDeviceNotFound) {
		s.renderError(w, r, http.StatusNotFound, errNotFound)
		return
	}
	if err != nil {
		s.logError(r, "rename device", err)
		s.renderError(w, r, http.StatusInternalServerError, errGeneric)
		return
	}
	done(w, lang, "renamed")
}

// handleAccountRemove removes a Device of the account: its token is
// refused from now on, its Saves and Versions stay (E07-REQ-66).
func (s *server) handleAccountRemove(w http.ResponseWriter, r *http.Request, lang string, sess *session) {
	_, err := s.account.st.RemoveDevice(r.Context(), sess.Device.PlayerID, r.PathValue("id"), sess.Device.ID)
	if errors.Is(err, store.ErrDeviceNotFound) || errors.Is(err, store.ErrCurrentDevice) {
		s.renderError(w, r, http.StatusNotFound, errNotFound)
		return
	}
	if err != nil {
		s.logError(r, "remove device", err)
		s.renderError(w, r, http.StatusInternalServerError, errGeneric)
		return
	}
	done(w, lang, "removed")
}

// handleAccountLogout closes the session and clears its cookie.
func (s *server) handleAccountLogout(w http.ResponseWriter, r *http.Request, lang string, sess *session) {
	if err := s.account.st.CloseWebSession(r.Context(), sess.Device.ID); err != nil {
		s.logError(r, "close web session", err)
		s.renderError(w, r, http.StatusInternalServerError, errGeneric)
		return
	}
	// A Nextcloud Login Flow of the session, and the app password it may
	// keep, end with it (follow-up review of story 8.4).
	if as := s.account.storage; as != nil {
		as.forgetLogin(sess.Device.ID)
	}
	s.clearCookie(w, sessionCookie)
	w.Header().Set("Location", "/"+lang+"/account")
	w.WriteHeader(http.StatusSeeOther)
}

// exportFolder is the folder of a Save in the export:
// <system>/<format_family>/<title_id>[--<slot>]; false when the key cannot
// name a folder.
func exportFolder(key protocol.SaveKey) (string, bool) {
	if key.Validate() != nil {
		return "", false
	}
	name := key.TitleID
	if key.Slot != "" {
		name += "--" + key.Slot
	}
	for _, seg := range []string{key.System, key.FormatFamily, name} {
		if seg == "" || seg == "." || seg == ".." || strings.ContainsAny(seg, `/\`) {
			return "", false
		}
	}
	return key.System + "/" + key.FormatFamily + "/" + name, true
}

// handleAccountExport streams a zip of the Head of every Save of the
// account (E07-REQ-68), whatever the licence (INV-15). A Head kept in the
// storage of the player is listed in export-missing.txt: it is exported
// from a Device. Every archive is checked against its Version id on the
// way; an error in the middle of the stream cuts the answer.
func (s *server) handleAccountExport(w http.ResponseWriter, r *http.Request, lang string, sess *session) {
	if s.account.blobs == nil {
		s.renderDashboard(w, r, lang, http.StatusServiceUnavailable, sess, &accountPage{ErrorKey: "account.export_unavailable"})
		return
	}
	select {
	case s.account.exportSem <- struct{}{}:
		defer func() { <-s.account.exportSem }()
	default:
		s.renderDashboard(w, r, lang, http.StatusServiceUnavailable, sess, &accountPage{ErrorKey: "account.export_busy"})
		return
	}
	player := sess.Device.PlayerID
	saves, err := s.account.st.Saves(r.Context(), player)
	if err != nil {
		s.logError(r, "export: list saves", err)
		s.renderError(w, r, http.StatusInternalServerError, errGeneric)
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Now().Add(exportTimeout)) // not supported by every writer (tests)
	h := w.Header()
	h.Set("Content-Type", "application/zip")
	h.Set("Content-Disposition", `attachment; filename="syncsave-export.zip"`)
	w.WriteHeader(http.StatusOK)
	zw := zip.NewWriter(w)
	var missing []string
	for _, si := range saves {
		if si.Head == nil {
			continue
		}
		folder, ok := exportFolder(si.Key)
		if !ok {
			continue
		}
		rec, err := s.account.st.Blob(r.Context(), player, *si.Head)
		if errors.Is(err, store.ErrBlobMissing) || (err == nil && rec.Location == protocol.BlobLocationPlayer) {
			missing = append(missing, folder)
			continue
		}
		if err == nil {
			err = s.exportHead(r.Context(), zw, player, *si.Head, folder)
		}
		if err != nil {
			s.abortExport(r, err)
		}
	}
	if len(missing) > 0 {
		f, err := zw.Create(exportMissingName)
		if err == nil {
			_, err = io.WriteString(f, s.cat.T(lang, "account.export_missing_intro")+"\n\n"+strings.Join(missing, "\n")+"\n")
		}
		if err != nil {
			s.abortExport(r, err)
		}
	}
	if err := zw.Close(); err != nil {
		s.abortExport(r, err)
	}
}

// exportHead copies the files of the Version id into zw under folder,
// checked against the id.
func (s *server) exportHead(ctx context.Context, zw *zip.Writer, player, id, folder string) error {
	key, err := version.BlobKey(player, id)
	if err != nil {
		return err
	}
	body, err := s.account.blobs.Get(ctx, key)
	if err != nil {
		return err
	}
	defer body.Close()
	_, err = version.Walk(body, id, s.account.maxSize, func(f version.File) (io.WriteCloser, error) {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: path.Join(folder, f.Path), Method: zip.Deflate})
		if err != nil {
			return nil, err
		}
		return nopCloser{w}, nil
	})
	return err
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }

// abortExport logs the failure of an export, without a path, and cuts the
// answer: the browser sees a failed download, never a partial archive
// presented as whole.
func (s *server) abortExport(r *http.Request, err error) {
	s.log.LogAttrs(r.Context(), slog.LevelError, "export failed",
		slog.String("request_id", RequestID(r.Context())),
		slog.String("error_kind", fmt.Sprintf("%T", err)),
	)
	panic(http.ErrAbortHandler)
}

// renderAccount renders the account page.
func (s *server) renderAccount(w http.ResponseWriter, r *http.Request, lang string, status int, page *accountPage) {
	accountHeaders(w)
	v := s.newView(lang, "/account", "")
	v.Account = page
	s.render(w, r, status, pageAccount, v)
}

// renderDashboard renders the dashboard of the session with the licence
// and the Devices, read now.
func (s *server) renderDashboard(w http.ResponseWriter, r *http.Request, lang string, status int, sess *session, page *accountPage) {
	ctx := r.Context()
	player := sess.Device.PlayerID
	ent, err := s.account.st.Entitlement(ctx, player, sess.Device.ID)
	if err != nil {
		s.logError(r, "read licence", err)
		s.renderError(w, r, http.StatusInternalServerError, errGeneric)
		return
	}
	devices, err := s.account.st.Devices(ctx, player)
	if err != nil {
		s.logError(r, "list devices", err)
		s.renderError(w, r, http.StatusInternalServerError, errGeneric)
		return
	}
	panel, err := s.storagePanelOf(r, sess, page)
	if err != nil {
		s.logError(r, "read storage connection", err)
		s.renderError(w, r, http.StatusInternalServerError, errGeneric)
		return
	}
	page.Storage = panel
	page.Session = true
	page.CSRF = sessionCSRF(sess.token)
	page.LicenceKey = "account.licence_" + ent.State
	if ent.State == protocol.LicenceTrial && !ent.TrialEndsAt.IsZero() {
		days := licence.TrialDaysLeft(ent.TrialEndsAt, ent.Now)
		if days == 1 {
			page.TrialLine = s.cat.T(lang, "account.trial_day_left")
		} else {
			page.TrialLine = s.cat.T(lang, "account.trial_days_left", "days", strconv.Itoa(days))
		}
	}
	if ent.HostingEndsAt != nil {
		date := s.formatDate(lang, *ent.HostingEndsAt)
		if ent.HostingEndsAt.After(ent.Now) {
			page.HostingLine = s.cat.T(lang, "account.hosting_until", "date", date)
		} else {
			page.HostingLine = s.cat.T(lang, "account.hosting_ended", "date", date)
		}
	}
	page.Devices = make([]accountDevice, 0, len(devices))
	for _, d := range devices {
		item := accountDevice{ID: d.ID, Name: d.Name, TypeKey: "account.type_" + d.Type, Removed: d.RemovedAt != nil}
		if d.LastSeenAt != nil {
			item.LastSeen = s.formatDate(lang, *d.LastSeenAt)
		}
		page.Devices = append(page.Devices, item)
		if panel != nil && !item.Removed {
			panel.Devices = append(panel.Devices, d.Name)
		}
	}
	s.renderAccount(w, r, lang, status, page)
}

// formatDate writes a date of the Service, in UTC, in the language: day,
// month name and year.
func (s *server) formatDate(lang string, t time.Time) string {
	t = t.UTC()
	return s.cat.T(lang, "account.date",
		"day", strconv.Itoa(t.Day()),
		"month", s.cat.T(lang, "account.month_"+strconv.Itoa(int(t.Month()))),
		"year", strconv.Itoa(t.Year()))
}
