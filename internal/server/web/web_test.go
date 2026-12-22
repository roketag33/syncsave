package web

import (
	"encoding/json"
	"errors"
	"html"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/server/store"
)

// E01-REQ-01: three addresses, each in its language.
func TestLanguagePages(t *testing.T) {
	ts := newTestServer(t)
	for _, lang := range i18n.Languages {
		rec := ts.get("/" + lang)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /%s: status %d", lang, rec.Code)
		}
		body := text(rec)
		if !strings.Contains(body, `<html lang="`+lang+`">`) {
			t.Errorf("GET /%s: <html lang> does not match", lang)
		}
		if !strings.Contains(body, ts.cat.T(lang, "hero.subtitle")) {
			t.Errorf("GET /%s: subtitle not in %s", lang, lang)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
			t.Errorf("GET /%s: Content-Type %q", lang, ct)
		}
	}
}

func TestUnknownSegmentsAreNotFound(t *testing.T) {
	ts := newTestServer(t)
	for _, path := range []string{"/de", "/EN", "/fr-FR", "/fr/unknown", "/static", "/favicon.ico", "/de/legal"} {
		rec := ts.get(path)
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: status %d, want 404", path, rec.Code)
		}
	}
	rec := ts.get("/fr/nope")
	if !strings.Contains(text(rec), ts.cat.T("fr", "error.not_found_title")) {
		t.Error("404 under /fr should be in French")
	}
}

func TestRootRedirectsToPreferredLanguage(t *testing.T) {
	ts := newTestServer(t)
	cases := []struct{ header, target, want string }{
		{"", "/", "/en"},
		{"fr-CA,fr;q=0.9,en;q=0.8", "/", "/fr"},
		{"es-MX", "/?c=reddit-sd", "/es?c=reddit-sd"},
		{"de-DE,de;q=0.9", "/?c=x&utm=1", "/en?c=x&utm=1"},
		{"de, es;q=0.5, fr;q=0.8", "/", "/fr"},
		{"fr;q=0, es", "/", "/es"},
	}
	for _, c := range cases {
		req := httptestRequest(http.MethodGet, c.target)
		if c.header != "" {
			req.Header.Set("Accept-Language", c.header)
		}
		rec := ts.do(req)
		if rec.Code != http.StatusFound {
			t.Errorf("%q: status %d, want 302", c.header, rec.Code)
		}
		if got := rec.Header().Get("Location"); got != c.want {
			t.Errorf("%q %s: Location %q, want %q", c.header, c.target, got, c.want)
		}
	}
}

func TestLanguageSlashRedirects(t *testing.T) {
	ts := newTestServer(t)
	rec := ts.get("/fr/?c=test")
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/fr?c=test" {
		t.Errorf("GET /fr/: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if rec := ts.get("/de/"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /de/: status %d, want 404", rec.Code)
	}
}

func TestFormAddressesLeadBackToThePage(t *testing.T) {
	ts := newTestServer(t)
	for _, path := range []string{"/fr/waitlist", "/fr/waitlist/survey"} {
		rec := ts.get(path + "?c=test")
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/fr?c=test" {
			t.Errorf("GET %s: %d %q", path, rec.Code, rec.Header().Get("Location"))
		}
	}
	if rec := ts.get("/de/waitlist"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /de/waitlist: status %d, want 404", rec.Code)
	}
}

func TestNegotiateLanguage(t *testing.T) {
	cases := map[string]string{
		"":                        "en",
		"*":                       "en",
		"fr":                      "fr",
		"FR-be":                   "fr",
		"pt-BR, es;q=0.7":         "es",
		"en;q=0.5, fr;q=0.5":      "en",
		"es;q=0.5, fr;q=0.5":      "es",
		"fr;q=abc, es;q=0.1":      "es",
		"fr;q=0":                  "en",
		"de;q=1, en;q=0.2, fr;q=": "en",
	}
	for header, want := range cases {
		if got := negotiateLanguage(header); got != want {
			t.Errorf("negotiateLanguage(%q) = %q, want %q", header, got, want)
		}
	}
}

