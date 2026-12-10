// Package webdavtest is a WebDAV server for tests: golang.org/x/net/webdav
// on an in-memory file system, behind TLS and HTTP Basic authentication,
// laid out like Nextcloud (<origin>/remote.php/dav/files/<user>/). It also
// fakes the Nextcloud Login Flow v2 and the OCS endpoint that gives the id
// of the account (/ocs/v2.php/cloud/user). The tests of package webdav, of the
// Daemon and the end-to-end tests run against it.
//
// It departs from x/net/webdav where Nextcloud behaves otherwise, so that
// the tests meet what the storage of a player does:
//   - an upload changes the file system only once its body has arrived
//     whole: an interrupted PUT leaves nothing, as Nextcloud drops a
//     partial upload (x/net/webdav truncates the file first and keeps what
//     arrived);
//   - a MOVE whose source is missing answers 404, and a MOVE whose
//     destination folder is missing answers 409 (x/net/webdav answers 403
//     to both, which a client reads as a refused credential).
//
// WebDAV requests are handled one at a time. x/net/webdav takes a temporary
// lock on every resource a request touches and answers 423 to a concurrent
// request on it: a client would meet that race when two goroutines create
// the same folder, or when it deletes a temporary file right after giving
// up an upload that the server still handles (the DELETE would get 423 and
// the partial file would stay). One request at a time removes these 423s,
// and with the atomic upload above, an upload given up leaves nothing
// whatever the order in which its PUT and the DELETE that follows reach
// the server. To keep this free of deadlocks, a request takes its turn only
// once its body is read whole, and its answer is buffered and written after
// its turn: no turn is held while waiting for a client. Down, Up,
// SetPassword, Requests and the Login Flow take no turn; Files, Tamper,
// Remove and Place take one, so they see and change a quiet file system.
package webdavtest

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"strings"
	"sync"
	"testing"

	"golang.org/x/net/webdav"
)

// Server is a running test WebDAV server.
type Server struct {
	// URL is the WebDAV base folder, the one that holds syncsave/:
	// Origin + "/remote.php/dav/files/" + User + "/".
	URL string
	// Origin is the address of the server, "https://127.0.0.1:<port>": the
	// server address a player gives to the Login Flow.
	Origin string
	// User is the login name: random lowercase letters and digits.
	User string
	// Password is the password the WebDAV requires: random at first, then
	// the one given to SetPassword. Read it from the goroutine that calls
	// SetPassword.
	Password string

	srv    *httptest.Server
	fs     webdav.FileSystem
	dav    *webdav.Handler
	prefix string // "/remote.php/dav/files/" + User

	// turn lets one WebDAV request at a time touch the file system.
	turn sync.Mutex

	mu       sync.Mutex // guards the fields below
	password string
	down     bool
	total    int
	requests map[string]int
	login    *loginFlow
	// aliases are the other login names of User (AddLoginName).
	aliases map[string]bool
	// refuseWrites is the status of every write while not 0 (RefuseWrites).
	refuseWrites int
}

// loginFlow is the state of the fake Login Flow v2.
type loginFlow struct {
	user, pass string
	flows      map[string]*flow // by poll token
}

type flow struct{ approved, delivered bool }

// New starts a server on a TLS loopback listener; it is closed at the end
// of the test.
func New(t testing.TB) *Server {
	t.Helper()
	user := strings.ToLower(rand.Text())
	pass := rand.Text()
	fs := webdav.NewMemFS()
	s := &Server{
		User:     user,
		Password: pass,
		password: pass,
		fs:       fs,
		prefix:   "/remote.php/dav/files/" + user,
		requests: make(map[string]int),
		aliases:  make(map[string]bool),
	}
	s.dav = &webdav.Handler{Prefix: s.prefix, FileSystem: fs, LockSystem: webdav.NewMemLS()}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(s.serveHTTP))
	// The connections closed on purpose (Down, interrupted uploads) would
	// fill the test output with TLS and read errors.
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	// Every field the handler reads is set before the server starts.
	s.Origin = "https://" + srv.Listener.Addr().String()
	s.URL = s.Origin + s.prefix + "/"
	srv.StartTLS()
	s.srv = srv
	t.Cleanup(srv.Close)
	return s
}

// Client returns an HTTP client that trusts the certificate of the server.
func (s *Server) Client() *http.Client { return s.srv.Client() }

