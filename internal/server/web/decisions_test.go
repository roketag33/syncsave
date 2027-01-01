package web

// Tests of the story "the page reflects the decisions of 2026-12-07": one
// test per row of its I/O matrix, plus unit tests of the limiter and of the
// client address.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"math"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"
	"unicode"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/web/landing"
)

// switchEmulatorNames must never be named by the page (E01-REQ-34). The same
// list is kept in the tests of the i18n package.
var switchEmulatorNames = []string{"eden", "lichii", "ryujinx", "yuzu", "suyu", "sudachi", "citron", "torzu"}

var (
	asciiSpacePattern    = regexp.MustCompile(`[ \t\r\n\f\v]+`)
	priceCardPattern     = regexp.MustCompile(`(?s)<div class="price-card" data-plan="([a-z]+)">(.*?)</div>`)
	classAttrPattern     = regexp.MustCompile(`class="([^"]+)"`)
	emulatorValuePattern = regexp.MustCompile(`name="emulators" value="([a-z0-9_]+)"`)
	consentInputPattern  = regexp.MustCompile(`<input id="consent"[^>]*>`)
	consentLabelPattern  = regexp.MustCompile(`(?s)<label for="consent">(.*?)</label>`)
	infoSectionPattern   = regexp.MustCompile(`(?s)<section class="info-section">(.*?)</section>`)
	toProvidePattern     = regexp.MustCompile(`<p class="to-provide" data-to-provide="([a-z]+)">`)
	versionPattern       = regexp.MustCompile(`^[0-9a-f]{16}$`)
	cssCommentPattern    = regexp.MustCompile(`(?s)/\*.*?\*/`)
	cssRulePattern       = regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`)
	textSizePattern      = regexp.MustCompile(`^var\(--text-(display|display-long|brand|title|heading|lead|body|meta|input)\)$`)
	hexColourPattern     = regexp.MustCompile(`^#[0-9a-f]{6}$`)
	devicePickPattern    = regexp.MustCompile(`<input class="voyage-pick" type="radio" name="device" id="on-([a-z]+)"( checked)?>`)
	rawKeyPattern        = regexp.MustCompile(`\b(nav|hero|waitlist|problem|steps|safety|conflict|devices|never|pricing|faq|footer)\.[a-z0-9_]+\b`)
	// plainSpaceEuroPattern finds an amount followed by an ordinary space and
	// the euro sign, where a no-break space is due.
	plainSpaceEuroPattern = regexp.MustCompile(`[0-9] €`)
)

// honeypotInput is the hidden field of the signup form (E01-REQ-51).
const honeypotInput = `<input id="website" name="website" type="text" tabindex="-1" autocomplete="off" value="">`