// E01-REQ-02, E01-REQ-15: nine sections in order; never-synced is its own
// section, outside the FAQ.
func TestSectionsInOrder(t *testing.T) {
	ts := newTestServer(t)
	body := ts.get("/fr").Body.String()
	var got []string
	for _, m := range sectionPattern.FindAllStringSubmatch(body, -1) {
		got = append(got, m[1])
	}
	want := []string{"hero", "problem", "steps", "safety", "devices", "never-synced", "pricing", "faq", "footer"}
	if !slices.Equal(got, want) {
		t.Fatalf("sections = %v, want %v", got, want)
	}
	never := strings.Index(body, `data-section="never-synced"`)
	faq := strings.Index(body, `data-section="faq"`)
	if never > faq {
		t.Error("never-synced must come before the FAQ")
	}
	faqBlock := body[faq:strings.Index(body, `data-section="footer"`)]
	if strings.Contains(html2text(faqBlock), ts.cat.T("fr", "never.title")) {
		t.Error("the never-synced block must not be inside the FAQ")
	}
	if strings.Contains(body, "Précommander") {
		t.Error("the page must not offer a preorder action (story 2)")
	}
	if !strings.Contains(html.UnescapeString(body), ts.cat.T("fr", "hero.cta_waitlist")) {
		t.Error("the hero must offer the waitlist")
	}
}

// E01-REQ-03: about half of first visits see each title.
func TestTitleVariantDistribution(t *testing.T) {
	ts := newTestServer(t)
	counts := map[string]int{}
	for range 1000 {
		rec := ts.get("/en")
		cookie := titleCookie(rec)
		if cookie == nil {
			t.Fatal("first visit: no title cookie")
		}
		variant := pageVariant(t, rec)
		if cookie.Value != variant {
			t.Fatalf("cookie %q but page shows %q", cookie.Value, variant)
		}
		counts[variant]++
	}
	for _, v := range []string{"a", "b"} {
		if counts[v] < 400 || counts[v] > 600 {
			t.Errorf("title %s shown %d times out of 1000, want 400 to 600", v, counts[v])
		}
	}
}

func TestTitleCookieAttributes(t *testing.T) {
	ts := newTestServer(t)
	c := titleCookie(ts.get("/fr"))
	if c == nil {
		t.Fatal("no title cookie")
	}
	if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.MaxAge != 90*24*3600 || c.Path != "/" || c.Secure {
		t.Errorf("unexpected cookie attributes: %+v", c)
	}
	secure := newTestServer(t, func(o *Options) { o.PublicURL = "https://syncsave.example" })
	if c := titleCookie(secure.get("/fr")); c == nil || !c.Secure {
		t.Errorf("an https public URL must mark the cookie Secure: %+v", c)
	}
}

// E01-REQ-04: a returning visitor sees the title of the first visit.
func TestTitleVariantIsStable(t *testing.T) {
	ts := newTestServer(t)
	for _, v := range []string{"a", "b"} {
		key := "hero.title_" + v
		for range 20 {
			rec := ts.get("/es", &http.Cookie{Name: titleCookieName, Value: v})
			if got := pageVariant(t, rec); got != v {
				t.Fatalf("cookie %s: page shows %s", v, got)
			}
			if !strings.Contains(text(rec), ts.cat.T("es", key)) {
				t.Fatalf("cookie %s: title text missing", v)
			}
			if titleCookie(rec) != nil {
				t.Fatalf("cookie %s: the cookie must not be redrawn", v)
			}
		}
	}
}

func TestInvalidTitleCookieIsRedrawn(t *testing.T) {
	ts := newTestServer(t)
	rec := ts.get("/en", &http.Cookie{Name: titleCookieName, Value: "z"})
	c := titleCookie(rec)
	if c == nil || !validVariant(c.Value) {
		t.Fatalf("invalid cookie not redrawn: %+v", c)
	}
	if got := pageVariant(t, rec); got != c.Value {
		t.Errorf("page shows %s, new cookie says %s", got, c.Value)
	}
}

