// Package web serves the landing page (E01): routes, middleware, language
// negotiation, the title-variant cookie, the waitlist form, the survey and
// the confirmation. Pages are rendered server-side and need no JavaScript.
// No route performs administration (AD-19): that goes through
// "syncsave-server admin".
package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"time"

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
	// ContactEmail is shown on the contact page and in the legal notice.
	// Optional.
	ContactEmail string
	// PublisherName and HostingProvider fill the legal notice. Optional: a
	// missing value shows a "to be provided" placeholder (E01-REQ-59).
	PublisherName   string
	HostingProvider string
	// Pricing holds the amounts of the Pricing section; nil uses
	// DefaultPricing. Every amount must be positive.
	Pricing *Pricing
	// SignupLimitPerHour caps the waitlist signups of one client address per
	// hour (E01-REQ-54); zero or negative uses DefaultSignupLimitPerHour.
	SignupLimitPerHour int
	// TrustedProxies are the reverse proxies whose X-Forwarded-For header is
	// believed when they are the TCP peer. Empty: the peer is the client.
	TrustedProxies []netip.Prefix
	// Billing is the payment provider and the purchase references (story
	// 7.4). Nil: no purchase page (E07-REQ-46).
	Billing *Billing
	// Account is the web account space (story 7.3). Nil: no account space.
	Account *Account
	// Download is the download page (story 4.7). Nil: the page is not
	// announced and offers no version.
	Download *Download

	// limiterMaxKeys overrides the bound of the signup limiter table; tests
	// only, zero keeps maxTrackedKeys.
	limiterMaxKeys int
	// checkoutLimit overrides CheckoutLimitPerHour; tests only, zero keeps
	// it.
	checkoutLimit int
	// forwardWarning replaces the warning of the process about an
	// X-Forwarded-For from an untrusted peer; for tests only, nil keeps
	// UntrustedForwardWarning().
	forwardWarning *ForwardWarning
}

type server struct {
	store           Store
	cat             *i18n.Catalog
	log             *slog.Logger
	publicURL       string
	contactEmail    string
	publisherName   string
	hostingProvider string
	pricing         Pricing
	consentVersion  string
	limiter         *signupLimiter
	trustedProxies  []netip.Prefix
	forwardWarning  *ForwardWarning
	secureCookie    bool
	pages           map[string]*template.Template
	stylesheetURL   string
	// fontURLs are the addresses of preloadedFonts, as the stylesheet gives
	// them.
	fontURLs []string
	// preorderScriptURL is the script of the summary of ECR-04, with a hash
	// of its content.
	preorderScriptURL string
	// polarScriptURL is the embedded checkout of Polar, served from the
	// static files, with a hash of its content.
	polarScriptURL string
	billing        *Billing
	// checkoutLimiter caps the payment links per client address; set
	// with billing.
	checkoutLimiter *signupLimiter
	// account serves the web account space; nil without one.
	account *accountServer
	// download is the download page; its zero value offers no version.
	download Download
}

