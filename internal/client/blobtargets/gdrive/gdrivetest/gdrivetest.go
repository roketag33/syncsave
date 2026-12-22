// Package gdrivetest is a fake Google for tests: the OAuth 2.0 server
// (consent page, token endpoint with PKCE) and the part of the Google Drive
// API v3 SyncSave uses (about, files, resumable uploads), in memory, over
// httptest. The tests of package gdrive, of the Service, of the Daemon and
// the end-to-end tests run against it; nothing ever reaches Google.
//
// It behaves as Google where a client could go wrong: two files may have
// the same name, a search spans several pages, a file exists only once the
// last byte of its session arrived, and an authorization code serves once.
package gdrivetest

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Scope is the only scope SyncSave asks for.
const Scope = "https://www.googleapis.com/auth/drive.file"

// Client credentials the fake OAuth server knows.
const (
	ClientID     = "client-id-for-tests.apps.googleusercontent.com"
	ClientSecret = "client-secret-for-tests-3f9a"
)

// TokenSeconds is the validity the token endpoint announces.
const TokenSeconds = 3599

// Account is a Google account of the fake.
type Account struct {
	ID    string
	Email string
}

// File is a file of an account.
type File struct {
	ID      string
	Name    string
	MIME    string
	Parents []string
	Content []byte
	Created time.Time
	Trashed bool
	account string
}

type grant struct {
	account     Account
	challenge   string
	redirectURI string
	scope       string
	noRefresh   bool
}

type session struct {
	name    string
	parents []string
	account string
	data    []byte
}

// Server is a running fake.
type Server struct {
	// URL is the origin of the server, without a trailing slash.
	URL string

	srv *httptest.Server

	mu       sync.Mutex
	clock    time.Time
	account  Account
	codes    map[string]grant
	refresh  map[string]Account
	access   map[string]Account
	expired  map[string]bool
	files    map[string]*File
	sessions map[string]*session
	secrets  []string
	requests []string
	nextID   int

	tokenError    string
	tokenStatus   int
	failures      []failure
	corrupt       int
	cut           int
	pageSize      int
	incomplete    bool
	expireOnChunk int
	apiDown       bool
	lag           bool
	stale         bool
	ghosts        map[string]*File
}

type failure struct {
	match  string
	status int
	reason string
}

// New starts a fake with one account signed in; it is closed at the end of
// the test.
func New(t testing.TB) *Server {
	t.Helper()
	s := &Server{
		clock:    time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC),
		account:  Account{ID: "00112233445566778899", Email: "player@example.test"},
		codes:    map[string]grant{},
		refresh:  map[string]Account{},
		access:   map[string]Account{},
		expired:  map[string]bool{},
		files:    map[string]*File{},
		sessions: map[string]*session{},
		secrets:  []string{ClientSecret},
	}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	s.URL = s.srv.URL
	t.Cleanup(s.srv.Close)
	return s
}

// Client is an HTTP client for the fake, which follows no redirect.
func (s *Server) Client() *http.Client {
	c := *s.srv.Client()
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &c
}

// AuthURL, TokenURL, APIURL and UploadURL are the addresses to inject.
func (s *Server) AuthURL() string   { return s.URL + "/o/oauth2/v2/auth" }
func (s *Server) TokenURL() string  { return s.URL + "/token" }
func (s *Server) APIURL() string    { return s.URL + "/drive/v3" }
func (s *Server) UploadURL() string { return s.URL + "/upload/drive/v3" }

// SignIn makes a the account that approves from now on.
func (s *Server) SignIn(a Account) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.account = a
}

// Account is the account signed in.
func (s *Server) Account() Account {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.account
}

// Consent is how the player answers the consent page.
type Consent struct {
	// Deny refuses the access.
	Deny bool
	// Scope replaces the scope granted; "" grants the one asked.
	Scope string
	// NoRefreshToken leaves the refresh token out of the answer.
	NoRefreshToken bool
}