// wordsOf splits s into lower-cased words: runs of Unicode letters and digits.
func wordsOf(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// switchNamesIn returns the Switch emulator names that s holds as words.
func switchNamesIn(s string) []string {
	var found []string
	for _, w := range wordsOf(s) {
		if slices.Contains(switchEmulatorNames, w) {
			found = append(found, w)
		}
	}
	return found
}

// section returns the HTML of a landing section, from its data-section
// marker up to the next one.
func section(t *testing.T, body, name string) string {
	t.Helper()
	marker := `data-section="` + name + `"`
	start := strings.Index(body, marker)
	if start < 0 {
		t.Fatalf("no %s section in the page", name)
	}
	rest := body[start+len(marker):]
	if end := strings.Index(rest, `data-section="`); end >= 0 {
		rest = rest[:end]
	}
	return rest
}

// visible returns the visible text of an HTML fragment: tags dropped,
// entities decoded, runs of ASCII white space collapsed. A no-break space
// (U+00A0) is part of the text and is kept.
func visible(s string) string {
	return strings.TrimSpace(asciiSpacePattern.ReplaceAllString(html2text(s), " "))
}

// priceCards returns the visible text of each price card, by plan.
func priceCards(t *testing.T, body string) map[string]string {
	t.Helper()
	cards := map[string]string{}
	for _, m := range priceCardPattern.FindAllStringSubmatch(section(t, body, "pricing"), -1) {
		cards[m[1]] = visible(m[2])
	}
	if len(cards) != 2 || cards["licence"] == "" || cards["hosted"] == "" {
		t.Fatalf("price cards = %q, want licence and hosted", cards)
	}
	return cards
}

// editedCatalog loads the embedded catalogue with the message key changed
// by edit in every language.
func editedCatalog(t *testing.T, key string, edit func(lang, msg string) string) *i18n.Catalog {
	t.Helper()
	src := i18n.FS()
	fsys := fstest.MapFS{}
	err := fs.WalkDir(src, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(src, path)
		if err != nil {
			return err
		}
		var messages map[string]string
		if err := json.Unmarshal(data, &messages); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if msg, ok := messages[key]; ok {
			lang, _, _ := strings.Cut(path, "/")
			messages[key] = edit(lang, msg)
			if data, err = json.Marshal(messages); err != nil {
				return err
			}
		}
		fsys[path] = &fstest.MapFile{Data: data}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	cat, err := i18n.LoadFS(fsys)
	if err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	return cat
}

func appendV2(_, msg string) string { return msg + " v2" }

func consentChecked(t *testing.T, body string) bool {
	t.Helper()
	input := consentInputPattern.FindString(body)
	if input == "" {
		t.Fatal("no consent box in the page")
	}
	return strings.Contains(input, " checked")
}

// E01-REQ-33, E01-REQ-35: RetroArch, Dolphin, PCSX2, PPSSPP, then the other
// emulators and ports; muOS before KNULLI; no ROCKNIX.
func TestDevicesListEmulatorsInOrder(t *testing.T) {
	ts := newTestServer(t)
	others := map[string]string{
		"en": "other emulators and ports",
		"fr": "d'autres émulateurs et portages",
		"es": "otros emuladores y ports",
	}
	for _, lang := range i18n.Languages {
		body := ts.get("/" + lang).Body.String()
		devices := visible(section(t, body, "devices"))
		last := -1
		for _, name := range []string{"RetroArch", "Dolphin", "PCSX2", "PPSSPP", others[lang]} {
			i := strings.Index(devices, name)
			if i < 0 {
				t.Errorf("%s: devices section lacks %q: %s", lang, name, devices)
				continue
			}
			if i <= last {
				t.Errorf("%s: %q is out of order: %s", lang, name, devices)
			}
			last = i
		}
		muos, knulli := strings.Index(devices, "muOS"), strings.Index(devices, "KNULLI")
		if muos < 0 || knulli < 0 || muos > knulli {
			t.Errorf("%s: muOS must come before KNULLI: %s", lang, devices)
		}
		if strings.Contains(strings.ToLower(html.UnescapeString(body)), "rocknix") {
			t.Errorf("%s: the page still names ROCKNIX", lang)
		}
	}
}

// E01-REQ-34: no Switch emulator in any rendered page, template, stylesheet
// or page catalogue file, as a whole word, case ignored.
func TestPagesNameNoSwitchEmulator(t *testing.T) {
	ts := newTestServer(t)
	for name, r := range renderAll(t, ts) {
		if found := switchNamesIn(html.UnescapeString(r.body)); len(found) > 0 {
			t.Errorf("%s names %v", name, found)
		}
	}
	for dir, fsys := range map[string]fs.FS{"templates": landing.Templates(), "static": landing.Static()} {
		err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := fs.ReadFile(fsys, path)
			if err != nil {
				return err
			}
			if found := switchNamesIn(string(data)); len(found) > 0 {
				t.Errorf("%s/%s names %v", dir, path, found)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, lang := range i18n.Languages {
		for _, file := range []string{"common.json", "landing.json", "download.json"} {
			path := lang + "/" + file
			data, err := fs.ReadFile(i18n.FS(), path)
			if err != nil {
				t.Fatal(err)
			}
			if found := switchNamesIn(string(data)); len(found) > 0 {
				t.Errorf("i18n/%s names %v", path, found)
			}
		}
	}
	if got := switchNamesIn("Eden, RYUJINX; pueden"); !slices.Equal(got, []string{"eden", "ryujinx"}) {
		t.Errorf("switchNamesIn = %v", got)
	}
}

// E01-REQ-36: five emulator choices; duckstation is ignored.
func TestSurveyOffersFiveEmulators(t *testing.T) {
	ts := newTestServer(t)
	want := []string{"retroarch", "dolphin", "pcsx2", "ppsspp", "other"}
	for _, lang := range i18n.Languages {
		rec := ts.post("/"+lang+"/waitlist", signupForm(lang+"@example.com"))
		var got []string
		for _, m := range emulatorValuePattern.FindAllStringSubmatch(rec.Body.String(), -1) {
			got = append(got, m[1])
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: emulator choices = %v, want %v", lang, got, want)
		}
		label := `<label for="emulator-other">` + ts.cat.T(lang, "survey.emulator.other") + `</label>`
		if !strings.Contains(text(rec), label) {
			t.Errorf("%s: the last choice lacks its label %q", lang, label)
		}
	}
	if got := ts.cat.T("fr", "survey.emulator.other"); got != "D'autres émulateurs ou portages" {
		t.Errorf("fr survey.emulator.other = %q", got)
	}

	token := surveyToken(t, ts.post("/fr/waitlist", signupForm("duck@example.com")))
	ts.post("/fr/waitlist/survey", url.Values{"token": {token}, "emulators": {"duckstation", "dolphin"}})
	if got := ts.store.surveys[token]; !slices.Equal(got.Emulators, []string{"dolphin"}) {
		t.Errorf("emulators = %v, want only dolphin", got.Emulators)
	}

	alone := surveyToken(t, ts.post("/fr/waitlist", signupForm("duck.alone@example.com")))
	calls := ts.store.saveCalls
	ts.post("/fr/waitlist/survey", url.Values{"token": {alone}, "emulators": {"duckstation"}})
	if ts.store.saveCalls != calls {
		t.Error("duckstation alone must write nothing")
	}
	if _, ok := ts.store.surveys[alone]; ok {
		t.Error("duckstation alone must not be stored")
	}
}

// E01-REQ-37, E01-REQ-38, E01-REQ-39, E01-REQ-41: two plans at fixed
// amounts, a no-break space between amount and euro sign, the trial and the
// refund under the cards, no lifetime offer.
func TestPricingShowsTwoPlansAtFixedAmounts(t *testing.T) {
	ts := newTestServer(t)
	cases := map[string]struct{ licence, hosted, terms []string }{
		"fr": {
			licence: []string{"Licence", "9\u00a0€ en précommande", "puis 12\u00a0€ au lancement"},
			hosted: []string{
				"Licence avec un an d'hébergement", "21\u00a0€ en précommande", "puis 24\u00a0€ au lancement",
				"Ensuite, 12\u00a0€ par an pour garder l'hébergement.",
			},
			terms: []string{"Essai gratuit de 14 jours au lancement. Précommande remboursable jusqu'à la livraison."},
		},
		"en": {
			licence: []string{"License", "€9 when you preorder", "then €12 at launch"},
			hosted: []string{
				"License with one year of hosting", "€21 when you preorder", "then €24 at launch",
				"After that, €12 a year to keep the hosting.",
			},
			terms: []string{"14-day free trial at launch."},
		},
		"es": {
			licence: []string{"Licencia", "9\u00a0€ en preventa", "luego 12\u00a0€ en el lanzamiento"},
			hosted: []string{
				"Licencia con un año de alojamiento", "21\u00a0€ en preventa", "luego 24\u00a0€ en el lanzamiento",
				"Después, 12\u00a0€ al año para mantener el alojamiento.",
			},
			terms: []string{"Prueba gratuita de 14 días en el lanzamiento."},
		},
	}
	for lang, want := range cases {
		body := ts.get("/" + lang).Body.String()
		cards := priceCards(t, body)
		for _, s := range want.licence {
			if !strings.Contains(cards["licence"], s) {
				t.Errorf("%s: licence card lacks %q: %s", lang, s, cards["licence"])
			}
		}
		for _, s := range want.hosted {
			if !strings.Contains(cards["hosted"], s) {
				t.Errorf("%s: hosted card lacks %q: %s", lang, s, cards["hosted"])
			}
		}
		pricing := visible(section(t, body, "pricing"))
		for _, s := range want.terms {
			if !strings.Contains(pricing, s) {
				t.Errorf("%s: pricing section lacks %q: %s", lang, s, pricing)
			}
		}
		renewal := ts.cat.T(lang, "pricing.renewal", "amount", ts.cat.T(lang, "pricing.amount", "amount", "12"))
		if strings.Contains(cards["licence"], renewal) || !strings.Contains(cards["hosted"], renewal) {
			t.Errorf("%s: only the hosted card has a yearly renewal", lang)
		}
		if plainSpaceEuroPattern.MatchString(pricing) {
			t.Errorf("%s: amounts must use a no-break space before €: %s", lang, pricing)
		}
		lower := strings.ToLower(pricing)
		for _, lifetime := range []string{"à vie", "lifetime", "de por vida", "para siempre"} {
			if strings.Contains(lower, lifetime) {
				t.Errorf("%s: no lifetime offer may be shown: %s", lang, pricing)
			}
		}
	}
	if DefaultPricing != (Pricing{LicencePreorder: 9, LicenceLaunch: 12, HostedPreorder: 21, HostedLaunch: 24, HostedYearly: 12}) {
		t.Errorf("DefaultPricing = %+v", DefaultPricing)
	}
}

// The amounts come from the Service options, not from the catalogue.
func TestPricingComesFromOptions(t *testing.T) {
	ts := newTestServer(t, func(o *Options) {
		o.Pricing = &Pricing{LicencePreorder: 5, LicenceLaunch: 6, HostedPreorder: 7, HostedLaunch: 8, HostedYearly: 3}
	})
	cards := priceCards(t, ts.get("/en").Body.String())
	for plan, want := range map[string][]string{
		"licence": {"€5 when you preorder", "then €6 at launch"},
		"hosted":  {"€7 when you preorder", "then €8 at launch", "€3 a year"},
	} {
		for _, s := range want {
			if !strings.Contains(cards[plan], s) {
				t.Errorf("%s card lacks %q: %s", plan, s, cards[plan])
			}
		}
	}
}

// E01-REQ-40: the same Pricing section for every title variant and
// community.
func TestPricingIsTheSameForEveryone(t *testing.T) {
	ts := newTestServer(t)
	var first string
	for _, target := range []string{"/fr", "/fr?c=test"} {
		for _, variant := range []string{"a", "b"} {
			rec := ts.get(target, &http.Cookie{Name: titleCookieName, Value: variant})
			if got := pageVariant(t, rec); got != variant {
				t.Fatalf("%s with cookie %s shows title %s", target, variant, got)
			}
			got := section(t, rec.Body.String(), "pricing")
			if first == "" {
				first = got
				continue
			}
			if got != first {
				t.Errorf("%s with title %s: Pricing section differs:\n%s\nwant:\n%s", target, variant, got, first)
			}
		}
	}
}

// E01-REQ-42, E01-REQ-43: two cards of the same component, no badge and no
// "recommended"; the hosted card tells the refund of the hosting part.
func TestPricingCardsHaveEqualWeight(t *testing.T) {
	ts := newTestServer(t)
	classes := func(fragment string) []string {
		var out []string
		for _, m := range classAttrPattern.FindAllStringSubmatch(fragment, -1) {
			out = append(out, strings.Fields(m[1])...)
		}
		slices.Sort(out)
		return slices.Compact(out)
	}
	for _, lang := range i18n.Languages {
		body := ts.get("/" + lang).Body.String()
		if n := strings.Count(body, `class="price-card"`); n != 2 {
			t.Errorf("%s: %d price cards, want 2", lang, n)
		}
		pricing := section(t, body, "pricing")
		lower := strings.ToLower(html.UnescapeString(pricing))
		for _, word := range []string{"recommand", "recommend", "recomend", "badge"} {
			if strings.Contains(lower, word) {
				t.Errorf("%s: the Pricing section contains %q", lang, word)
			}
		}
		cards := priceCardPattern.FindAllStringSubmatch(pricing, -1)
		if len(cards) != 2 {
			t.Fatalf("%s: %d price cards in the section", lang, len(cards))
		}
		if a, b := classes(cards[0][2]), classes(cards[1][2]); !slices.Equal(a, b) {
			t.Errorf("%s: the cards use different components: %v and %v", lang, a, b)
		}
		if cards[1][1] != "hosted" || !strings.Contains(visible(cards[1][2]), ts.cat.T(lang, "pricing.hosted_refund")) {
			t.Errorf("%s: the hosted card must tell the refund of the hosting part", lang)
		}
	}
}

// Without open preorders (no provider, story 1.2), no preorder action,
// merchant or payment form.
func TestNoPreorderAction(t *testing.T) {
	ts := newTestServer(t)
	for _, lang := range i18n.Languages {
		body := ts.get("/" + lang).Body.String()
		pricing := section(t, body, "pricing")
		for _, tag := range []string{"<a", "<button", "<form"} {
			if strings.Contains(pricing, tag) {
				t.Errorf("%s: the Pricing section contains %s", lang, tag)
			}
		}
		if n := strings.Count(section(t, body, "hero"), "<form"); n != 1 {
			t.Errorf("%s: the hero has %d forms, want only the waitlist", lang, n)
		}
		if n := strings.Count(body, "<form"); n != 1 {
			t.Errorf("%s: the page has %d forms, want only the waitlist", lang, n)
		}
		lower := strings.ToLower(html.UnescapeString(body))
		for _, word := range []string{"précommander", "paddle", "polar"} {
			if strings.Contains(lower, word) {
				t.Errorf("%s: the page contains %q", lang, word)
			}
		}
	}
}

// E01-REQ-44, E01-REQ-45, E01-REQ-46: storage at launch, later, through the
// Service, export always possible.
func TestStorageTexts(t *testing.T) {
	ts := newTestServer(t)
	body := ts.get("/fr").Body.String()
	licence := priceCards(t, body)["licence"]
	for _, want := range []string{"Nextcloud ou WebDAV au lancement", "Google Drive et Dropbox plus tard"} {
		if !strings.Contains(licence, want) {
			t.Errorf("licence card lacks %q: %s", want, licence)
		}
	}
	faq := visible(section(t, body, "faq"))
	for _, want := range []string{
		"Où sont mes sauvegardes\u00a0?", "Nextcloud", "WebDAV", "Google Drive et Dropbox viendront plus tard",
		"la synchro passe par notre service", "l'export marche toujours",
	} {
		if !strings.Contains(faq, want) {
			t.Errorf("FAQ lacks %q", want)
		}
	}
	for _, lang := range i18n.Languages {
		page := text(ts.get("/" + lang))
		for _, key := range []string{"pricing.licence_body", "faq.storage_q", "faq.storage_a"} {
			if !strings.Contains(page, ts.cat.T(lang, key)) {
				t.Errorf("%s: page lacks %s", lang, key)
			}
		}
	}
}

// E01-REQ-47, E01-REQ-48: an unticked box whose label tells the use and
// links to the privacy page.
func TestConsentBox(t *testing.T) {
	ts := newTestServer(t)
	for _, lang := range i18n.Languages {
		body := ts.get("/" + lang + "?c=test").Body.String()
		if consentChecked(t, body) {
			t.Errorf("%s: the consent box must not be ticked", lang)
		}
		m := consentLabelPattern.FindStringSubmatch(body)
		if m == nil {
			t.Fatalf("%s: no consent label", lang)
		}
		if !strings.Contains(m[1], `<a href="/`+lang+`/privacy?c=test">`) {
			t.Errorf("%s: the consent label must link to the privacy page: %s", lang, m[1])
		}
		if !strings.Contains(html.UnescapeString(m[1]), ts.cat.T(lang, "waitlist.consent")) {
			t.Errorf("%s: the consent label lacks its text: %s", lang, m[1])
		}
		if strings.Contains(body, "form-note") {
			t.Errorf("%s: the privacy note now lives in the label", lang)
		}
	}
	if got := ts.cat.T("fr", "waitlist.consent"); got != "J'accepte que SyncSave garde mon adresse pour m'écrire au lancement." {
		t.Errorf("fr waitlist.consent = %q", got)
	}
}

// E01-REQ-49: the version names the consent text, changes with it only, and
// reaches the store.
func TestConsentTextVersion(t *testing.T) {
	cat, err := i18n.Load()
	if err != nil {
		t.Fatal(err)
	}
	v := ConsentTextVersion(cat)
	if !versionPattern.MatchString(v) {
		t.Fatalf("version %q does not match %s", v, versionPattern)
	}
	if again := ConsentTextVersion(cat); again != v {
		t.Errorf("the version is not stable: %q then %q", v, again)
	}
	for _, key := range []string{"waitlist.consent", "waitlist.privacy_link"} {
		if got := ConsentTextVersion(editedCatalog(t, key, appendV2)); got == v {
			t.Errorf("a change of %s must give a new version", key)
		}
	}
	onlyES := func(lang, msg string) string {
		if lang == "es" {
			return msg + " v2"
		}
		return msg
	}
	if got := ConsentTextVersion(editedCatalog(t, "waitlist.consent", onlyES)); got == v {
		t.Error("a change in one language must give a new version")
	}
	for _, key := range []string{"hero.title_a", "waitlist.error_consent", "privacy.kept_body"} {
		if got := ConsentTextVersion(editedCatalog(t, key, appendV2)); got != v {
			t.Errorf("a change of %s must keep the version", key)
		}
	}

	ts := newTestServer(t)
	ts.post("/fr/waitlist", signupForm("version@example.com"))
	if len(ts.store.signups) != 1 || ts.store.signups[0].ConsentVersion != v {
		t.Errorf("signups = %+v, want the version %s", ts.store.signups, v)
	}
	other := newTestServer(t, func(o *Options) { o.Catalog = editedCatalog(t, "waitlist.consent", appendV2) })
	other.post("/fr/waitlist", signupForm("version@example.com"))
	if len(other.store.signups) != 1 || other.store.signups[0].ConsentVersion == v ||
		!versionPattern.MatchString(other.store.signups[0].ConsentVersion) {
		t.Errorf("another consent text must give another version: %+v", other.store.signups)
	}
}

// E01-REQ-50, E01-REQ-09: a duplicate gets the same status and body, and
// nothing says "already signed up".
func TestDuplicateSignupIsSilent(t *testing.T) {
	ts := newTestServer(t)
	first := ts.post("/fr/waitlist", signupForm("sam@example.com"))
	second := ts.post("/fr/waitlist", signupForm("SAM@Example.COM"))
	if first.Code != http.StatusOK || second.Code != first.Code {
		t.Fatalf("statuses %d and %d", first.Code, second.Code)
	}
	if first.Body.String() != second.Body.String() {
		t.Error("a duplicate must get a body identical to the first answer")
	}
	if len(ts.store.signups) != 1 {
		t.Errorf("store has %d signups, want 1", len(ts.store.signups))
	}
	if strings.Contains(strings.ToLower(text(second)), "déjà") {
		t.Error("the answer must not say the address is already signed up")
	}
}

// E01-REQ-51: the honeypot is off screen, hidden from assistive technology,
// out of the tab order and never filled by the Service.
func TestHoneypotField(t *testing.T) {
	ts := newTestServer(t)
	limited := newTestServer(t, func(o *Options) { o.SignupLimitPerHour = 1 })
	limited.post("/fr/waitlist", signupForm("first@example.com"))
	invalid := url.Values{"email": {"abc@"}, "consent": {"yes"}, "variant": {"a"}, "website": {"filled-by-a-bot"}}
	pages := []struct {
		name string
		rec  *httptest.ResponseRecorder
		code int
	}{
		{"landing", ts.get("/fr"), http.StatusOK},
		{"422", ts.post("/fr/waitlist", invalid), http.StatusUnprocessableEntity},
		{"429", limited.post("/fr/waitlist", signupForm("second@example.com")), http.StatusTooManyRequests},
	}
	want := `<div class="hp-field" aria-hidden="true"><label for="website">` +
		ts.cat.T("fr", "waitlist.honeypot_label") + `</label>` + honeypotInput + `</div>`
	for _, p := range pages {
		if p.rec.Code != p.code {
			t.Errorf("%s: status %d, want %d", p.name, p.rec.Code, p.code)
		}
		body := text(p.rec)
		if !strings.Contains(body, want) {
			t.Errorf("%s: honeypot markup missing, want %s", p.name, want)
		}
		if strings.Contains(body, "filled-by-a-bot") {
			t.Errorf("%s: the honeypot must never be filled again", p.name)
		}
	}

	decls := map[string]string{}
	for _, r := range parseCSS(t) {
		if slices.Contains(r.selectors, ".hp-field") {
			for _, d := range r.decls {
				decls[d[0]] = d[1]
			}
		}
	}
	for name, value := range map[string]string{
		"position": "absolute", "left": "-10000px", "width": "1px", "height": "1px", "overflow": "hidden",
	} {
		if decls[name] != value {
			t.Errorf(".hp-field %s = %q, want %q", name, decls[name], value)
		}
	}
}

// E01-REQ-52, E01-REQ-53: a filled honeypot looks like a success, records
// nothing, does not count towards the limit, and its survey writes nothing.
func TestFilledHoneypotLooksLikeSuccess(t *testing.T) {
	bot := newTestServer(t, func(o *Options) { o.SignupLimitPerHour = 1 })
	human := newTestServer(t)
	form := signupForm("bot@example.com")
	form.Set("website", "https://spam.example")
	decoy := bot.post("/fr/waitlist", form)
	real := human.post("/fr/waitlist", signupForm("bot@example.com"))
	if decoy.Code != http.StatusOK || real.Code != http.StatusOK {
		t.Fatalf("statuses %d and %d, want 200", decoy.Code, real.Code)
	}
	decoyToken, realToken := surveyToken(t, decoy), surveyToken(t, real)
	if strings.Replace(decoy.Body.String(), decoyToken, "TOKEN", 1) != strings.Replace(real.Body.String(), realToken, "TOKEN", 1) {
		t.Error("the answer to a filled honeypot must look like a real signup")
	}
	if bot.store.createCalls != 0 {
		t.Errorf("a filled honeypot reached the store %d times", bot.store.createCalls)
	}

	if rec := bot.post("/fr/waitlist", signupForm("human@example.com")); rec.Code != http.StatusOK {
		t.Errorf("a filled honeypot must not count towards the limit: status %d", rec.Code)
	}
	bot.post("/fr/waitlist/survey", url.Values{"token": {decoyToken}, "devices": {"mac"}})
	if len(bot.store.surveys) != 0 {
		t.Errorf("the survey of a decoy token wrote %v", bot.store.surveys)
	}
	logs := bot.logs.String()
	if !strings.Contains(logs, "waitlist honeypot filled") {
		t.Errorf("the honeypot must be logged: %s", logs)
	}
	if strings.Contains(logs, "bot@example.com") || strings.Contains(logs, "spam.example") {
		t.Error("logs must not contain the posted values")
	}

	plain := url.Values{"email": {"abc@"}, "consent": {"yes"}, "variant": {"a"}}
	trapped := url.Values{"email": {"abc@"}, "consent": {"yes"}, "variant": {"a"}, "website": {"x"}}
	a, b := human.post("/fr/waitlist", plain), human.post("/fr/waitlist", trapped)
	if a.Code != http.StatusUnprocessableEntity || b.Code != a.Code || a.Body.String() != b.Body.String() {
		t.Errorf("an invalid entry gets the same 422 with or without the honeypot: %d and %d", a.Code, b.Code)
	}
}

func TestDecoyToken(t *testing.T) {
	a, b := decoyToken(), decoyToken()
	if !validSurveyToken(a) || !validSurveyToken(b) {
		t.Errorf("decoy tokens %q and %q lack the format of a survey token", a, b)
	}
	if a == b {
		t.Error("decoy tokens must be random")
	}
}

// E01-REQ-54, E01-REQ-55: over the limit, a 429 with Retry-After and the form
// back in the page language; another client address may still sign up.
func TestSignupLimitPerClient(t *testing.T) {
	ts := newTestServer(t, func(o *Options) { o.SignupLimitPerHour = 2 })
	for i := range 2 {
		if rec := ts.post("/fr/waitlist", signupForm(fmt.Sprintf("player%d@example.com", i))); rec.Code != http.StatusOK {
			t.Fatalf("signup %d: status %d", i, rec.Code)
		}
	}
	form := url.Values{"email": {"limited.player@example.com"}, "consent": {"yes"}, "variant": {"b"}}
	rec := ts.post("/es/waitlist", form)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status %d, want 429", rec.Code)
	}
	secs, err := strconv.Atoi(rec.Header().Get("Retry-After"))
	if err != nil || secs < 1 || secs > 3600 {
		t.Errorf("Retry-After = %q, want seconds up to one hour", rec.Header().Get("Retry-After"))
	}
	body := text(rec)
	if !strings.Contains(body, `<p class="field-error" role="alert">`+ts.cat.T("es", "waitlist.error_limit")+`</p>`) {
		t.Error("the Spanish limit message is missing")
	}
	if !strings.Contains(body, `<html lang="es">`) {
		t.Error("the page must stay in Spanish")
	}
	if !strings.Contains(body, `value="limited.player@example.com"`) {
		t.Error("the address must be kept in the form")
	}
	if !consentChecked(t, rec.Body.String()) {
		t.Error("the consent box must stay ticked")
	}
	if pageVariant(t, rec) != "b" {
		t.Error("the page must keep the posted title variant")
	}
	if ts.store.createCalls != 2 {
		t.Errorf("store got %d signups, want 2", ts.store.createCalls)
	}

	req := newPost("/es/waitlist", signupForm("other.client@example.com"))
	req.RemoteAddr = "198.51.100.7:4000"
	if rec := ts.do(req); rec.Code != http.StatusOK {
		t.Errorf("another client address: status %d, want 200", rec.Code)
	}

	logs := ts.logs.String()
	if !strings.Contains(logs, "waitlist signup limit reached") {
		t.Errorf("the limit must be logged: %s", logs)
	}
	for _, secret := range []string{"192.0.2.1", "198.51.100.7", "limited.player", "player0"} {
		if strings.Contains(logs, secret) {
			t.Errorf("logs contain %q", secret)
		}
	}
}

// E01-REQ-54: invalid entries and honeypots do not count; duplicates do.
func TestSignupLimitCountsValidAttemptsOnly(t *testing.T) {
	ts := newTestServer(t, func(o *Options) { o.SignupLimitPerHour = 2 })
	for range 3 {
		if rec := ts.post("/fr/waitlist", signupForm("abc@")); rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid entry: status %d", rec.Code)
		}
	}
	trap := signupForm("bot@example.com")
	trap.Set("website", "x")
	for range 3 {
		if rec := ts.post("/fr/waitlist", trap); rec.Code != http.StatusOK {
			t.Fatalf("honeypot: status %d", rec.Code)
		}
	}
	for range 2 {
		if rec := ts.post("/fr/waitlist", signupForm("same@example.com")); rec.Code != http.StatusOK {
			t.Fatalf("duplicate within the limit: status %d", rec.Code)
		}
	}
	if rec := ts.post("/fr/waitlist", signupForm("SAME@example.com")); rec.Code != http.StatusTooManyRequests {
		t.Errorf("duplicates count towards the limit: status %d, want 429", rec.Code)
	}
}

// E01-REQ-54: X-Forwarded-For is ignored unless the peer is a trusted proxy.
func TestSignupLimitUsesThePeerUnlessTrusted(t *testing.T) {
	post := func(ts *testServer, email, forwarded string) int {
		req := newPost("/en/waitlist", signupForm(email))
		req.Header.Set("X-Forwarded-For", forwarded)
		return ts.do(req).Code
	}
	direct := newTestServer(t, func(o *Options) { o.SignupLimitPerHour = 1 })
	if code := post(direct, "a@example.com", "203.0.113.5"); code != http.StatusOK {
		t.Fatalf("first signup: %d", code)
	}
	if code := post(direct, "b@example.com", "203.0.113.6"); code != http.StatusTooManyRequests {
		t.Errorf("without trusted proxies the header is ignored: status %d, want 429", code)
	}

	proxied := newTestServer(t, func(o *Options) {
		o.SignupLimitPerHour = 1
		o.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
	})
	for i, c := range []struct {
		forwarded string
		want      int
	}{
		{"203.0.113.5", http.StatusOK},
		{"203.0.113.6", http.StatusOK},
		{"203.0.113.5", http.StatusTooManyRequests},
	} {
		if code := post(proxied, fmt.Sprintf("p%d@example.com", i), c.forwarded); code != c.want {
			t.Errorf("behind a trusted proxy, %s: status %d, want %d", c.forwarded, code, c.want)
		}
	}
}

func TestClientIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("2001:db8:ffff::/48")}
	cases := []struct {
		name      string
		remote    string
		forwarded []string
		trusted   []netip.Prefix
		want      string
	}{
		{"untrusted peer ignores the header", "192.0.2.1:1234", []string{"203.0.113.9"}, trusted, "192.0.2.1"},
		{"no trusted proxy ignores the header", "10.0.0.2:5555", []string{"203.0.113.9"}, nil, "10.0.0.2"},
		{"trusted peer", "10.0.0.2:5555", []string{"203.0.113.9"}, trusted, "203.0.113.9"},
		{"right to left, skipping proxies", "10.0.0.2:5555", []string{"198.51.100.1, 203.0.113.9, 10.0.0.3"}, trusted, "203.0.113.9"},
		{"several header values", "10.0.0.2:5555", []string{"198.51.100.1", "203.0.113.9"}, trusted, "203.0.113.9"},
		{"malformed entry", "10.0.0.2:5555", []string{"garbage"}, trusted, "10.0.0.2"},
		{"malformed rightmost entry", "10.0.0.2:5555", []string{"203.0.113.9, garbage"}, trusted, "10.0.0.2"},
		{"missing header", "10.0.0.2:5555", nil, trusted, "10.0.0.2"},
		{"only proxies", "10.0.0.2:5555", []string{"10.0.0.5"}, trusted, "10.0.0.2"},
		{"mapped forwarded address", "10.0.0.2:5555", []string{"::ffff:203.0.113.9"}, trusted, "203.0.113.9"},
		{"IPv6 peer", "[2001:db8::1]:443", nil, nil, "2001:db8::1"},
		{"IPv6 trusted peer", "[2001:db8:ffff::2]:443", []string{"2001:db8:1::7"}, trusted, "2001:db8:1::7"},
		{"mapped peer", "[::ffff:192.0.2.7]:80", nil, nil, "192.0.2.7"},
		{"bare peer", "192.0.2.1", nil, nil, "192.0.2.1"},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodPost, "/en/waitlist", nil)
		req.RemoteAddr = c.remote
		for _, v := range c.forwarded {
			req.Header.Add("X-Forwarded-For", v)
		}
		if got := clientIP(req, c.trusted); got != netip.MustParseAddr(c.want) {
			t.Errorf("%s: clientIP = %v, want %s", c.name, got, c.want)
		}
	}

	req := httptest.NewRequest(http.MethodPost, "/en/waitlist", nil)
	req.RemoteAddr = "not an address"
	if got := clientIP(req, trusted); got.IsValid() {
		t.Errorf("an unreadable peer gives %v, want the zero address", got)
	}
}

