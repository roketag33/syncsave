package web

import (
	"bytes"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strings"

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
	pageBuy          = "buy"
	pageAccount      = "account"
	pagePreorder     = "preorder"
	pageDownload     = "download"
)

var pageNames = []string{pageLanding, pageSurvey, pageConfirmation, pageInfo, pageError, pageBuy, pageAccount, pagePreorder, pageDownload}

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
	// query is a raw query kept by the language links, such as the
	// purchase reference of the purchase page.
	query string

	Lang          string
	Community     string
	StylesheetURL string
	// FontURLs are the fonts of the first screen, loaded with the page.
	FontURLs []string

	Variant         string
	Form            formState
	Token           string
	ShareURL        string
	ContactEmail    string
	PublisherName   string
	HostingProvider string
	Pricing         Pricing
	Info            *infoPage
	Err             *errorPage
	Buy             *buyPage
	Account         *accountPage
	Preorder        *preorderPage
	Download        *downloadPage
	// NoIndex asks search engines not to index the page.
	NoIndex bool
	// DownloadPublic shows the link of the home page to the download page
	// (story 4.7).
	DownloadPublic bool
	// PreordersOpen shows the preorder actions of the page (story 1.2).
	PreordersOpen bool
	// PreorderScriptURL is the local script of the summary, with a hash of
	// its content.
	PreorderScriptURL string
	// polarScriptURL is the embedded checkout of Polar, served locally.
	polarScriptURL string
}

type formState struct {
	Email        string
	Consent      bool
	EmailError   bool
	ConsentError bool
	// LimitError marks a signup refused by the limit per client address
	// (E01-REQ-55); LimitFull, a refusal because the limiter table is full.
	LimitError bool
	LimitFull  bool
}

// infoPage is a page of the footer: legal notice, privacy or contact.
type infoPage struct {
	TitleKey  string
	IntroKeys []string
	Sections  []infoSection
	// Legal shows the legal notice entries (E01-REQ-59).
	Legal       bool
	ShowContact bool
}

// infoSection is a titled part of an info page, with an optional link to
// another page of the site.
type infoSection struct {
	TitleKey string
	BodyKeys []string
	LinkPath string
	LinkKey  string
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
		Legal:    true,
	},
	"/privacy": {
		TitleKey:  "privacy.title",
		IntroKeys: []string{"privacy.intro"},
		Sections:  privacySections,
	},
	"/contact": {
		TitleKey:    "contact.title",
		ShowContact: true,
	},
}

// privacySections follow the privacy topics of EXPERIENCE.md (E01-REQ-58).
var privacySections = []infoSection{
	{TitleKey: "privacy.kept_title", BodyKeys: []string{"privacy.kept_body", "privacy.kept_ip"}},
	{TitleKey: "privacy.purpose_title", BodyKeys: []string{"privacy.purpose_body"}},
	{TitleKey: "privacy.basis_title", BodyKeys: []string{"privacy.basis_body"}},
	{TitleKey: "privacy.where_title", BodyKeys: []string{"privacy.where_body"}},
	{TitleKey: "privacy.duration_title", BodyKeys: []string{"privacy.duration_body"}},
	{TitleKey: "privacy.rights_title", BodyKeys: []string{"privacy.rights_body"}, LinkPath: "/contact", LinkKey: "privacy.rights_link"},
	{TitleKey: "privacy.hosted_title", BodyKeys: []string{"privacy.hosted_body"}},
	{TitleKey: "privacy.reports_title", BodyKeys: []string{"privacy.reports_body"}},
	{TitleKey: "privacy.covers_title", BodyKeys: []string{"privacy.covers_body", "privacy.covers_off"}},
	{TitleKey: "privacy.drive_title", BodyKeys: []string{"privacy.drive_read", "privacy.drive_kept", "privacy.drive_deleted", "privacy.drive_withdraw"}},
	{TitleKey: "privacy.payment_title", BodyKeys: []string{"privacy.payment_body"}},
	{TitleKey: "privacy.cookie_title", BodyKeys: []string{"privacy.cookie_body"}},
}

// legalEntry is one line of the legal notice. An empty Value shows a marked
// "to be provided" placeholder: the page never invents a name, an address or
// a contact (E01-REQ-59).
type legalEntry struct {
	Field        string // publisher, contact or host
	TitleKey     string
	BodyKey      string // optional text shown before the value
	Value        string
	Href         string // optional link of the value
	ToProvideKey string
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

// faqItem is one question of the FAQ, with an optional link after the answer.
type faqItem struct {
	Question string
	Answer   string
	LinkPath string
	LinkKey  string
}

var faqItems = []faqItem{
	{Question: "faq.storage_q", Answer: "faq.storage_a"},
	{Question: "faq.offline_q", Answer: "faq.offline_a"},
	{Question: "faq.emulators_q", Answer: "faq.emulators_a"},
	{Question: "faq.open_q", Answer: "faq.open_a"},
	{Question: "faq.android_q", Answer: "faq.android_a"},
	{Question: "faq.refund_q", Answer: "faq.refund_a"},
	{Question: "faq.address_q", Answer: "faq.address_a", LinkPath: "/privacy", LinkKey: "faq.address_link"},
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
			Href:    withExtraQuery(pageURL(lang, v.path, v.Community), v.query),
			Current: lang == v.Lang,
		})
	}
	return links
}

// FAQ returns the FAQ entries.
func (v *view) FAQ() []faqItem { return faqItems }

// LegalEntries returns the publisher, contact and host entries of the legal
// notice, from the configuration (E01-REQ-59).
func (v *view) LegalEntries() []legalEntry {
	entries := []legalEntry{
		{Field: "publisher", TitleKey: "legal.publisher_title", Value: v.PublisherName},
		{Field: "contact", TitleKey: "legal.contact_title", Value: v.ContactEmail},
		{Field: "host", TitleKey: "legal.host_title", BodyKey: "legal.host_body", Value: v.HostingProvider},
	}
	for i := range entries {
		entries[i].ToProvideKey = "legal.to_provide_" + entries[i].Field
	}
	if v.ContactEmail != "" {
		entries[1].Href = "mailto:" + v.ContactEmail
	}
	return entries
}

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
		cat:               s.cat,
		path:              path,
		Lang:              lang,
		Community:         community,
		StylesheetURL:     s.stylesheetURL,
		FontURLs:          s.fontURLs,
		ContactEmail:      s.contactEmail,
		PublisherName:     s.publisherName,
		HostingProvider:   s.hostingProvider,
		Pricing:           s.pricing,
		PreordersOpen:     s.preordersOpen(),
		DownloadPublic:    s.download.Public,
		PreorderScriptURL: s.preorderScriptURL,
		polarScriptURL:    s.polarScriptURL,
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

// withExtraQuery appends the raw query extra to the address u.
func withExtraQuery(u, extra string) string {
	if extra == "" {
		return u
	}
	if strings.Contains(u, "?") {
		return u + "&" + extra
	}
	return u + "?" + extra
}