// Approve does what the browser of the player does on the consent page at
// authURL, checked as Google does, and returns the address Google sends the
// browser back to.
func (s *Server) Approve(t testing.TB, authURL string, c Consent) string {
	t.Helper()
	u, err := url.Parse(authURL)
	if err != nil || !strings.HasPrefix(authURL, s.AuthURL()+"?") {
		t.Fatalf("the consent page is not the one of the fake: %q", authURL)
	}
	q := u.Query()
	for k, want := range map[string]string{
		"client_id": ClientID, "response_type": "code", "scope": Scope,
		"access_type": "offline", "prompt": "consent", "code_challenge_method": "S256",
	} {
		if got := q.Get(k); got != want {
			t.Fatalf("consent page: %s = %q, want %q", k, got, want)
		}
	}
	if len(q.Get("code_challenge")) != 43 || q.Get("state") == "" || q.Get("redirect_uri") == "" {
		t.Fatalf("consent page without a challenge, a state or a return address: %v", slices.Sorted(maps.Keys(q)))
	}
	back := url.Values{"state": {q.Get("state")}}
	if c.Deny {
		back.Set("error", "access_denied")
		return q.Get("redirect_uri") + "?" + back.Encode()
	}
	scope := Scope
	if c.Scope != "" {
		scope = c.Scope
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	code := s.secret("4/code-")
	s.codes[code] = grant{account: s.account, challenge: q.Get("code_challenge"), redirectURI: q.Get("redirect_uri"), scope: scope, noRefresh: c.NoRefreshToken}
	back.Set("code", code)
	back.Set("scope", scope)
	return q.Get("redirect_uri") + "?" + back.Encode()
}

// secret makes a secret and records it. s.mu is held.
func (s *Server) secret(prefix string) string {
	b := make([]byte, 18)
	_, _ = rand.Read(b)
	v := prefix + hex.EncodeToString(b)
	s.secrets = append(s.secrets, v)
	return v
}

// Secrets are the client secret and every code and token the fake gave: no
// log, page nor error may hold one of them.
func (s *Server) Secrets() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.secrets)
}

// RefreshTokens are the refresh tokens the fake gave.
func (s *Server) RefreshTokens() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Collect(maps.Keys(s.refresh))
}

// NewAccessToken gives an access token of the account signed in, without
// the OAuth path.
func (s *Server) NewAccessToken() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.newAccess(s.account)
}

func (s *Server) newAccess(a Account) string {
	tok := s.secret("ya29.access-")
	s.access[tok] = a
	return tok
}

// ExpireAccessTokens makes every access token given so far refused (401).
func (s *Server) ExpireAccessTokens() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expireLocked()
}

func (s *Server) expireLocked() {
	for tok := range s.access {
		s.expired[tok] = true
	}
}

// ExpireOnChunk makes every access token expire when the nth next chunk of
// an upload arrives (1: the next one), which is refused.
func (s *Server) ExpireOnChunk(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expireOnChunk = n
}

// Withdraw forgets every refresh token, as a player who withdraws the access
// in their Google account: a refresh answers invalid_grant.
func (s *Server) Withdraw() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refresh = map[string]Account{}
	s.expireLocked()
}

// FailTokens makes the token endpoint answer status with the OAuth error
// code; 0 undoes it.
func (s *Server) FailTokens(status int, code string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokenStatus, s.tokenError = status, code
}

// Fail makes the next n requests whose "METHOD path" starts with match fail
// with status and the reason of the API v3.
func (s *Server) Fail(n int, match string, status int, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for range n {
		s.failures = append(s.failures, failure{match, status, reason})
	}
}

// CorruptUploads alters the content of the next n files uploaded.
func (s *Server) CorruptUploads(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.corrupt = n
}

// CutUploads closes the connection in the middle of the next n chunks,
// half of which is kept by the session.
func (s *Server) CutUploads(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cut = n
}

// SetPageSize makes a search answer n files a page at most; 0 undoes it.
func (s *Server) SetPageSize(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pageSize = n
}

// SetIncomplete makes every search incomplete.
func (s *Server) SetIncomplete(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.incomplete = v
}

// SetLag makes every search miss the files, as Google may for a file just
// made.
func (s *Server) SetLag(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lag = v
}

// SetStale makes the searches still list the files deleted from now on, as
// Google may for a moment; false forgets them.
func (s *Server) SetStale(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stale, s.ghosts = v, map[string]*File{}
}

// Remove deletes every file named name.
func (s *Server) Remove(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, f := range s.files {
		if f.Name == name {
			s.drop(id)
		}
	}
}