// E01-REQ-05: the community of the link reaches the form and the links.
func TestCommunityIsCarried(t *testing.T) {
	ts := newTestServer(t)
	body := ts.get("/es?c=Reddit-SD").Body.String()
	if !strings.Contains(body, `<input type="hidden" name="c" value="reddit-sd">`) {
		t.Error("normalised community missing from the form")
	}
	if !strings.Contains(body, `href="/fr?c=reddit-sd"`) {
		t.Error("language links must keep the community")
	}
	body = ts.get("/es?c=bad+value!").Body.String()
	if strings.Contains(body, `name="c"`) {
		t.Error("an invalid community must be dropped")
	}
}

func TestNormalizeCommunity(t *testing.T) {
	long := strings.Repeat("a", 64)
	cases := map[string]string{
		"Reddit-SD":       "reddit-sd",
		" discord_retro ": "discord_retro",
		long:              long,
		long + "a":        "",
		"":                "",
		"bad value":       "",
		"émulation":       "",
		"a/b":             "",
	}
	for in, want := range cases {
		if got := normalizeCommunity(in); got != want {
			t.Errorf("normalizeCommunity(%q) = %q, want %q", in, got, want)
		}
	}
}

// E01-REQ-05, E01-REQ-06, E01-REQ-10, E01-REQ-11
func TestSignupRecordsContextAndShowsSurvey(t *testing.T) {
	ts := newTestServer(t)
	form := url.Values{"email": {" Sam@Example.com "}, "consent": {"yes"}, "variant": {"b"}, "c": {"Reddit-SD"}}
	rec := ts.post("/es/waitlist", form)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d:\n%s", rec.Code, rec.Body.String())
	}
	if len(ts.store.signups) != 1 {
		t.Fatalf("store got %d signups, want 1", len(ts.store.signups))
	}
	want := store.NewSignup{
		Email: "Sam@Example.com", Language: "es", TitleVariant: "b", Community: "reddit-sd",
		ConsentVersion: ConsentTextVersion(ts.cat),
	}
	if ts.store.signups[0] != want {
		t.Errorf("signup = %+v, want %+v", ts.store.signups[0], want)
	}

	body := text(rec)
	for _, field := range []string{`name="devices"`, `name="emulators"`, `name="source"`} {
		if !strings.Contains(body, field) {
			t.Errorf("survey lacks %s", field)
		}
	}
	if n := strings.Count(body, "<fieldset>"); n != 2 {
		t.Errorf("survey has %d fieldsets, want 2 (plus the source question)", n)
	}
	if !strings.Contains(body, `name="skip" value="1" class="button button-secondary">`+ts.cat.T("es", "survey.skip")+`</button>`) {
		t.Error("survey lacks a visible skip button")
	}
	surveyToken(t, rec)
}

func TestSignupVariantFallsBackToCookie(t *testing.T) {
	ts := newTestServer(t)
	form := url.Values{"email": {"a@example.com"}, "consent": {"yes"}, "variant": {"x"}}
	ts.post("/en/waitlist", form, &http.Cookie{Name: titleCookieName, Value: "b"})
	if got := ts.store.signups[0].TitleVariant; got != "b" {
		t.Errorf("variant = %q, want the cookie's b", got)
	}

	form.Set("email", "b@example.com")
	rec := ts.post("/en/waitlist", form)
	c := titleCookie(rec)
	if c == nil || ts.store.signups[1].TitleVariant != c.Value {
		t.Errorf("without a valid variant, one is drawn and kept in the cookie: %+v / %+v", ts.store.signups[1], c)
	}
}

func TestSignupStoreErrorShowsTranslatedError(t *testing.T) {
	ts := newTestServer(t)
	ts.store.createErr = errTestStoreFailure
	rec := ts.post("/fr/waitlist", signupForm("secret.player@example.com"))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, want 500", rec.Code)
	}
	if !strings.Contains(text(rec), ts.cat.T("fr", "error.generic_body")) {
		t.Error("500 page must show the translated generic error")
	}
	logs := ts.logs.String()
	if !strings.Contains(logs, "create waitlist signup") {
		t.Errorf("the error must be logged: %s", logs)
	}
	if strings.Contains(logs, "secret.player") {
		t.Error("logs must never contain the e-mail address")
	}
}