// Down makes the server unreachable: from now on, the connection of every
// request is closed without an answer, so the client sees a network error.
func (s *Server) Down() {
	s.mu.Lock()
	s.down = true
	s.mu.Unlock()
}

// Up undoes Down.
func (s *Server) Up() {
	s.mu.Lock()
	s.down = false
	s.mu.Unlock()
}

// SetPassword makes the WebDAV require p: the former password gets 401.
func (s *Server) SetPassword(p string) {
	s.mu.Lock()
	s.password = p
	s.Password = p
	s.mu.Unlock()
}

// AddLoginName lets name log in as User, as Nextcloud does for a login by
// e-mail, LDAP or SSO: HTTP Basic accepts it with the password, while the
// WebDAV folder and the id the OCS API answers stay those of User.
func (s *Server) AddLoginName(name string) {
	s.mu.Lock()
	s.aliases[name] = true
	s.mu.Unlock()
}

// RefuseWrites makes every authorized PUT, MKCOL and MOVE answer status,
// such as 507 for a full quota or 403 for a read-only folder, without
// changing anything; 0 undoes it.
func (s *Server) RefuseWrites(status int) {
	s.mu.Lock()
	s.refuseWrites = status
	s.mu.Unlock()
}

// Requests returns the number of requests received with method, or of all
// requests for "". Every request that reaches the server counts: refused
// ones, Login Flow ones and those closed by Down included.
func (s *Server) Requests(method string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if method == "" {
		return s.total
	}
	return s.requests[method]
}

// Files returns every file of the WebDAV, keyed by its path relative to the
// base folder, without leading slash, such as
// "syncsave/<player>/v/ab/<hex>.tar.zst". Folders are left out.
func (s *Server) Files() map[string][]byte {
	s.turn.Lock()
	defer s.turn.Unlock()
	out := make(map[string][]byte)
	s.walk("/", out)
	return out
}

func (s *Server) walk(dir string, out map[string][]byte) {
	ctx := context.Background()
	f, err := s.fs.OpenFile(ctx, dir, os.O_RDONLY, 0)
	if err != nil {
		panic(fmt.Sprintf("webdavtest: open %q: %v", dir, err))
	}
	infos, err := f.Readdir(0)
	f.Close()
	if err != nil {
		panic(fmt.Sprintf("webdavtest: list %q: %v", dir, err))
	}
	for _, fi := range infos {
		p := path.Join(dir, fi.Name())
		if fi.IsDir() {
			s.walk(p, out)
			continue
		}
		g, err := s.fs.OpenFile(ctx, p, os.O_RDONLY, 0)
		if err != nil {
			panic(fmt.Sprintf("webdavtest: open %q: %v", p, err))
		}
		data, err := io.ReadAll(g)
		g.Close()
		if err != nil {
			panic(fmt.Sprintf("webdavtest: read %q: %v", p, err))
		}
		out[strings.TrimPrefix(p, "/")] = data
	}
}

// Tamper replaces the content of the file at p, a path relative to the base
// folder as Files gives it. It panics when no file is at p: a test that
// tampers with a missing file is wrong.
func (s *Server) Tamper(p string, data []byte) {
	s.turn.Lock()
	defer s.turn.Unlock()
	ctx := context.Background()
	name := "/" + strings.TrimPrefix(p, "/")
	fi, err := s.fs.Stat(ctx, name)
	if err != nil || fi.IsDir() {
		panic(fmt.Sprintf("webdavtest: Tamper: no file at %q", p))
	}
	f, err := s.fs.OpenFile(ctx, name, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		panic(fmt.Sprintf("webdavtest: Tamper: open %q: %v", p, err))
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		panic(fmt.Sprintf("webdavtest: Tamper: write %q: %v", p, err))
	}
	if err := f.Close(); err != nil {
		panic(fmt.Sprintf("webdavtest: Tamper: close %q: %v", p, err))
	}
}

// Remove deletes the file at p, a path relative to the base folder as
// Files gives it, as the player or their provider would. It panics when no
// file is at p.
func (s *Server) Remove(p string) {
	s.turn.Lock()
	defer s.turn.Unlock()
	ctx := context.Background()
	name := "/" + strings.TrimPrefix(p, "/")
	fi, err := s.fs.Stat(ctx, name)
	if err != nil || fi.IsDir() {
		panic(fmt.Sprintf("webdavtest: Remove: no file at %q", p))
	}
	if err := s.fs.RemoveAll(ctx, name); err != nil {
		panic(fmt.Sprintf("webdavtest: Remove: %q: %v", p, err))
	}
}