func TestClientKey(t *testing.T) {
	cases := map[string]string{
		"192.0.2.1":              "192.0.2.1/32",
		"::ffff:192.0.2.1":       "192.0.2.1/32",
		"2001:db8:1:2:3:4:5:6":   "2001:db8:1:2::/64",
		"2001:db8:1:2:ffff::1":   "2001:db8:1:2::/64",
		"fe80::1%eth0":           "fe80::/64",
		"2001:db8:1:3::1":        "2001:db8:1:3::/64",
		"203.0.113.255":          "203.0.113.255/32",
		"::ffff:203.0.113.255":   "203.0.113.255/32",
		"2001:db8:abcd:12::beef": "2001:db8:abcd:12::/64",
	}
	for in, want := range cases {
		if got := clientKey(netip.MustParseAddr(in)); got != netip.MustParsePrefix(want) {
			t.Errorf("clientKey(%s) = %v, want %s", in, got, want)
		}
	}
	if got := clientKey(netip.Addr{}); got != (netip.Prefix{}) {
		t.Errorf("clientKey(invalid) = %v, want the zero prefix", got)
	}
}

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }
func testKey(addr string) netip.Prefix       { return clientKey(netip.MustParseAddr(addr)) }
func newTestLimiter(limit int) (*signupLimiter, *fakeClock) {
	clock := &fakeClock{t: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)}
	return newSignupLimiter(limit, clock.now), clock
}