// New returns the HTTP handler of the Service.
func New(opts Options) (http.Handler, error) {
	if opts.Store == nil {
		return nil, errors.New("web: a store is required")
	}
	if opts.Catalog == nil {
		return nil, errors.New("web: a message catalogue is required")
	}
	if opts.Billing != nil && (opts.Billing.Provider == nil || opts.Billing.Refs == nil) {
		return nil, errors.New("web: billing needs a provider and the purchase references")
	}
	if opts.Account != nil && opts.Account.Store == nil {
		return nil, errors.New("web: the account space needs a store")
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	pricing := DefaultPricing
	if opts.Pricing != nil {
		pricing = *opts.Pricing
	}
	if err := pricing.validate(); err != nil {
		return nil, err
	}
	for _, p := range opts.TrustedProxies {
		if !p.IsValid() {
			return nil, errors.New("web: invalid trusted proxy prefix")
		}
	}
	pages, err := parseTemplates()
	if err != nil {
		return nil, err
	}

	s := &server{
		store:           opts.Store,
		cat:             opts.Catalog,
		log:             logger.With("component", "web"),
		publicURL:       strings.TrimRight(opts.PublicURL, "/"),
		contactEmail:    opts.ContactEmail,
		publisherName:   opts.PublisherName,
		hostingProvider: opts.HostingProvider,
		pricing:         pricing,
		consentVersion:  ConsentTextVersion(opts.Catalog),
		limiter:         newSignupLimiter(opts.SignupLimitPerHour, time.Now),
		trustedProxies:  opts.TrustedProxies,
		forwardWarning:  UntrustedForwardWarning(),
		secureCookie:    strings.HasPrefix(opts.PublicURL, "https://"),
		pages:           pages,
		billing:         opts.Billing,
	}
	if opts.limiterMaxKeys > 0 {
		s.limiter.maxKeys = opts.limiterMaxKeys
	}
	if opts.Billing != nil {
		limit := CheckoutLimitPerHour
		if opts.checkoutLimit > 0 {
			limit = opts.checkoutLimit
		}
		s.checkoutLimiter = newSignupLimiter(limit, time.Now)
	}
	if opts.forwardWarning != nil {
		s.forwardWarning = opts.forwardWarning
	}
	if opts.Account != nil {
		s.account = newAccountServer(opts.Account)
	}

	if opts.Download != nil {
		s.download = *opts.Download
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
	s.registerBuy(mux)
	s.registerPreorder(mux)
	s.registerAccount(mux)
	s.registerDownload(mux)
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

// stylesheetFile is the stylesheet of every page.
const stylesheetFile = "styles.css"

// preloadedFonts are the fonts of the first screen of every page.
var preloadedFonts = []string{"fonts/jersey-15.woff2", "fonts/alegreya-sans-500.woff2"}

// cssURLPattern finds what the stylesheet loads: its pictures and fonts.
var cssURLPattern = regexp.MustCompile(`url\(([^)]*)\)`)

// versionedStylesheet returns css with each url(name) replaced by the
// address that addressOf gives. A name that is not an embedded asset is an
// error: the pages load nothing from elsewhere (E01-REQ-17).
func versionedStylesheet(css []byte, addressOf func(name string) (string, error)) ([]byte, error) {
	var failed error
	out := cssURLPattern.ReplaceAllFunc(css, func(m []byte) []byte {
		name := string(m[len("url(") : len(m)-1])
		address, err := addressOf(name)
		if err != nil {
			failed = fmt.Errorf("stylesheet: %w", err)
			return m
		}
		return []byte("url(" + address + ")")
	})
	return out, failed
}

// registerStatic serves each embedded asset at /static/<name>. The links to
// the stylesheet, and those of the stylesheet to its pictures and fonts,
// carry a hash of the content, so that a new release is never hidden by a
// cached copy, nor drawn with pictures of two releases.
func (s *server) registerStatic(mux *http.ServeMux) error {
	assets := landing.Static()
	addressOf := func(name string, data []byte) string {
		sum := sha256.Sum256(data)
		return "/static/" + name + "?v=" + hex.EncodeToString(sum[:6])
	}
	versioned := func(name string) (string, error) {
		data, err := fs.ReadFile(assets, name)
		if err != nil {
			return "", err
		}
		return addressOf(name, data), nil
	}
	source, err := fs.ReadFile(assets, stylesheetFile)
	if err != nil {
		return err
	}
	stylesheet, err := versionedStylesheet(source, versioned)
	if err != nil {
		return err
	}
	s.stylesheetURL = addressOf(stylesheetFile, stylesheet)
	for _, name := range preloadedFonts {
		address, err := versioned(name)
		if err != nil {
			return err
		}
		s.fontURLs = append(s.fontURLs, address)
	}
	if s.preorderScriptURL, err = versioned("preorder.js"); err != nil {
		return err
	}
	if s.polarScriptURL, err = versioned(PolarEmbedScriptFile); err != nil {
		return err
	}

	files := http.StripPrefix("/static", http.FileServerFS(assets))
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		files.ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /static/"+stylesheetFile, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		http.ServeContent(w, r, stylesheetFile, time.Time{}, bytes.NewReader(stylesheet))
	})
	return fs.WalkDir(assets, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path == stylesheetFile {
			return err
		}
		mux.Handle("GET /static/"+path, handler)
		return nil
	})
}