// Place writes data into a file at p, a path relative to the base folder,
// creating its parent folders and replacing a file already there.
func (s *Server) Place(p string, data []byte) {
	s.turn.Lock()
	defer s.turn.Unlock()
	ctx := context.Background()
	name := path.Clean("/" + strings.TrimPrefix(p, "/"))
	dir := "/"
	for _, seg := range strings.Split(strings.TrimPrefix(path.Dir(name), "/"), "/") {
		if seg == "" {
			continue
		}
		dir = path.Join(dir, seg)
		if err := s.fs.Mkdir(ctx, dir, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
			panic(fmt.Sprintf("webdavtest: Place: create %q: %v", dir, err))
		}
	}
	f, err := s.fs.OpenFile(ctx, name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		panic(fmt.Sprintf("webdavtest: Place: open %q: %v", p, err))
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		panic(fmt.Sprintf("webdavtest: Place: write %q: %v", p, err))
	}
	if err := f.Close(); err != nil {
		panic(fmt.Sprintf("webdavtest: Place: close %q: %v", p, err))
	}
}

// LoginFlow enables a fake Nextcloud Login Flow v2. POST
// Origin+"/index.php/login/v2" answers a login address
// Origin+"/login/v2/flow/<token>" and the poll address
// Origin+"/login/v2/poll". The poll answers 404 until ApproveLogin, then
// once 200 with {"server": Origin, "loginName": user, "appPassword": pass},
// then 404 again, as Nextcloud does. Calling it again forgets the flows
// started before.
func (s *Server) LoginFlow(user, pass string) {
	s.mu.Lock()
	s.login = &loginFlow{user: user, pass: pass, flows: make(map[string]*flow)}
	s.mu.Unlock()
}

// ApproveLogin approves every flow started and not yet delivered, as the
// player would in the browser.
func (s *Server) ApproveLogin() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.login == nil {
		return
	}
	for _, f := range s.login.flows {
		if !f.delivered {
			f.approved = true
		}
	}
}

func (s *Server) serveHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.total++
	s.requests[r.Method]++
	down := s.down
	s.mu.Unlock()
	if down {
		hangUp(w)
		return
	}
	p := r.URL.Path
	switch {
	case p == "/index.php/login/v2":
		s.startLogin(w, r)
	case p == "/login/v2/poll":
		s.pollLogin(w, r)
	case strings.HasPrefix(p, "/login/v2/flow/"):
		s.loginPage(w, r)
	case p == "/ocs/v2.php/cloud/user":
		s.ocsUser(w, r)
	case p == s.prefix || strings.HasPrefix(p, s.prefix+"/"):
		s.serveDAV(w, r)
	default:
		http.NotFound(w, r)
	}
}

// hangUp closes the connection of the request without an answer.
func hangUp(w http.ResponseWriter) {
	conn, _, err := http.NewResponseController(w).Hijack()
	if err != nil {
		// Without a hijack, aborting the handler also closes the connection.
		panic(http.ErrAbortHandler)
	}
	conn.Close()
}

func (s *Server) authorized(r *http.Request) bool {
	user, pass, ok := r.BasicAuth()
	s.mu.Lock()
	want := s.password
	alias := s.aliases[user]
	s.mu.Unlock()
	u := subtle.ConstantTimeCompare([]byte(user), []byte(s.User))
	if alias {
		u = 1
	}
	p := subtle.ConstantTimeCompare([]byte(pass), []byte(want))
	return ok && u&p == 1
}

// ocsUser fakes GET /ocs/v2.php/cloud/user of Nextcloud: with the header
// OCS-APIRequest: true and a credential the WebDAV accepts (a login name
// of AddLoginName included) or the one the Login Flow gives, the id of the
// account is User.
func (s *Server) ocsUser(w http.ResponseWriter, r *http.Request) {
	_, _ = io.Copy(io.Discard, r.Body)
	switch {
	case r.Method != http.MethodGet:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	case r.Header.Get("OCS-APIRequest") != "true":
		http.Error(w, "CSRF check failed", http.StatusBadRequest)
	case !s.authorized(r) && !s.loginCredential(r):
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	default:
		writeJSON(w, map[string]any{"ocs": map[string]any{
			"meta": map[string]any{"status": "ok", "statuscode": 200, "message": "OK"},
			"data": map[string]any{"id": s.User, "enabled": true},
		}})
	}
}