func TestLimiterFixedWindow(t *testing.T) {
	l, clock := newTestLimiter(2)
	k := testKey("192.0.2.1")
	for i := range 2 {
		if ok, _, _ := l.allow(k); !ok {
			t.Fatalf("attempt %d refused", i+1)
		}
	}
	if ok, retry, _ := l.allow(k); ok || retry != time.Hour {
		t.Errorf("third attempt: ok %v, retry %v; want refused for 1h", ok, retry)
	}
	clock.advance(30 * time.Minute)
	if ok, retry, _ := l.allow(k); ok || retry != 30*time.Minute {
		t.Errorf("after 30 min: ok %v, retry %v; want refused for 30 min", ok, retry)
	}
	clock.advance(30 * time.Minute)
	if ok, _, _ := l.allow(k); !ok {
		t.Error("a new window must open after one hour")
	}
}

func TestLimiterKeysAreIndependent(t *testing.T) {
	l, _ := newTestLimiter(1)
	a, b := testKey("192.0.2.1"), testKey("192.0.2.2")
	if ok, _, _ := l.allow(a); !ok {
		t.Fatal("a: first attempt refused")
	}
	if ok, _, _ := l.allow(a); ok {
		t.Error("a: second attempt allowed")
	}
	if ok, _, _ := l.allow(b); !ok {
		t.Error("b must not share the counter of a")
	}
	if ok, _, _ := l.allow(testKey("2001:db8:1:2::1")); !ok {
		t.Fatal("IPv6: first attempt refused")
	}
	if ok, _, _ := l.allow(testKey("2001:db8:1:2::ffff")); ok {
		t.Error("two addresses of one IPv6 /64 must share the counter")
	}
}

