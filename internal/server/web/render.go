package web

import (
	"bytes"
	"fmt"
	"html/template"
	"net/http"
	"net/url"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/web/landing"
)

// Page templates; each is rendered inside layout.html.
const (
	pageLanding      = "page"
	pageSurvey       = "survey"
	pageConfirmation = "confirmation"
	pageInfo         = "info"
	pageError        = "error"
)

var pageNames = []string{pageLanding, pageSurvey, pageConfirmation, pageInfo, pageError}

func parseTemplates() (map[string]*template.Template, error) {
	fsys := landing.Templates()
	base, err := template.ParseFS(fsys, "layout.html")
	if err != nil {
		return nil, fmt.Errorf("parse layout: %w", err)
	}
	pages := make(map[string]*template.Template, len(pageNames))
	for _, name := range pageNames {
		clone, err := base.Clone()
		if err != nil {
			return nil, err
		}
		t, err := clone.ParseFS(fsys, name+".html")
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", name, err)
		}
		pages[name] = t
	}
	return pages, nil
}

// view is the data of every template. Templates call its methods, such as
// {{.T "key"}} and {{.Link "/privacy"}}.
type view struct {
	cat  *i18n.Catalog
	path string // page path after /{lang}, kept by the language links

	Lang          string
	Community     string
	StylesheetURL string

	Variant      string
	Form         formState
	Token        string
	ShareURL     string
	ContactEmail string
	Info         *infoPage
	Err          *errorPage
}

type formState struct {
	Email        string
	Consent      bool
	EmailError   bool
	ConsentError bool
}

type infoPage struct {
	TitleKey    string
	BodyKeys    []string
	ShowContact bool
}

type errorPage struct {
	TitleKey string
	BodyKey  string
}

var (
	errNotFound   = &errorPage{TitleKey: "error.not_found_title", BodyKey: "error.not_found_body"}
	errGeneric    = &errorPage{TitleKey: "error.generic_title", BodyKey: "error.generic_body"}
	errBadRequest = &errorPage{TitleKey: "error.bad_request_title", BodyKey: "error.bad_request_body"}
)

// infoPages are the legal, privacy and contact pages, by path.
var infoPages = map[string]*infoPage{
	"/legal": {
		TitleKey: "legal.title",
		BodyKeys: []string{"legal.body_1", "legal.body_2", "legal.body_3", "legal.body_4"},
	},
	"/privacy": {
		TitleKey: "privacy.title",
		BodyKeys: []string{"privacy.body_1", "privacy.body_2", "privacy.body_3", "privacy.body_4"},
	},
	"/contact": {
		TitleKey:    "contact.title",
		ShowContact: true,
	},
}

type languageLink struct {
	Code    string
	Name    string
	Href    string
	Current bool
}

type option struct {
	Code string
	Key  string
}

type faqItem struct {
	Question string
	Answer   string
}

var faqItems = []faqItem{
	{"faq.storage_q", "faq.storage_a"},
	{"faq.offline_q", "faq.offline_a"},
	{"faq.emulators_q", "faq.emulators_a"},
	{"faq.open_q", "faq.open_a"},
	{"faq.android_q", "faq.android_a"},
	{"faq.refund_q", "faq.refund_a"},
}

// T translates key in the page language.
func (v *view) T(key string, args ...string) string { return v.cat.T(v.Lang, key, args...) }

// Link returns the address of a page in the current language, keeping the
// community of the link.
func (v *view) Link(path string) string { return pageURL(v.Lang, path, v.Community) }

// Languages returns the footer language links.
func (v *view) Languages() []languageLink {
	links := make([]languageLink, 0, len(i18n.Languages))
	for _, lang := range i18n.Languages {
		links = append(links, languageLink{
			Code:    lang,
			Name:    v.cat.T(lang, "language."+lang),
			Href:    pageURL(lang, v.path, v.Community),
			Current: lang == v.Lang,
		})
	}
	return links
}

// FAQ returns the FAQ entries.
func (v *view) FAQ() []faqItem { return faqItems }

// DeviceOptions returns the device choices of the survey.
func (v *view) DeviceOptions() []option { return options(deviceCodes, "survey.device.") }

// EmulatorOptions returns the emulator choices of the survey.
func (v *view) EmulatorOptions() []option { return options(emulatorCodes, "survey.emulator.") }

func options(codes []string, prefix string) []option {
	out := make([]option, len(codes))
	for i, c := range codes {
		out[i] = option{Code: c, Key: prefix + c}
	}
	return out
}

func pageURL(lang, path, community string) string {
	u := "/" + lang + path
	if community != "" {
		u += "?c=" + url.QueryEscape(community)
	}
	return u
}

func (s *server) newView(lang, path, community string) *view {
	return &view{
		cat:           s.cat,
		path:          path,
		Lang:          lang,
		Community:     community,
		StylesheetURL: s.stylesheetURL,
		ContactEmail:  s.contactEmail,
	}
}

// render executes a page into a buffer, then writes it with status.
func (s *server) render(w http.ResponseWriter, r *http.Request, status int, page string, v *view) {
	t, ok := s.pages[page]
	if !ok {
		s.logError(r, "render page", fmt.Errorf("unknown page %q", page))
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "layout", v); err != nil {
		s.logError(r, "render page", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

// renderError renders an error page in the language of the request.
func (s *server) renderError(w http.ResponseWriter, r *http.Request, status int, page *errorPage) {
	lang, ok := pathLanguage(r.URL.Path)
	if !ok {
		lang = negotiateLanguage(r.Header.Get("Accept-Language"))
	}
	// Keep the community in the error page's links (E01-REQ-05). The body is
	// never parsed here: PostForm is set only when a handler already did.
	community := r.PostForm.Get("c")
	if community == "" {
		community = r.URL.Query().Get("c")
	}
	v := s.newView(lang, "", normalizeCommunity(community))
	v.Err = page
	s.render(w, r, status, pageError, v)
}