// loginCredential reports whether r carries the login name and the app
// password of the Login Flow.
func (s *Server) loginCredential(r *http.Request) bool {
	user, pass, ok := r.BasicAuth()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !ok || s.login == nil {
		return false
	}
	u := subtle.ConstantTimeCompare([]byte(user), []byte(s.login.user))
	p := subtle.ConstantTimeCompare([]byte(pass), []byte(s.login.pass))
	return u&p == 1
}

func (s *Server) serveDAV(w http.ResponseWriter, r *http.Request) {
	if !s.authorized(r) {
		// Read the body first, so the client gets the 401 whole.
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("WWW-Authenticate", `Basic realm="webdavtest", charset="UTF-8"`)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		// The client gave up in the middle of its request: change nothing,
		// and close the connection at once.
		panic(http.ErrAbortHandler)
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	s.mu.Lock()
	refuse := s.refuseWrites
	s.mu.Unlock()
	if refuse != 0 && (r.Method == http.MethodPut || r.Method == "MKCOL" || r.Method == "MOVE") {
		http.Error(w, http.StatusText(refuse), refuse)
		return
	}
	rec := httptest.NewRecorder()
	s.turn.Lock()
	if status := s.moveStatus(r); status != 0 {
		http.Error(rec, http.StatusText(status), status)
	} else {
		s.dav.ServeHTTP(rec, r)
	}
	s.turn.Unlock()
	for k, v := range rec.Header() {
		w.Header()[k] = v
	}
	w.WriteHeader(rec.Code)
	_, _ = w.Write(rec.Body.Bytes())
}

// moveStatus answers a MOVE as Nextcloud does where x/net/webdav differs:
// 404 when its source is missing, 409 when the folder of its destination
// is missing. 0 leaves the request to x/net/webdav. It runs during a turn.
func (s *Server) moveStatus(r *http.Request) int {
	if r.Method != "MOVE" {
		return 0
	}
	ctx := context.Background()
	if src, ok := strings.CutPrefix(r.URL.Path, s.prefix); ok {
		if _, err := s.fs.Stat(ctx, path.Clean("/"+src)); errors.Is(err, os.ErrNotExist) {
			return http.StatusNotFound
		}
	}
	u, err := url.Parse(r.Header.Get("Destination"))
	if err != nil {
		return 0
	}
	dst, ok := strings.CutPrefix(u.Path, s.prefix)
	if !ok {
		return 0
	}
	if _, err := s.fs.Stat(ctx, path.Dir(path.Clean("/"+dst))); errors.Is(err, os.ErrNotExist) {
		return http.StatusConflict
	}
	return 0
}

func (s *Server) startLogin(w http.ResponseWriter, r *http.Request) {
	_, _ = io.Copy(io.Discard, r.Body)
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	token := rand.Text() + rand.Text()
	s.mu.Lock()
	enabled := s.login != nil
	if enabled {
		s.login.flows[token] = &flow{}
	}
	s.mu.Unlock()
	if !enabled {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, map[string]any{
		"poll":  map[string]string{"token": token, "endpoint": s.Origin + "/login/v2/poll"},
		"login": s.Origin + "/login/v2/flow/" + token,
	})
}

func (s *Server) pollLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		_, _ = io.Copy(io.Discard, r.Body)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	token := r.PostForm.Get("token")
	var user, pass string
	ready := false
	s.mu.Lock()
	if s.login != nil {
		if f := s.login.flows[token]; f != nil && f.approved && !f.delivered {
			f.delivered = true
			ready = true
			user, pass = s.login.user, s.login.pass
		}
	}
	s.mu.Unlock()
	if !ready {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, map[string]string{"server": s.Origin, "loginName": user, "appPassword": pass})
}

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	_, _ = io.Copy(io.Discard, r.Body)
	s.mu.Lock()
	enabled := s.login != nil
	s.mu.Unlock()
	if !enabled {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, "webdavtest: Login Flow page; approve with ApproveLogin\n")
}

func writeJSON(w http.ResponseWriter, v any) {
	raw, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(raw)
}