func TestLimiterSweepsAtMostOncePerMinute(t *testing.T) {
	l, clock := newTestLimiter(5)
	l.allow(testKey("192.0.2.1")) // sweeps, then tracks .1
	clock.advance(59*time.Minute + 30*time.Second)
	l.allow(testKey("192.0.2.2")) // sweeps (.1 still open), then tracks .2
	clock.advance(30 * time.Second)
	l.allow(testKey("192.0.2.3")) // no sweep: the last one is 30 s old
	if n := len(l.entries); n != 3 {
		t.Errorf("tracked %d keys, want 3 before the next sweep", n)
	}
	clock.advance(30 * time.Second)
	l.allow(testKey("192.0.2.3")) // sweeps: .1 expired
	if _, ok := l.entries[testKey("192.0.2.1")]; ok || len(l.entries) != 2 {
		t.Errorf("after the sweep: %d keys, expired key kept: %v", len(l.entries), ok)
	}
}

func TestLimiterFailsClosedWhenFull(t *testing.T) {
	l, clock := newTestLimiter(5)
	l.maxKeys = 2
	l.allow(testKey("192.0.2.1")) // window of .1: 12:00 to 13:00
	clock.advance(10 * time.Minute)
	l.allow(testKey("192.0.2.2")) // window of .2: 12:10 to 13:10
	ok, retry, full := l.allow(testKey("192.0.2.3"))
	if ok || !full || retry != 50*time.Minute {
		t.Errorf("a new key beyond the bound: ok %v, full %v, retry %v; want refused as full until the oldest window ends (50m)", ok, full, retry)
	}
	if ok, _, full := l.allow(testKey("192.0.2.1")); !ok || full {
		t.Error("a tracked key keeps its counter when the limiter is full")
	}
	clock.advance(49*time.Minute + 30*time.Second)
	l.allow(testKey("192.0.2.2")) // 12:59:30, periodic sweep: nothing expired yet
	clock.advance(30 * time.Second)
	// 13:00: the periodic sweep is not due, but the window of .1 has ended.
	if ok, _, full := l.allow(testKey("192.0.2.3")); !ok || full {
		t.Errorf("at the end of the oldest window a new key must get a place: ok %v, full %v", ok, full)
	}
}

