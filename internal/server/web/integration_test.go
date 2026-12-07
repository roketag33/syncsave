package web

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/server/pgtest"
	"github.com/roketag33/syncsave/internal/server/store"
)

// Integration tests: the real store on an embedded Postgres (pgtest).

type dbRow struct {
	Email        string
	Language     string
	TitleVariant string
	Community    *string
	Devices      []string
	Emulators    []string
	Source       *string
	Answered     bool
	// ConsentVersion and ConsentAt prove the consent (E01-REQ-49).
	ConsentVersion string
	ConsentAt      time.Time
	CreatedAt      time.Time
}

type dbServer struct {
	*testServer
	st   *store.Store
	pool *pgxpool.Pool
}

// newDBServer returns a server on a fresh database; configure may change
// its options, the store excepted.
func newDBServer(t *testing.T, configure ...func(*Options)) *dbServer {
	t.Helper()
	dbURL := pgtest.NewDatabase(t)
	ctx := context.Background()
	st, err := store.Open(ctx, dbURL)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(st.Close)
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)

	ts := newTestServer(t, append(configure, func(o *Options) { o.Store = st })...)
	return &dbServer{testServer: ts, st: st, pool: pool}
}

func (s *dbServer) rows(t *testing.T) []dbRow {
	t.Helper()
	rows, err := s.pool.Query(context.Background(), `
		SELECT email, language, title_variant, community, survey_devices, survey_emulators,
		       survey_source, survey_answered_at IS NOT NULL, consent_version, consent_at, created_at
		FROM waitlist_signups ORDER BY created_at, email`)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (dbRow, error) {
		var d dbRow
		err := r.Scan(&d.Email, &d.Language, &d.TitleVariant, &d.Community, &d.Devices, &d.Emulators, &d.Source, &d.Answered,
			&d.ConsentVersion, &d.ConsentAt, &d.CreatedAt)
		return d, err
	})
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	return out
}

// Story verification: open /fr?c=test, sign up, skip the survey, see the
// confirmation; the row carries fr, the title variant and the community.
func TestIntegrationStoryVerify(t *testing.T) {
	s := newDBServer(t)

	page := s.get("/fr?c=test")
	if page.Code != http.StatusOK {
		t.Fatalf("GET /fr?c=test: %d", page.Code)
	}
	variant := pageVariant(t, page)
	cookie := titleCookie(page)

	form := url.Values{"email": {"verify@example.com"}, "consent": {"yes"}, "variant": {variant}, "c": {"test"}}
	survey := s.post("/fr/waitlist", form, cookie)
	if survey.Code != http.StatusOK {
		t.Fatalf("signup: %d\n%s", survey.Code, survey.Body.String())
	}
	token := surveyToken(t, survey)

	confirmation := s.post("/fr/waitlist/survey", url.Values{"token": {token}, "skip": {"1"}, "c": {"test"}})
	if confirmation.Code != http.StatusOK {
		t.Fatalf("skip: %d", confirmation.Code)
	}
	if !strings.Contains(text(confirmation), "Vous êtes sur la liste") {
		t.Error("confirmation not shown")
	}

	rows := s.rows(t)
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(rows))
	}
	r := rows[0]
	if r.Language != "fr" || r.TitleVariant != variant || r.Community == nil || *r.Community != "test" {
		t.Errorf("row = %+v, want fr / %s / test", r, variant)
	}
	if r.Answered {
		t.Error("skip must not write survey answers")
	}
}

// E01-REQ-05, E01-REQ-10
func TestIntegrationSignupStoresContext(t *testing.T) {
	s := newDBServer(t)
	page := s.get("/es?c=Reddit-SD")
	variant := pageVariant(t, page)
	form := url.Values{"email": {"diego@example.com"}, "consent": {"yes"}, "variant": {variant}, "c": {"Reddit-SD"}}
	if rec := s.post("/es/waitlist", form, titleCookie(page)); rec.Code != http.StatusOK {
		t.Fatalf("signup: %d", rec.Code)
	}
	rows := s.rows(t)
	if len(rows) != 1 || rows[0].Language != "es" || rows[0].TitleVariant != variant ||
		rows[0].Community == nil || *rows[0].Community != "reddit-sd" {
		t.Fatalf("rows = %+v", rows)
	}
}