// E01-REQ-07
func TestSignupWithoutConsentIsRefused(t *testing.T) {
	ts := newTestServer(t)
	form := url.Values{"email": {"sam@example.com"}, "variant": {"b"}}
	rec := ts.post("/fr/waitlist", form)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d, want 422", rec.Code)
	}
	if ts.store.createCalls != 0 {
		t.Error("no signup may be created without consent")
	}
	body := text(rec)
	if !strings.Contains(body, ts.cat.T("fr", "waitlist.error_consent")) {
		t.Error("consent error missing")
	}
	if strings.Contains(body, ts.cat.T("fr", "waitlist.error_email")) {
		t.Error("the address is valid: no address error expected")
	}
	if !strings.Contains(body, `value="sam@example.com"`) {
		t.Error("the address must be kept in the form")
	}
	if pageVariant(t, rec) != "b" {
		t.Error("the re-rendered page must keep the title the visitor saw")
	}
}

// E01-REQ-08: the address error is shown in the page language.
func TestSignupInvalidEmailIsRefused(t *testing.T) {
	ts := newTestServer(t)
	rec := ts.post("/fr/waitlist", signupForm("abc@"))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d, want 422", rec.Code)
	}
	if !strings.Contains(text(rec), "Cette adresse ne semble pas valide.") {
		t.Error("French address error missing")
	}
	for _, lang := range []string{"en", "es"} {
		rec := ts.post("/"+lang+"/waitlist", signupForm("abc@"))
		if !strings.Contains(text(rec), ts.cat.T(lang, "waitlist.error_email")) {
			t.Errorf("%s: address error not in %s", lang, lang)
		}
	}
	if ts.store.createCalls != 0 {
		t.Error("no signup may be created for an invalid address")
	}
}

func TestValidEmail(t *testing.T) {
	valid := []string{"a@b.co", "sam.player+tag@example.com", " spaced@example.org ", "inès@exemple.fr"}
	for _, e := range valid {
		got, ok := validEmail(e)
		if !ok || got != strings.TrimSpace(e) {
			t.Errorf("validEmail(%q) = %q, %v; want valid", e, got, ok)
		}
	}
	invalid := []string{
		"", "abc@", "abc", "@example.com", "a@b", "a@b.", "a@.b", "Sam <sam@example.com>",
		"a b@example.com", "a@@example.com", strings.Repeat("a", 250) + "@b.co",
	}
	for _, e := range invalid {
		if _, ok := validEmail(e); ok {
			t.Errorf("validEmail(%q) = valid, want invalid", e)
		}
	}
}

// E01-REQ-09: the same address twice gives the same survey screen.
func TestSignupDuplicateShowsSameSurvey(t *testing.T) {
	ts := newTestServer(t)
	first := ts.post("/en/waitlist", signupForm("sam@example.com"))
	second := ts.post("/en/waitlist", signupForm("SAM@example.com"))
	if first.Code != http.StatusOK || second.Code != http.StatusOK {
		t.Fatalf("statuses %d and %d", first.Code, second.Code)
	}
	if surveyToken(t, first) != surveyToken(t, second) {
		t.Error("a duplicate must get the existing survey token")
	}
	if len(ts.store.signups) != 1 {
		t.Errorf("store has %d signups, want 1", len(ts.store.signups))
	}
}

// E01-REQ-12: answers are filtered and stored with the token.
func TestSurveyAnswersAreSaved(t *testing.T) {
	ts := newTestServer(t)
	token := surveyToken(t, ts.post("/fr/waitlist", signupForm("sam@example.com")))
	form := url.Values{
		"token":     {token},
		"devices":   {"mac", "bogus", "windows_pc", "mac"},
		"emulators": {"retroarch", "bogus"},
		"source":    {"  un forum\x07 de retro  "},
	}
	rec := ts.post("/fr/waitlist/survey", form)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	got, ok := ts.store.surveys[token]
	if !ok {
		t.Fatal("answers not saved")
	}
	if !slices.Equal(got.Devices, []string{"windows_pc", "mac"}) || !slices.Equal(got.Emulators, []string{"retroarch"}) {
		t.Errorf("answers = %+v", got)
	}
	if got.Source != "un forum  de retro" {
		t.Errorf("source = %q", got.Source)
	}
	if !strings.Contains(text(rec), ts.cat.T("fr", "confirmation.title")) {
		t.Error("confirmation expected after the survey")
	}
}

