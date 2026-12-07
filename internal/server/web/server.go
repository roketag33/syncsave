// Package web serves the landing page (E01): routes, middleware, language
// negotiation, the title-variant cookie, the waitlist form, the survey and
// the confirmation. Pages are rendered server-side and need no JavaScript.
// No route performs administration (AD-19): that goes through
// "syncsave-server admin".
package web

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"html/template"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/server/store"
	"github.com/roketag33/syncsave/web/landing"
)

// Store is the part of the database the pages use.
type Store interface {
	CreateSignup(ctx context.Context, in store.NewSignup) (token string, created bool, err error)
	SaveSurvey(ctx context.Context, token string, answers store.SurveyAnswers) (bool, error)
}

// Options configures the handler.
type Options struct {
	Store   Store
	Catalog *i18n.Catalog
	// Logger receives JSON logs; nil discards them.
	Logger *slog.Logger
	// PublicURL is the public base URL, without trailing slash. Optional: it
	// is the base of the share link, and an https URL marks the cookie Secure.
	PublicURL string
	// ContactEmail is shown on the contact page. Optional.
	ContactEmail string
}

type server struct {
	store         Store
	cat           *i18n.Catalog
	log           *slog.Logger
	publicURL     string
	contactEmail  string
	secureCookie  bool
	pages         map[string]*template.Template
	stylesheetURL string
}

// New returns the HTTP handler of the Service.
func New(opts Options) (http.Handler, error) {
	if opts.Store == nil {
		return nil, errors.New("web: a store is required")
	}
	if opts.Catalog == nil {
		return nil, errors.New("web: a message catalogue is required")
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	pages, err := parseTemplates()
	if err != nil {
		return nil, err
	}

	s := &server{
		store:        opts.Store,
		cat:          opts.Catalog,
		log:          logger.With("component", "web"),
		publicURL:    strings.TrimRight(opts.PublicURL, "/"),
		contactEmail: opts.ContactEmail,
		secureCookie: strings.HasPrefix(opts.PublicURL, "https://"),
		pages:        pages,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleRoot)
	mux.HandleFunc("GET /healthz", s.handleHealth)
	if err := s.registerStatic(mux); err != nil {
		return nil, err
	}
	mux.HandleFunc("GET /{lang}", s.handleLanding)
	mux.HandleFunc("GET /{lang}/{$}", s.handleLanguageSlash)
	mux.HandleFunc("POST /{lang}/waitlist", s.handleSignup)
	mux.HandleFunc("POST /{lang}/waitlist/survey", s.handleSurvey)
	mux.HandleFunc("GET /{lang}/waitlist", s.handleFormAddress)
	mux.HandleFunc("GET /{lang}/waitlist/survey", s.handleFormAddress)
	for path, page := range infoPages {
		mux.HandleFunc("GET /{lang}"+path, s.handleInfo(path, page))
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		s.renderError(w, r, http.StatusNotFound, errNotFound)
	})

	csrf := http.NewCrossOriginProtection()
	csrf.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.renderError(w, r, http.StatusForbidden, errBadRequest)
	}))

	var h http.Handler = mux
	h = csrf.Handler(h)
	h = s.limitBody(h)
	h = s.securityHeaders(h)
	h = s.recoverPanics(h)
	h = s.accessLog(h)
	h = s.requestID(h)
	return h, nil
}

// registerStatic serves each embedded asset at /static/<name>. The
// stylesheet link carries a hash of its content so that a new release is
// never hidden by a cached copy.
func (s *server) registerStatic(mux *http.ServeMux) error {
	assets := landing.Static()
	css, err := fs.ReadFile(assets, "styles.css")
	if err != nil {
		return err
	}
	sum := sha256.Sum256(css)
	s.stylesheetURL = "/static/styles.css?v=" + hex.EncodeToString(sum[:6])

	files := http.StripPrefix("/static", http.FileServerFS(assets))
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		files.ServeHTTP(w, r)
	})
	return fs.WalkDir(assets, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		mux.Handle("GET /static/"+path, handler)
		return nil
	})
}