// E01-REQ-55: when the table of counters is full, the 429 is logged apart
// from an ordinary limit, so that a fill of the table is visible.
func TestSignupLimiterFullIsLogged(t *testing.T) {
	ts := newTestServer(t, func(o *Options) { o.limiterMaxKeys = 1 })
	if rec := ts.post("/fr/waitlist", signupForm("first@example.com")); rec.Code != http.StatusOK {
		t.Fatalf("first client: status %d, want 200", rec.Code)
	}
	req := newPost("/fr/waitlist", signupForm("second@example.com"))
	req.RemoteAddr = "198.51.100.7:4000"
	rec := ts.do(req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("new client with a full table: status %d, want 429", rec.Code)
	}
	if secs, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || secs < 1 || secs > 3600 {
		t.Errorf("Retry-After = %q, want seconds up to one hour", rec.Header().Get("Retry-After"))
	}
	body := text(rec)
	if !strings.Contains(body, `<p class="field-error" role="alert">`+ts.cat.T("fr", "waitlist.error_busy")+`</p>`) {
		t.Error("a full table must show the busy message, not the per-connection one")
	}
	if strings.Contains(body, ts.cat.T("fr", "waitlist.error_limit")) {
		t.Error("the per-connection message must not blame this connection")
	}
	if rec := ts.post("/fr/waitlist", signupForm("again@example.com")); rec.Code != http.StatusOK {
		t.Errorf("tracked client: status %d, want 200", rec.Code)
	}
	logs := ts.logs.String()
	if !strings.Contains(logs, "waitlist signup limiter full, new client refused") {
		t.Errorf("the full limiter is not logged apart:\n%s", logs)
	}
	if strings.Contains(logs, "waitlist signup limit reached") {
		t.Error("a full table must not be logged as an ordinary limit")
	}
	if strings.Contains(logs, "198.51.100.7") {
		t.Error("logs contain the client address")
	}
	if ts.store.createCalls != 2 {
		t.Errorf("store got %d signups, want 2", ts.store.createCalls)
	}
}

func TestLimiterDefaultLimit(t *testing.T) {
	for _, limit := range []int{0, -3} {
		if l, _ := newTestLimiter(limit); l.limit != DefaultSignupLimitPerHour {
			t.Errorf("limit %d gives %d, want %d", limit, l.limit, DefaultSignupLimitPerHour)
		}
	}
	if DefaultSignupLimitPerHour != 20 {
		t.Errorf("DefaultSignupLimitPerHour = %d, want 20", DefaultSignupLimitPerHour)
	}
}

func TestRetryAfterSeconds(t *testing.T) {
	cases := map[time.Duration]int{
		-time.Second:            1,
		0:                       1,
		time.Nanosecond:         1,
		time.Second:             1,
		time.Second + 1:         2,
		90 * time.Second:        90,
		time.Hour:               3600,
		time.Hour - time.Second: 3599,
	}
	for d, want := range cases {
		if got := retryAfterSeconds(d); got != want {
			t.Errorf("retryAfterSeconds(%v) = %d, want %d", d, got, want)
		}
	}
}

// E01-REQ-56, E01-REQ-17: no script, frame or CAPTCHA, and a same-origin CSP.
func TestPagesHaveNoScriptNorCaptcha(t *testing.T) {
	ts := newTestServer(t)
	for name, r := range renderAll(t, ts) {
		lower := strings.ToLower(r.body)
		for _, banned := range []string{"<script", "<iframe", "captcha", "turnstile"} {
			if strings.Contains(lower, banned) {
				t.Errorf("%s: contains %q", name, banned)
			}
		}
		if csp := r.header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") {
			t.Errorf("%s: CSP %q lacks default-src 'self'", name, csp)
		}
	}
}

// E01-REQ-57: the confirmation says there is no confirmation e-mail to wait
// for.
func TestConfirmationSaysNoEmailToWaitFor(t *testing.T) {
	ts := newTestServer(t)
	for _, lang := range i18n.Languages {
		token := surveyToken(t, ts.post("/"+lang+"/waitlist", signupForm(lang+"@example.com")))
		rec := ts.post("/"+lang+"/waitlist/survey", url.Values{"token": {token}, "skip": {"1"}})
		if !strings.Contains(text(rec), ts.cat.T(lang, "confirmation.next")) {
			t.Errorf("%s: confirmation text missing", lang)
		}
	}
	const fr = "Nous vous écrirons au lancement. Aucun e-mail de confirmation à attendre\u00a0: votre inscription est enregistrée."
	if got := ts.cat.T("fr", "confirmation.next"); got != fr {
		t.Errorf("fr confirmation.next = %q, want %q", got, fr)
	}
}