func TestSurveySourceIsCapped(t *testing.T) {
	long := strings.Repeat("é", 250)
	if got := cleanSource(long); len([]rune(got)) != maxSourceLength {
		t.Errorf("cleanSource kept %d characters, want %d", len([]rune(got)), maxSourceLength)
	}
}

// E01-REQ-12: an unknown token writes nothing and still confirms.
func TestSurveyUnknownTokenConfirmsWithoutWriting(t *testing.T) {
	ts := newTestServer(t)
	rec := ts.post("/en/waitlist/survey", url.Values{"token": {strings.Repeat("f", 32)}, "devices": {"mac"}})
	if rec.Code != http.StatusOK || len(ts.store.surveys) != 0 {
		t.Errorf("unknown token: status %d, surveys %v", rec.Code, ts.store.surveys)
	}
	rec = ts.post("/en/waitlist/survey", url.Values{"token": {"not-a-token"}, "devices": {"mac"}})
	if rec.Code != http.StatusOK || ts.store.saveCalls != 1 {
		t.Errorf("malformed token must not reach the store: status %d, calls %d", rec.Code, ts.store.saveCalls)
	}
	if !strings.Contains(text(rec), ts.cat.T("en", "confirmation.title")) {
		t.Error("confirmation expected")
	}
}

