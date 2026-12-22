package web

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/server/pgtest"
	"github.com/roketag33/syncsave/internal/server/store"
)

// Integration tests of this package use pgtest; Postgres starts only when a
// test asks for a database.
func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

// forbiddenBrandWords must never appear in a rendered page (E01-REQ-16).
var forbiddenBrandWords = []string{
	"nintendo", "switch", "gamecube", "wii", "game boy", "gameboy", "mario", "zelda", "pokémon", "pokemon",
}

var (
	tokenFieldPattern = regexp.MustCompile(`name="token" value="([0-9a-f]{32})"`)
	variantPattern    = regexp.MustCompile(`data-variant="([ab])"`)
	sectionPattern    = regexp.MustCompile(`data-section="([a-z-]+)"`)
	assetTagPattern   = regexp.MustCompile(`(?i)<(link|script|img)\b[^>]*>`)
	assetAttrPattern  = regexp.MustCompile(`(?i)\b(src|href)\s*=\s*"([^"]*)"`)
	// stylesheetAssetPattern is the address of a picture or a font in the
	// stylesheet as served.
	stylesheetAssetPattern = regexp.MustCompile(`^/static/(img/[a-z0-9-]+\.png|fonts/[a-z0-9-]+\.woff2)\?v=[0-9a-f]{12}$`)
	errTestStoreFailure    = errors.New("connection refused")
)

// fakeStore is an in-memory Store for unit tests.
type fakeStore struct {
	mu          sync.Mutex
	signups     []store.NewSignup
	tokens      map[string]string // lower(email) -> token
	surveys     map[string]store.SurveyAnswers
	createCalls int
	saveCalls   int
	createErr   error
	saveErr     error
}

func newFakeStore() *fakeStore {
	return &fakeStore{tokens: map[string]string{}, surveys: map[string]store.SurveyAnswers{}}
}

func (f *fakeStore) CreateSignup(_ context.Context, in store.NewSignup) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.createCalls++
	if f.createErr != nil {
		return "", false, f.createErr
	}
	key := strings.ToLower(in.Email)
	if tok, ok := f.tokens[key]; ok {
		return tok, false, nil
	}
	tok := fmt.Sprintf("%032x", len(f.tokens)+1)
	f.tokens[key] = tok
	f.signups = append(f.signups, in)
	return tok, true, nil
}

func (f *fakeStore) SaveSurvey(_ context.Context, token string, answers store.SurveyAnswers) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saveCalls++
	if f.saveErr != nil {
		return false, f.saveErr
	}
	known := false
	for _, tok := range f.tokens {
		if tok == token {
			known = true
		}
	}
	if _, answered := f.surveys[token]; !known || answered {
		return false, nil
	}
	f.surveys[token] = answers
	return true, nil
}

type testServer struct {
	h     http.Handler
	store *fakeStore
	logs  *bytes.Buffer
	cat   *i18n.Catalog
}

func newTestServer(t *testing.T, configure ...func(*Options)) *testServer {
	t.Helper()
	cat, err := i18n.Load()
	if err != nil {
		t.Fatalf("i18n.Load: %v", err)
	}
	fs := newFakeStore()
	logs := &bytes.Buffer{}
	opts := Options{Store: fs, Catalog: cat, Logger: NewLogger(logs)}
	for _, c := range configure {
		c(&opts)
	}
	h, err := New(opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return &testServer{h: h, store: fs, logs: logs, cat: opts.Catalog}
}

func (ts *testServer) do(req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	ts.h.ServeHTTP(rec, req)
	return rec
}

func (ts *testServer) get(target string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	return ts.do(req)
}

func (ts *testServer) post(target string, form url.Values, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	return ts.do(newPost(target, form, cookies...))
}

func newPost(target string, form url.Values, cookies ...*http.Cookie) *http.Request {
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	return req
}

// signupForm returns a valid signup form.
func signupForm(email string) url.Values {
	return url.Values{"email": {email}, "consent": {"yes"}, "variant": {"a"}}
}

// text returns the body with HTML entities decoded.
func text(rec *httptest.ResponseRecorder) string { return html.UnescapeString(rec.Body.String()) }

func titleCookie(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == titleCookieName {
			return c
		}
	}
	return nil
}

func surveyToken(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	m := tokenFieldPattern.FindStringSubmatch(rec.Body.String())
	if m == nil {
		t.Fatalf("no survey token in the page:\n%s", rec.Body.String())
	}
	return m[1]
}

func pageVariant(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	m := variantPattern.FindStringSubmatch(rec.Body.String())
	if m == nil {
		t.Fatalf("no title variant in the page")
	}
	return m[1]
}