// E01-REQ-58: the privacy topics, in order, with a link to the contact page.
func TestPrivacyPage(t *testing.T) {
	ts := newTestServer(t)
	topics := []string{"kept", "purpose", "basis", "where", "duration", "rights", "hosted", "reports", "covers", "drive", "payment", "cookie"}
	for _, lang := range i18n.Languages {
		rec := ts.get("/" + lang + "/privacy?c=test")
		sections := infoSectionPattern.FindAllStringSubmatch(rec.Body.String(), -1)
		if len(sections) != len(topics) {
			t.Fatalf("%s: %d privacy sections, want %d", lang, len(sections), len(topics))
		}
		for i, topic := range topics {
			if got := visible(sections[i][1]); !strings.HasPrefix(got, ts.cat.T(lang, "privacy."+topic+"_title")) {
				t.Errorf("%s: section %d is %q, want the %s topic", lang, i+1, got, topic)
			}
		}
		if !strings.Contains(sections[5][1], `<a href="/`+lang+`/contact?c=test">`) {
			t.Errorf("%s: the rights section must link to the contact page", lang)
		}
		page := text(rec)
		for _, key := range []string{"privacy.intro", "privacy.kept_ip", "privacy.where_body", "privacy.reports_body", "privacy.covers_body", "privacy.payment_body"} {
			if !strings.Contains(page, ts.cat.T(lang, key)) {
				t.Errorf("%s: privacy page lacks %s", lang, key)
			}
		}
	}
	fr := visible(ts.get("/fr/privacy").Body.String())
	for _, want := range []string{
		"version du texte de consentement", "La liste d'attente n'enregistre jamais votre adresse IP", "Votre consentement",
		"roketlab", "Aucun tiers", "relais d'e-mail", "avant le premier envoi", "12 mois",
		"sur simple demande", "90 jours", "Désactivés par défaut", "chez le marchand",
	} {
		if !strings.Contains(fr, want) {
			t.Errorf("fr privacy page lacks %q", want)
		}
	}
}

func toProvide(body string) []string {
	var out []string
	for _, m := range toProvidePattern.FindAllStringSubmatch(body, -1) {
		out = append(out, m[1])
	}
	return out
}

// E01-REQ-59: publisher, contact and host come from the configuration, or
// stay marked as to be provided; nothing is invented.
func TestLegalNotice(t *testing.T) {
	empty := newTestServer(t)
	for _, lang := range i18n.Languages {
		rec := empty.get("/" + lang + "/legal")
		if got := toProvide(rec.Body.String()); !slices.Equal(got, []string{"publisher", "contact", "host"}) {
			t.Errorf("%s: to-provide entries = %v", lang, got)
		}
		page := text(rec)
		for _, key := range []string{
			"legal.to_provide_publisher", "legal.to_provide_contact", "legal.to_provide_host",
			"legal.host_body", "legal.project", "legal.no_affiliation",
		} {
			if !strings.Contains(page, empty.cat.T(lang, key)) {
				t.Errorf("%s: legal page lacks %s", lang, key)
			}
		}
	}
	fr := text(empty.get("/fr/legal"))
	for _, want := range []string{
		"À fournir\u00a0: nom ou raison sociale de l'éditeur",
		"À fournir\u00a0: adresse de contact de l'éditeur",
		"À fournir\u00a0: coordonnées de l'hébergeur",
	} {
		if !strings.Contains(fr, want) {
			t.Errorf("fr legal page lacks %q", want)
		}
	}

	full := newTestServer(t, func(o *Options) {
		o.PublisherName = "Publisher Name Example"
		o.ContactEmail = "hello@syncsave.example"
		o.HostingProvider = "Hosting Provider Example, 1 Example Street"
	})
	body := full.get("/fr/legal").Body.String()
	if got := toProvide(body); len(got) != 0 {
		t.Errorf("all values given: to-provide entries = %v", got)
	}
	if !strings.Contains(body, `<a href="mailto:hello@syncsave.example">hello@syncsave.example</a>`) {
		t.Error("the contact must be a mailto link")
	}
	for _, want := range []string{"Publisher Name Example", "Hosting Provider Example, 1 Example Street"} {
		if !strings.Contains(body, want) {
			t.Errorf("legal page lacks %q", want)
		}
	}

	one := newTestServer(t, func(o *Options) { o.PublisherName = "Publisher Name Example" })
	if got := toProvide(one.get("/en/legal").Body.String()); !slices.Equal(got, []string{"contact", "host"}) {
		t.Errorf("only the publisher given: to-provide entries = %v", got)
	}
}

type cssRule struct {
	selectors []string
	decls     [][2]string // name, value
}

// parseCSS reads the flat rules of the stylesheet, media queries included.
func parseCSS(t *testing.T) []cssRule {
	t.Helper()
	data, err := fs.ReadFile(landing.Static(), "styles.css")
	if err != nil {
		t.Fatal(err)
	}
	src := cssCommentPattern.ReplaceAllString(string(data), "")
	var rules []cssRule
	for _, m := range cssRulePattern.FindAllStringSubmatch(src, -1) {
		var r cssRule
		for _, s := range strings.Split(m[1], ",") {
			r.selectors = append(r.selectors, strings.TrimSpace(s))
		}
		for _, d := range strings.Split(m[2], ";") {
			name, value, ok := strings.Cut(d, ":")
			if !ok {
				continue
			}
			r.decls = append(r.decls, [2]string{strings.TrimSpace(name), strings.TrimSpace(value)})
		}
		rules = append(rules, r)
	}
	if len(rules) < 20 {
		t.Fatalf("parsed only %d CSS rules", len(rules))
	}
	return rules
}

// siteTextSizes are the text sizes of the "Site" section of DESIGN.md, from
// the narrowest screen to the widest. Those of the pixel face are whole or
// half multiples of its grid of 27 pixels.
var siteTextSizes = map[string][]string{
	"--text-display":      {"54px", "81px", "108px", "135px"},
	"--text-display-long": {"54px", "81px", "108px"},
	"--text-brand":        {"40.5px", "54px"},
	"--text-title":        {"54px"},
	"--text-heading":      {"27px"},
	"--text-lead":         {"22px", "24px"},
	"--text-body":         {"19px"},
	"--text-meta":         {"17px"},
	"--text-input":        {"19px"},
}