// E01-REQ-11, E01-REQ-13: skip writes nothing and confirms.
func TestSurveySkipWritesNothing(t *testing.T) {
	ts := newTestServer(t)
	token := surveyToken(t, ts.post("/fr/waitlist", signupForm("sam@example.com")))
	rec := ts.post("/fr/waitlist/survey", url.Values{"token": {token}, "skip": {"1"}, "devices": {"mac"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if ts.store.saveCalls != 0 || ts.store.createCalls != 1 {
		t.Errorf("skip must not write: save calls %d, create calls %d", ts.store.saveCalls, ts.store.createCalls)
	}
	if !strings.Contains(text(rec), "Vous êtes sur la liste") {
		t.Error("confirmation expected after skip")
	}
}

func TestSurveyEmptyFormWritesNothing(t *testing.T) {
	ts := newTestServer(t)
	token := surveyToken(t, ts.post("/en/waitlist", signupForm("sam@example.com")))
	rec := ts.post("/en/waitlist/survey", url.Values{"token": {token}, "source": {"   "}})
	if rec.Code != http.StatusOK || ts.store.saveCalls != 0 {
		t.Errorf("empty answers: status %d, save calls %d", rec.Code, ts.store.saveCalls)
	}
}

func TestSurveyStoreErrorShowsTranslatedError(t *testing.T) {
	ts := newTestServer(t)
	token := surveyToken(t, ts.post("/es/waitlist", signupForm("sam@example.com")))
	ts.store.saveErr = errTestStoreFailure
	rec := ts.post("/es/waitlist/survey", url.Values{"token": {token}, "devices": {"mac"}})
	if rec.Code != http.StatusInternalServerError || !strings.Contains(text(rec), ts.cat.T("es", "error.generic_title")) {
		t.Errorf("status %d, want a translated 500", rec.Code)
	}
}

// E01-REQ-13: confirmation with a share link and no other action.
func TestConfirmationPage(t *testing.T) {
	ts := newTestServer(t, func(o *Options) { o.PublicURL = "https://syncsave.example" })
	rec := ts.post("/fr/waitlist/survey", url.Values{"skip": {"1"}})
	body := rec.Body.String()
	if !strings.Contains(text(rec), "Vous êtes sur la liste") {
		t.Error("confirmation title missing")
	}
	if !strings.Contains(body, `href="https://syncsave.example/fr"`) {
		t.Error("share link to /fr missing")
	}
	if strings.Contains(body, "<form") || strings.Contains(body, "<button") {
		t.Error("the confirmation must have no form and no button")
	}

	plain := newTestServer(t)
	if body := plain.post("/es/waitlist/survey", url.Values{"skip": {"1"}}).Body.String(); !strings.Contains(body, `class="share-link" href="/es"`) {
		t.Error("without a public URL, the share link is the page path")
	}
}

// renderAll renders every kind of page in every language.
func renderAll(t *testing.T, ts *testServer) map[string]*httpResult {
	t.Helper()
	out := map[string]*httpResult{}
	for _, lang := range i18n.Languages {
		add := func(name string, r *httpResult) { out[lang+" "+name] = r }
		add("landing", result(ts.get("/"+lang+"?c=test")))
		add("invalid", result(ts.post("/"+lang+"/waitlist", url.Values{"email": {"abc@"}})))
		add("survey", result(ts.post("/"+lang+"/waitlist", signupForm(lang+"@example.com"))))
		add("confirmation", result(ts.post("/"+lang+"/waitlist/survey", url.Values{"skip": {"1"}})))
		add("legal", result(ts.get("/"+lang+"/legal")))
		add("privacy", result(ts.get("/"+lang+"/privacy")))
		add("contact", result(ts.get("/"+lang+"/contact")))
		add("not found", result(ts.get("/"+lang+"/nope")))

		// A signup over the limit per client address (E01-REQ-55).
		limited := newTestServer(t, func(o *Options) { o.SignupLimitPerHour = 1 })
		limited.post("/"+lang+"/waitlist", signupForm("first."+lang+"@example.com"))
		add("limited", result(limited.post("/"+lang+"/waitlist", signupForm("second."+lang+"@example.com"))))
	}
	return out
}

type httpResult struct {
	code    int
	body    string
	header  http.Header
	cookies []*http.Cookie
}

func result(rec *httptest.ResponseRecorder) *httpResult {
	resp := rec.Result()
	body, _ := io.ReadAll(resp.Body)
	return &httpResult{code: resp.StatusCode, body: string(body), header: resp.Header, cookies: resp.Cookies()}
}

// E01-REQ-16, E01-REQ-17: no brand word, only same-origin assets, a strict
// CSP and no cookie other than the title cookie.
func TestPagesHaveNoBrandAndNoThirdParty(t *testing.T) {
	ts := newTestServer(t)
	for name, r := range renderAll(t, ts) {
		lower := strings.ToLower(html.UnescapeString(r.body))
		for _, word := range forbiddenBrandWords {
			if strings.Contains(lower, word) {
				t.Errorf("%s: contains the forbidden word %q", name, word)
			}
		}
		for _, tag := range assetTagPattern.FindAllString(r.body, -1) {
			for _, attr := range assetAttrPattern.FindAllStringSubmatch(tag, -1) {
				u := attr[2]
				if !strings.HasPrefix(u, "/") || strings.HasPrefix(u, "//") {
					t.Errorf("%s: %s points outside the origin: %q", name, tag, u)
				}
			}
		}
		if csp := r.header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") {
			t.Errorf("%s: CSP %q lacks default-src 'self'", name, csp)
		}
		for _, c := range r.cookies {
			if c.Name != titleCookieName {
				t.Errorf("%s: unexpected cookie %q", name, c.Name)
			}
		}
	}

	css := ts.get("/static/styles.css")
	if css.Code != http.StatusOK || !strings.HasPrefix(css.Header().Get("Content-Type"), "text/css") {
		t.Fatalf("stylesheet: status %d, type %q", css.Code, css.Header().Get("Content-Type"))
	}
	cssBody := strings.ToLower(css.Body.String())
	for _, banned := range []string{"@import", "http:", "https:", "data:"} {
		if strings.Contains(cssBody, banned) {
			t.Errorf("stylesheet contains %q: it loads its own pictures and fonts only", banned)
		}
	}
	loaded := cssURLPattern.FindAllStringSubmatch(css.Body.String(), -1)
	if len(loaded) < 20 {
		t.Errorf("the stylesheet loads %d files: the pictures are missing", len(loaded))
	}
	for _, m := range loaded {
		if !stylesheetAssetPattern.MatchString(m[1]) {
			t.Errorf("the stylesheet loads %q, want a versioned picture or font of the Service", m[1])
			continue
		}
		want := "image/png"
		if strings.Contains(m[1], ".woff2") {
			want = "font/woff2"
		}
		if rec := ts.get(m[1]); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != want {
			t.Errorf("GET %s: status %d, type %q, want 200 and %s", m[1], rec.Code, rec.Header().Get("Content-Type"), want)
		}
	}
	for _, word := range forbiddenBrandWords {
		if strings.Contains(cssBody, word) {
			t.Errorf("stylesheet contains the forbidden word %q", word)
		}
	}
}

// E01-REQ-32: language links (current one marked), legal, privacy, contact.
func TestFooter(t *testing.T) {
	ts := newTestServer(t)
	for name, r := range renderAll(t, ts) {
		lang := strings.Fields(name)[0]
		footer := r.body[strings.Index(r.body, `data-section="footer"`):]
		if n := strings.Count(footer, `aria-current="page"`); n != 1 {
			t.Errorf("%s: %d current language links, want 1", name, n)
		}
		current := regexp.MustCompile(`hreflang="([a-z]+)" lang="[a-z]+" aria-current="page"`).FindStringSubmatch(footer)
		if current == nil || current[1] != lang {
			t.Errorf("%s: current language is not marked as %s", name, lang)
		}
		for _, l := range i18n.Languages {
			if !strings.Contains(footer, `hreflang="`+l+`"`) {
				t.Errorf("%s: no link to %s", name, l)
			}
		}
		for _, page := range []string{"legal", "privacy", "contact"} {
			if !strings.Contains(footer, `href="/`+lang+`/`+page) {
				t.Errorf("%s: no %s link", name, page)
			}
		}
	}
	// On an inner page the language links lead to the same page.
	body := ts.get("/fr/privacy?c=test").Body.String()
	if !strings.Contains(body, `href="/en/privacy?c=test"`) {
		t.Error("language links of /fr/privacy should lead to /en/privacy")
	}
}

func TestInfoPages(t *testing.T) {
	ts := newTestServer(t)
	for _, page := range []string{"legal", "privacy", "contact"} {
		rec := ts.get("/es/" + page)
		if rec.Code != http.StatusOK || !strings.Contains(text(rec), ts.cat.T("es", page+".title")) {
			t.Errorf("/es/%s: status %d or title missing", page, rec.Code)
		}
	}
	if !strings.Contains(text(ts.get("/fr/contact")), ts.cat.T("fr", "contact.unavailable")) {
		t.Error("contact page without an address should say it comes soon")
	}
	withEmail := newTestServer(t, func(o *Options) { o.ContactEmail = "hello@syncsave.example" })
	if !strings.Contains(withEmail.get("/fr/contact").Body.String(), `href="mailto:hello@syncsave.example"`) {
		t.Error("contact page should show SYNCSAVE_CONTACT_EMAIL")
	}
}

// AD-19: no HTTP route performs administration.
func TestNoAdminRoute(t *testing.T) {
	ts := newTestServer(t)
	for _, path := range []string{"/admin", "/admin/migrate", "/en/admin", "/fr/admin/migrate"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			rec := ts.do(httptestRequest(method, path))
			if rec.Code != http.StatusNotFound {
				t.Errorf("%s %s: status %d, want 404", method, path, rec.Code)
			}
		}
	}
}

func TestHealthzAndSecurityHeaders(t *testing.T) {
	ts := newTestServer(t)
	rec := ts.get("/healthz")
	if rec.Code != http.StatusOK || rec.Body.String() != "ok\n" {
		t.Errorf("healthz: %d %q", rec.Code, rec.Body.String())
	}
	h := ts.get("/en").Header()
	for name, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Referrer-Policy":        "same-origin",
		"Cache-Control":          "no-store",
	} {
		if got := h.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if !regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(h.Get("X-Request-Id")) {
		t.Errorf("X-Request-Id = %q", h.Get("X-Request-Id"))
	}
}

// A picture or font that changes gets another address, and so does the
// stylesheet; a file that is not embedded stops the Service from starting.
func TestVersionedStylesheet(t *testing.T) {
	address := func(name string) (string, error) {
		if name != "img/a.png" {
			return "", fs.ErrNotExist
		}
		return "/static/img/a.png?v=1", nil
	}
	got, err := versionedStylesheet([]byte("a{background:url(img/a.png) 0 0}b{background:url(img/a.png)}"), address)
	const want = "a{background:url(/static/img/a.png?v=1) 0 0}b{background:url(/static/img/a.png?v=1)}"
	if err != nil || string(got) != want {
		t.Errorf("versionedStylesheet = %q, %v; want %q", got, err, want)
	}
	for _, css := range []string{"a{background:url(https://example.org/a.png)}", "a{background:url(img/missing.png)}"} {
		if _, err := versionedStylesheet([]byte(css), address); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("versionedStylesheet(%q): %v, want an error", css, err)
		}
	}
}