// E01-REQ-07, E01-REQ-08: refused signups leave no row.
func TestIntegrationRefusedSignupsWriteNothing(t *testing.T) {
	s := newDBServer(t)
	if rec := s.post("/en/waitlist", url.Values{"email": {"sam@example.com"}, "variant": {"a"}}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("no consent: %d", rec.Code)
	}
	if rec := s.post("/fr/waitlist", signupForm("abc@")); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("invalid address: %d", rec.Code)
	}
	if rows := s.rows(t); len(rows) != 0 {
		t.Errorf("rows = %+v, want none", rows)
	}
}

// E01-REQ-09: the same address in any case keeps one row and one token.
func TestIntegrationDuplicate(t *testing.T) {
	s := newDBServer(t)
	first := s.post("/en/waitlist", signupForm("Sam@Example.com"))
	second := s.post("/fr/waitlist", signupForm("sam@example.COM"))
	if first.Code != http.StatusOK || second.Code != http.StatusOK {
		t.Fatalf("statuses %d, %d", first.Code, second.Code)
	}
	if surveyToken(t, first) != surveyToken(t, second) {
		t.Error("both requests must get the same survey screen")
	}
	rows := s.rows(t)
	if len(rows) != 1 || rows[0].Email != "Sam@Example.com" || rows[0].Language != "en" {
		t.Errorf("rows = %+v", rows)
	}
}

// E01-REQ-06, E01-REQ-11, E01-REQ-12: answers are stored on the signup, the
// first answers win, skip and unknown tokens write nothing.
func TestIntegrationSurvey(t *testing.T) {
	s := newDBServer(t)

	answered := surveyToken(t, s.post("/en/waitlist", signupForm("a@example.com")))
	skipped := surveyToken(t, s.post("/en/waitlist", signupForm("b@example.com")))

	form := url.Values{"token": {answered}, "devices": {"steam_deck", "linux_pc"}, "emulators": {"dolphin"}, "source": {"a forum"}}
	if rec := s.post("/en/waitlist/survey", form); rec.Code != http.StatusOK {
		t.Fatalf("survey: %d", rec.Code)
	}
	again := url.Values{"token": {answered}, "devices": {"mac"}}
	if rec := s.post("/en/waitlist/survey", again); rec.Code != http.StatusOK {
		t.Fatalf("second survey: %d", rec.Code)
	}
	if rec := s.post("/en/waitlist/survey", url.Values{"token": {skipped}, "skip": {"1"}, "devices": {"mac"}}); rec.Code != http.StatusOK {
		t.Fatalf("skip: %d", rec.Code)
	}
	unknown := url.Values{"token": {"0123456789abcdef0123456789abcdef"}, "devices": {"mac"}}
	if rec := s.post("/en/waitlist/survey", unknown); rec.Code != http.StatusOK {
		t.Fatalf("unknown token: %d", rec.Code)
	}

	rows := s.rows(t)
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(rows))
	}
	byEmail := map[string]dbRow{rows[0].Email: rows[0], rows[1].Email: rows[1]}
	a := byEmail["a@example.com"]
	if !a.Answered || !slices.Equal(a.Devices, []string{"linux_pc", "steam_deck"}) ||
		!slices.Equal(a.Emulators, []string{"dolphin"}) || a.Source == nil || *a.Source != "a forum" {
		t.Errorf("answered row = %+v", a)
	}
	if b := byEmail["b@example.com"]; b.Answered || b.Devices != nil {
		t.Errorf("skipped row = %+v", b)
	}
}

// Every language page renders against the real store wiring.
func TestIntegrationPagesRender(t *testing.T) {
	s := newDBServer(t)
	for _, lang := range i18n.Languages {
		if rec := s.get("/" + lang); rec.Code != http.StatusOK {
			t.Errorf("GET /%s: %d", lang, rec.Code)
		}
	}
}