// E01-REQ-60, E01-REQ-61: every text size is a token of DESIGN.md; text
// fields alone use the input size, at least 16px; no inline style.
func TestTypographyFollowsTheScale(t *testing.T) {
	rules := parseCSS(t)
	tokens := map[string][]string{}
	inputRule := false
	for _, r := range rules {
		fontAt, inputSizeAt := -1, -1
		for i, d := range r.decls {
			name, value := d[0], d[1]
			if strings.HasPrefix(name, "--text-") {
				tokens[name] = append(tokens[name], value)
			}
			switch name {
			case "font-size":
				if !textSizePattern.MatchString(value) {
					t.Errorf("%v: font-size %q is not a text token", r.selectors, value)
				}
			case "font":
				if value != "inherit" {
					t.Errorf("%v: font shorthand %q may set a size", r.selectors, value)
				}
				fontAt = i
			}
			if strings.Contains(value, "var(--text-input)") {
				inputSizeAt = i
				for _, sel := range r.selectors {
					if !strings.HasPrefix(sel, "input") {
						t.Errorf("--text-input is used by %q, which is not a text field", sel)
					}
				}
			}
		}
		if slices.Contains(r.selectors, `input[type="email"]`) && slices.Contains(r.selectors, `input[type="text"]`) &&
			inputSizeAt >= 0 && fontAt < inputSizeAt {
			inputRule = true
		}
	}
	for name, sizes := range siteTextSizes {
		if !slices.Equal(tokens[name], sizes) {
			t.Errorf("%s = %q, want %q", name, tokens[name], sizes)
		}
	}
	if len(tokens) != len(siteTextSizes) {
		t.Errorf("text tokens = %v, want those of DESIGN.md only", tokens)
	}
	for _, size := range tokens["--text-input"] {
		if px, err := strconv.Atoi(strings.TrimSuffix(size, "px")); err != nil || px < 16 {
			t.Errorf("--text-input = %q, want at least 16px", size)
		}
	}
	if !inputRule {
		t.Error("e-mail and text fields must set font-size: var(--text-input) after font: inherit")
	}

	err := fs.WalkDir(landing.Templates(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(landing.Templates(), path)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "style=") {
			t.Errorf("%s has an inline style", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// luminance is the relative luminance of a #rrggbb colour (WCAG 2).
func luminance(t *testing.T, colour string) float64 {
	t.Helper()
	if !hexColourPattern.MatchString(colour) {
		t.Fatalf("%q is not a #rrggbb colour", colour)
	}
	var sum float64
	for i, weight := range []float64{0.2126, 0.7152, 0.0722} {
		v, err := strconv.ParseUint(colour[1+2*i:3+2*i], 16, 8)
		if err != nil {
			t.Fatal(err)
		}
		c := float64(v) / 255
		if c <= 0.04045 {
			c /= 12.92
		} else {
			c = math.Pow((c+0.055)/1.055, 2.4)
		}
		sum += weight * c
	}
	return sum
}

// The contrasts that DESIGN.md states for the site: 4.5:1 at least for any
// text, 3:1 for the rim of a board.
func TestColoursAreReadable(t *testing.T) {
	colours := map[string]string{}
	for _, r := range parseCSS(t) {
		if !slices.Contains(r.selectors, ":root") {
			continue
		}
		for _, d := range r.decls {
			if hexColourPattern.MatchString(d[1]) {
				colours[d[0]] = d[1]
			}
		}
	}
	for _, c := range []struct {
		text, ground string
		least        float64
	}{
		{"--snow", "--night", 12}, {"--snow", "--deep", 12}, {"--snow", "--board", 12}, {"--snow", "--slot", 12},
		{"--mist", "--deep", 7}, {"--mist", "--board", 7}, {"--mist", "--slot", 7},
		{"--ink", "--ember", 4.5}, {"--ink", "--field", 12},
		{"--save", "--board", 7}, {"--error", "--night", 7}, {"--error", "--deep", 7}, {"--missing", "--deep", 7},
		{"--rim", "--board", 3},
	} {
		a, b := luminance(t, colours[c.text]), luminance(t, colours[c.ground])
		if ratio := (max(a, b) + 0.05) / (min(a, b) + 0.05); ratio < c.least {
			t.Errorf("%s on %s: contrast %.1f, want %.1f at least", c.text, c.ground, ratio, c.least)
		}
	}
}

// The fonts are served with their licence, and are the files it names.
func TestFontsCarryTheirLicence(t *testing.T) {
	assets := landing.Static()
	notice, err := fs.ReadFile(assets, "fonts/NOTICE.txt")
	if err != nil {
		t.Fatal(err)
	}
	fonts, err := fs.Glob(assets, "fonts/*.woff2")
	if err != nil || len(fonts) == 0 {
		t.Fatalf("no font: %v", err)
	}
	for _, font := range fonts {
		data, err := fs.ReadFile(assets, font)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		if !strings.Contains(string(notice), strings.TrimPrefix(font, "fonts/")) || !strings.Contains(string(notice), hex.EncodeToString(sum[:])) {
			t.Errorf("NOTICE.txt does not name %s with its digest", font)
		}
	}
	for _, licence := range []string{"fonts/OFL-jersey-15.txt", "fonts/OFL-alegreya-sans.txt"} {
		data, err := fs.ReadFile(assets, licence)
		if err != nil || !strings.Contains(string(data), "SIL OPEN FONT LICENSE Version 1.1") {
			t.Errorf("%s: not the licence (%v)", licence, err)
		}
	}
}

// The journey of the hero: three devices to choose from, the PC first, each
// one a radio button outside the signup form, with its words in the language
// of the page.
func TestHeroJourney(t *testing.T) {
	ts := newTestServer(t)
	for _, lang := range i18n.Languages {
		page := ts.get("/" + lang).Body.String()
		hero := section(t, page, "hero")
		var ids []string
		for _, m := range devicePickPattern.FindAllStringSubmatch(hero, -1) {
			ids = append(ids, m[1])
			if checked := m[2] != ""; checked != (m[1] == "pc") {
				t.Errorf("%s: the device %s: checked %v", lang, m[1], checked)
			}
			if n := strings.Count(hero, `for="on-`+m[1]+`"`); n != 3 {
				t.Errorf("%s: %d labels for the device %s, want its screen, its plate and its key", lang, n, m[1])
			}
		}
		if !slices.Equal(ids, []string{"pc", "deck", "handheld"}) {
			t.Errorf("%s: devices = %v", lang, ids)
		}
		if strings.Index(hero, "</form>") > strings.Index(hero, "voyage-pick") {
			t.Errorf("%s: the devices must stay out of the signup form", lang)
		}
		text, played := visible(hero), ts.cat.T(lang, "hero.time")
		for _, want := range []string{
			ts.cat.T(lang, "hero.pc_when"), ts.cat.T(lang, "hero.deck_when"), ts.cat.T(lang, "hero.handheld_when"),
			ts.cat.T(lang, "hero.take"), ts.cat.T(lang, "hero.here", "time", played), ts.cat.T(lang, "hero.resumed", "time", played),
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: the hero lacks %q", lang, want)
			}
		}
		if raw := rawKeyPattern.FindAllString(html2text(page), -1); len(raw) > 0 {
			t.Errorf("%s: messages without a text: %v", lang, raw)
		}
	}
}

// INV-1, INV-2, E01-REQ-15: "never synced" is its own section, before and
// outside the FAQ, in every language.
func TestNeverSyncedSectionInEveryLanguage(t *testing.T) {
	ts := newTestServer(t)
	for _, lang := range i18n.Languages {
		body := ts.get("/" + lang).Body.String()
		never := strings.Index(body, `data-section="never-synced"`)
		faq := strings.Index(body, `data-section="faq"`)
		if never < 0 || faq < 0 || never > faq {
			t.Fatalf("%s: never-synced at %d, FAQ at %d", lang, never, faq)
		}
		if strings.Contains(visible(section(t, body, "faq")), ts.cat.T(lang, "never.title")) {
			t.Errorf("%s: the never-synced block must not be inside the FAQ", lang)
		}
		block := visible(section(t, body, "never-synced"))
		for _, key := range []string{"never.title", "never.games", "never.bios", "never.keys", "never.firmware"} {
			if !strings.Contains(block, ts.cat.T(lang, key)) {
				t.Errorf("%s: never-synced section lacks %s", lang, key)
			}
		}
	}
}

func TestNewRejectsInvalidPricingAndProxies(t *testing.T) {
	cat, err := i18n.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, edit := range []func(*Pricing){
		func(p *Pricing) { p.LicencePreorder = 0 },
		func(p *Pricing) { p.LicenceLaunch = -12 },
		func(p *Pricing) { p.HostedPreorder = 0 },
		func(p *Pricing) { p.HostedLaunch = 0 },
		func(p *Pricing) { p.HostedYearly = 0 },
	} {
		p := DefaultPricing
		edit(&p)
		if _, err := New(Options{Store: newFakeStore(), Catalog: cat, Pricing: &p}); err == nil {
			t.Errorf("New accepted the pricing %+v", p)
		}
	}
	if _, err := New(Options{Store: newFakeStore(), Catalog: cat, TrustedProxies: []netip.Prefix{{}}}); err == nil {
		t.Error("New accepted an invalid trusted proxy prefix")
	}
	if _, err := New(Options{Store: newFakeStore(), Catalog: cat}); err != nil {
		t.Errorf("New with the default pricing: %v", err)
	}
}