func TestStaticAssets(t *testing.T) {
	ts := newTestServer(t)
	page := ts.get("/en").Body.String()
	css := ts.get("/static/styles.css").Body.String()
	fonts := regexp.MustCompile(`<link rel="preload" href="([^"]+)" as="font"`).FindAllStringSubmatch(page, -1)
	if len(fonts) != len(preloadedFonts) {
		t.Errorf("%d fonts loaded with the page, want %d", len(fonts), len(preloadedFonts))
	}
	for _, m := range fonts {
		if !strings.Contains(css, "url("+m[1]+")") {
			t.Errorf("%s is loaded with the page under an address that the stylesheet does not use", m[1])
		}
	}
	m := regexp.MustCompile(`<link rel="stylesheet" href="(/static/styles\.css\?v=[0-9a-f]{12})">`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("stylesheet link with a content hash missing")
	}
	if rec := ts.get(m[1]); rec.Code != http.StatusOK {
		t.Errorf("GET %s: %d", m[1], rec.Code)
	}
	for _, path := range []string{"/static/", "/static/missing.css"} {
		if rec := ts.get(path); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: status %d, want 404", path, rec.Code)
		}
	}
}

func TestBodyLimit(t *testing.T) {
	ts := newTestServer(t)
	form := signupForm("sam@example.com")
	form.Set("filler", strings.Repeat("x", 20<<10))
	rec := ts.post("/en/waitlist", form)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status %d, want 413", rec.Code)
	}
	if ts.store.createCalls != 0 {
		t.Error("an oversized request must not create a signup")
	}
}