// drop deletes the file id. s.mu is held.
func (s *Server) drop(id string) {
	if s.stale {
		s.ghosts[id] = s.files[id]
	}
	delete(s.files, id)
}

// SetAPIDown closes the connection of every request to the Drive API.
func (s *Server) SetAPIDown(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.apiDown = v
}

// Files are the files of every account that are neither folders nor in the
// trash.
func (s *Server) Files() []File {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []File
	for _, f := range s.files {
		if f.MIME != folderMIME && !f.Trashed {
			out = append(out, *f)
		}
	}
	slices.SortFunc(out, func(a, b File) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// Named are the files of Files named name.
func (s *Server) Named(name string) []File {
	var out []File
	for _, f := range s.Files() {
		if f.Name == name {
			out = append(out, f)
		}
	}
	return out
}

// FolderName is the name of the folder id.
func (s *Server) FolderName(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if f := s.files[id]; f != nil && f.MIME == folderMIME {
		return f.Name
	}
	return ""
}

// Place adds a file of the account signed in, created at created, with the
// identifier id, and returns it.
func (s *Server) Place(id, name string, content []byte, created time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[id] = &File{ID: id, Name: name, Content: content, Created: created, account: s.account.ID}
}

// Tamper replaces the content of every file named name.
func (s *Server) Tamper(name string, content []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range s.files {
		if f.Name == name {
			f.Content = content
		}
	}
}

// Trash puts every file named name in the trash, as the player would.
func (s *Server) Trash(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range s.files {
		if f.Name == name {
			f.Trashed = true
		}
	}
}

// Requests counts the requests whose "METHOD path" starts with prefix.
func (s *Server) Requests(prefix string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, r := range s.requests {
		if strings.HasPrefix(r, prefix) {
			n++
		}
	}
	return n
}

const folderMIME = "application/vnd.google-apps.folder"

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	line := r.Method + " " + r.URL.Path
	s.mu.Lock()
	s.requests = append(s.requests, line)
	down := s.apiDown && r.URL.Path != "/token"
	s.mu.Unlock()
	if down {
		hangUp(w)
		return
	}
	if r.URL.Path == "/token" && r.Method == http.MethodPost {
		s.serveToken(w, r)
		return
	}
	// A chunk is read before the lock: a client may be slow.
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Method == http.MethodPut && s.expireOnChunk > 0 {
		s.expireOnChunk--
		if s.expireOnChunk == 0 {
			s.expireLocked()
		}
	}
	tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	acc, ok := s.access[tok]
	if !ok || s.expired[tok] {
		apiError(w, http.StatusUnauthorized, "authError")
		return
	}
	for i, f := range s.failures {
		if strings.HasPrefix(line, f.match) {
			s.failures = slices.Delete(s.failures, i, i+1)
			apiError(w, f.status, f.reason)
			return
		}
	}
	id, isFile := strings.CutPrefix(r.URL.Path, "/drive/v3/files/")
	switch {
	case line == "GET /drive/v3/about":
		writeJSON(w, http.StatusOK, map[string]any{"user": map[string]string{"permissionId": acc.ID, "emailAddress": acc.Email}})
	case line == "GET /drive/v3/files":
		s.list(w, r, acc)
	case line == "POST /drive/v3/files":
		var in struct {
			Name     string   `json:"name"`
			MIMEType string   `json:"mimeType"`
			Parents  []string `json:"parents"`
		}
		if json.Unmarshal(body, &in) != nil || in.MIMEType != folderMIME {
			apiError(w, http.StatusBadRequest, "badRequest")
			return
		}
		f := s.add(acc, in.Name, in.Parents, nil)
		f.MIME = folderMIME
		writeJSON(w, http.StatusOK, map[string]string{"id": f.ID})
	case isFile && r.Method == http.MethodGet && r.URL.Query().Get("alt") == "media":
		f := s.files[id]
		if f == nil || f.account != acc.ID {
			apiError(w, http.StatusNotFound, "notFound")
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.Itoa(len(f.Content)))
		_, _ = w.Write(f.Content)
	case isFile && r.Method == http.MethodGet:
		f := s.files[id]
		if f == nil || f.account != acc.ID {
			apiError(w, http.StatusNotFound, "notFound")
			return
		}
		out := describe(f)
		out["trashed"] = f.Trashed
		writeJSON(w, http.StatusOK, out)
	case isFile && r.Method == http.MethodDelete:
		f := s.files[id]
		if f == nil || f.account != acc.ID {
			apiError(w, http.StatusNotFound, "notFound")
			return
		}
		s.drop(id)
		w.WriteHeader(http.StatusNoContent)
	case line == "POST /upload/drive/v3/files":
		s.openSession(w, r, acc, body)
	case r.URL.Path == "/upload/drive/v3/files" && r.URL.Query().Get("upload_id") != "":
		s.serveSession(w, r, body)
	default:
		apiError(w, http.StatusNotFound, "notFound")
	}
}

// add makes a file, a second after the previous one. s.mu is held.
func (s *Server) add(acc Account, name string, parents []string, content []byte) *File {
	s.nextID++
	s.clock = s.clock.Add(time.Second)
	f := &File{ID: fmt.Sprintf("file-%06d", s.nextID), Name: name, Parents: parents, Content: content, Created: s.clock, account: acc.ID}
	s.files[f.ID] = f
	return f
}

func describe(f *File) map[string]any {
	out := map[string]any{"id": f.ID, "name": f.Name, "createdTime": f.Created.UTC().Format("2006-01-02T15:04:05.000Z")}
	if f.MIME != folderMIME {
		sum := sha256.Sum256(f.Content)
		out["size"] = strconv.Itoa(len(f.Content))
		out["sha256Checksum"] = hex.EncodeToString(sum[:])
	}
	return out
}

func (s *Server) list(w http.ResponseWriter, r *http.Request, acc Account) {
	q := r.URL.Query().Get("q")
	if q == "'me' in owners and trashed = false" {
		s.answerPage(w, r, func(f *File) bool { return f.account == acc.ID && !f.Trashed && !s.lag }, func(f *File) bool { return f.account == acc.ID })
		return
	}
	rest, ok := strings.CutPrefix(q, "name = '")
	name, rest, ok2 := strings.Cut(rest, "'")
	folder := rest == " and mimeType = '"+folderMIME+"' and trashed = false"
	if !ok || !ok2 || (!folder && rest != " and trashed = false") {
		apiError(w, http.StatusBadRequest, "invalid")
		return
	}
	s.answerPage(w, r, func(f *File) bool {
		return f.account == acc.ID && f.Name == name && !f.Trashed && (!folder || f.MIME == folderMIME) && !s.lag
	}, func(f *File) bool { return f.account == acc.ID && f.Name == name && !folder })
}

// answerPage answers the page r asks for of the files match accepts, and of
// the ghosts (SetStale) ghost accepts. s.mu is held.
func (s *Server) answerPage(w http.ResponseWriter, r *http.Request, match, ghost func(*File) bool) {
	var ids []string
	for id, f := range s.files {
		if match(f) {
			ids = append(ids, id)
		}
	}
	for id, f := range s.ghosts {
		if ghost(f) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	// The newest first: a client must not trust the order.
	slices.Reverse(ids)
	from, _ := strconv.Atoi(r.URL.Query().Get("pageToken"))
	size := 100
	if s.pageSize > 0 {
		size = s.pageSize
	}
	to := min(len(ids), from+size)
	files := []map[string]any{}
	for _, id := range ids[min(from, to):to] {
		f := s.files[id]
		if f == nil {
			f = s.ghosts[id]
		}
		files = append(files, describe(f))
	}
	ans := map[string]any{"files": files, "incompleteSearch": s.incomplete}
	if to < len(ids) {
		ans["nextPageToken"] = strconv.Itoa(to)
	}
	writeJSON(w, http.StatusOK, ans)
}

func (s *Server) openSession(w http.ResponseWriter, r *http.Request, acc Account, body []byte) {
	var in struct {
		Name    string   `json:"name"`
		Parents []string `json:"parents"`
	}
	if r.URL.Query().Get("uploadType") != "resumable" || json.Unmarshal(body, &in) != nil || in.Name == "" {
		apiError(w, http.StatusBadRequest, "badRequest")
		return
	}
	for _, p := range in.Parents {
		if f := s.files[p]; f == nil || f.account != acc.ID {
			apiError(w, http.StatusNotFound, "notFound")
			return
		}
	}
	id := s.secret("session-")
	s.sessions[id] = &session{name: in.Name, parents: in.Parents, account: acc.ID}
	w.Header().Set("Location", s.UploadURL()+"/files?uploadType=resumable&upload_id="+id)
	w.WriteHeader(http.StatusOK)
}

func (s *Server) serveSession(w http.ResponseWriter, r *http.Request, body []byte) {
	id := r.URL.Query().Get("upload_id")
	sess := s.sessions[id]
	if sess == nil {
		apiError(w, http.StatusNotFound, "notFound")
		return
	}
	if r.Method == http.MethodDelete {
		delete(s.sessions, id)
		w.WriteHeader(499)
		return
	}
	if r.Method != http.MethodPut {
		apiError(w, http.StatusBadRequest, "badRequest")
		return
	}
	span, total, ok := strings.Cut(strings.TrimPrefix(r.Header.Get("Content-Range"), "bytes "), "/")
	if !ok {
		apiError(w, http.StatusBadRequest, "badRequest")
		return
	}
	if span != "*" {
		from, to, _ := strings.Cut(span, "-")
		a, err1 := strconv.Atoi(from)
		b, err2 := strconv.Atoi(to)
		if err1 != nil || err2 != nil || a != len(sess.data) || b-a+1 != len(body) {
			apiError(w, http.StatusBadRequest, "invalidContentRange")
			return
		}
		if s.cut > 0 {
			s.cut--
			sess.data = append(sess.data, body[:len(body)/2]...)
			hangUp(w)
			return
		}
		sess.data = append(sess.data, body...)
	}
	if n, err := strconv.Atoi(total); err == nil && n == len(sess.data) {
		delete(s.sessions, id)
		content := sess.data
		if s.corrupt > 0 {
			s.corrupt--
			content = append(slices.Clone(content), '!')
		}
		f := s.add(Account{ID: sess.account}, sess.name, sess.parents, content)
		writeJSON(w, http.StatusOK, describe(f))
		return
	}
	if len(sess.data) > 0 {
		w.Header().Set("Range", fmt.Sprintf("bytes=0-%d", len(sess.data)-1))
	}
	w.WriteHeader(http.StatusPermanentRedirect)
}

func (s *Server) serveToken(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f := r.PostForm
	if s.tokenStatus != 0 {
		oauthError(w, s.tokenStatus, s.tokenError)
		return
	}
	if f.Get("client_id") != ClientID || f.Get("client_secret") != ClientSecret || r.URL.RawQuery != "" {
		oauthError(w, http.StatusUnauthorized, "invalid_client")
		return
	}
	switch f.Get("grant_type") {
	case "authorization_code":
		g, ok := s.codes[f.Get("code")]
		delete(s.codes, f.Get("code"))
		sum := sha256.Sum256([]byte(f.Get("code_verifier")))
		if !ok || g.redirectURI != f.Get("redirect_uri") || base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge {
			oauthError(w, http.StatusBadRequest, "invalid_grant")
			return
		}
		ans := map[string]any{"access_token": s.newAccess(g.account), "expires_in": TokenSeconds, "token_type": "Bearer", "scope": g.scope}
		if !g.noRefresh {
			tok := s.secret("1//refresh-")
			s.refresh[tok] = g.account
			ans["refresh_token"] = tok
		}
		writeJSON(w, http.StatusOK, ans)
	case "refresh_token":
		acc, ok := s.refresh[f.Get("refresh_token")]
		if !ok {
			oauthError(w, http.StatusBadRequest, "invalid_grant")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"access_token": s.newAccess(acc), "expires_in": TokenSeconds, "token_type": "Bearer", "scope": Scope})
	default:
		oauthError(w, http.StatusBadRequest, "unsupported_grant_type")
	}
}

func oauthError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code, "error_description": "refused by the fake"})
}

func apiError(w http.ResponseWriter, status int, reason string) {
	writeJSON(w, status, map[string]any{"error": map[string]any{
		"code": status, "message": "refused by the fake", "errors": []map[string]string{{"domain": "global", "reason": reason}},
	}})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=UTF-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// hangUp closes the connection of the request without an answer.
func hangUp(w http.ResponseWriter) {
	if hj, ok := w.(http.Hijacker); ok {
		if c, _, err := hj.Hijack(); err == nil {
			_ = c.Close()
		}
	}
}