// E01-REQ-49: each signup keeps the version of the consent text it accepted,
// with consent_at from the clock of the Service; a later text changes no
// existing row, duplicates included.
func TestIntegrationConsentProof(t *testing.T) {
	s := newDBServer(t)
	versionA := ConsentTextVersion(s.cat)
	if rec := s.post("/fr/waitlist", signupForm("first@example.com")); rec.Code != http.StatusOK {
		t.Fatalf("signup: %d", rec.Code)
	}

	catB := editedCatalog(t, "waitlist.consent", appendV2)
	versionB := ConsentTextVersion(catB)
	if versionB == versionA {
		t.Fatal("the edited consent text must give another version")
	}
	b := newTestServer(t, func(o *Options) {
		o.Store = s.st
		o.Catalog = catB
	})
	if rec := b.post("/fr/waitlist", signupForm("FIRST@example.com")); rec.Code != http.StatusOK {
		t.Fatalf("duplicate: %d", rec.Code)
	}
	if rec := b.post("/fr/waitlist", signupForm("second@example.com")); rec.Code != http.StatusOK {
		t.Fatalf("second signup: %d", rec.Code)
	}

	rows := s.rows(t)
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(rows))
	}
	byEmail := map[string]dbRow{rows[0].Email: rows[0], rows[1].Email: rows[1]}
	first, second := byEmail["first@example.com"], byEmail["second@example.com"]
	if first.ConsentVersion != versionA {
		t.Errorf("first row: version %q, want %q (a duplicate changes nothing)", first.ConsentVersion, versionA)
	}
	if second.ConsentVersion != versionB {
		t.Errorf("second row: version %q, want %q", second.ConsentVersion, versionB)
	}
	for _, r := range rows {
		if r.ConsentAt.IsZero() || !r.ConsentAt.Equal(r.CreatedAt) {
			t.Errorf("%s: consent_at %v, created_at %v; want the Service clock for both", r.Email, r.ConsentAt, r.CreatedAt)
		}
	}
}

// E01-REQ-50, E01-REQ-09: the same address twice, in another case, gets the
// same status and body, and keeps one row.
func TestIntegrationDuplicateBodiesAreIdentical(t *testing.T) {
	s := newDBServer(t)
	first := s.post("/en/waitlist", signupForm("Sam@Example.com"))
	second := s.post("/en/waitlist", signupForm("sam@example.COM"))
	if first.Code != http.StatusOK || second.Code != first.Code {
		t.Fatalf("statuses %d and %d", first.Code, second.Code)
	}
	if first.Body.String() != second.Body.String() {
		t.Error("a duplicate must get a body identical to the first answer")
	}
	if rows := s.rows(t); len(rows) != 1 {
		t.Errorf("got %d rows, want 1", len(rows))
	}
}

// E01-REQ-52, E01-REQ-53: a filled honeypot writes no row, and the survey
// sent with its decoy token writes nothing.
func TestIntegrationHoneypotWritesNothing(t *testing.T) {
	s := newDBServer(t)
	form := signupForm("bot@example.com")
	form.Set("website", "https://spam.example")
	rec := s.post("/fr/waitlist", form)
	if rec.Code != http.StatusOK {
		t.Fatalf("honeypot: %d", rec.Code)
	}
	decoy := surveyToken(t, rec)
	survey := s.post("/fr/waitlist/survey", url.Values{"token": {decoy}, "devices": {"mac"}, "source": {"a bot"}})
	if survey.Code != http.StatusOK || !strings.Contains(text(survey), s.cat.T("fr", "confirmation.title")) {
		t.Errorf("survey with a decoy token: %d, want the confirmation", survey.Code)
	}
	if rows := s.rows(t); len(rows) != 0 {
		t.Errorf("rows = %+v, want none", rows)
	}
}

// E01-REQ-54, E01-REQ-55: beyond the limit of one client address, a 429 in
// the page language and no row; another address still signs up.
func TestIntegrationSignupLimit(t *testing.T) {
	s := newDBServer(t, func(o *Options) { o.SignupLimitPerHour = 2 })
	for i := range 2 {
		if rec := s.post("/fr/waitlist", signupForm("player"+strconv.Itoa(i)+"@example.com")); rec.Code != http.StatusOK {
			t.Fatalf("signup %d: %d", i, rec.Code)
		}
	}
	rec := s.post("/es/waitlist", signupForm("third@example.com"))
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("third signup: %d, want 429", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Error("Retry-After missing")
	}
	if !strings.Contains(text(rec), s.cat.T("es", "waitlist.error_limit")) {
		t.Error("the Spanish limit message is missing")
	}
	if rows := s.rows(t); len(rows) != 2 {
		t.Errorf("got %d rows, want 2", len(rows))
	}

	req := newPost("/es/waitlist", signupForm("other.client@example.com"))
	req.RemoteAddr = "198.51.100.7:4000"
	if rec := s.do(req); rec.Code != http.StatusOK {
		t.Errorf("another client address: %d, want 200", rec.Code)
	}
	if rows := s.rows(t); len(rows) != 3 {
		t.Errorf("got %d rows, want 3", len(rows))
	}
}