func TestCrossOriginPostIsRejected(t *testing.T) {
	ts := newTestServer(t)
	req := newPost("/en/waitlist", signupForm("sam@example.com"))
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := ts.do(req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("status %d, want 403", rec.Code)
	}
	if ts.store.createCalls != 0 {
		t.Error("a cross-origin post must not create a signup")
	}
}

// Logs are JSON with ts, level, msg, component and request_id, and never
// contain the e-mail address.
func TestAccessLog(t *testing.T) {
	ts := newTestServer(t)
	rec := ts.post("/fr/waitlist?c=test", signupForm("hidden.player@example.com"))
	id := rec.Header().Get("X-Request-Id")

	found := false
	for _, line := range strings.Split(strings.TrimSpace(ts.logs.String()), "\n") {
		if strings.Contains(line, "hidden.player") {
			t.Errorf("log line contains the e-mail address: %s", line)
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("log line is not JSON: %s", line)
		}
		if entry["msg"] != "request" {
			continue
		}
		found = true
		for _, key := range []string{"ts", "level", "msg", "component", "request_id"} {
			if _, ok := entry[key]; !ok {
				t.Errorf("access log lacks %q: %s", key, line)
			}
		}
		if entry["component"] != "web" || entry["request_id"] != id || entry["path"] != "/fr/waitlist" {
			t.Errorf("unexpected access log: %s", line)
		}
		if entry["status"] != float64(http.StatusOK) {
			t.Errorf("status = %v", entry["status"])
		}
	}
	if !found {
		t.Fatal("no access log line")
	}
}

func TestNewRequiresStoreAndCatalog(t *testing.T) {
	cat, err := i18n.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(Options{Catalog: cat}); err == nil {
		t.Error("New without a store: expected an error")
	}
	if _, err := New(Options{Store: newFakeStore()}); err == nil {
		t.Error("New without a catalogue: expected an error")
	}
}

func httptestRequest(method, target string) *http.Request {
	return httptest.NewRequest(method, target, nil)
}

var tagPattern = regexp.MustCompile(`<[^>]*>`)

// html2text drops tags and decodes entities, to search visible text.
func html2text(s string) string {
	return html.UnescapeString(tagPattern.ReplaceAllString(s, " "))
}
