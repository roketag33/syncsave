package web

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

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
}

type dbServer struct {
	*testServer
	pool *pgxpool.Pool
}

func newDBServer(t *testing.T) *dbServer {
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

	ts := newTestServer(t, func(o *Options) { o.Store = st })
	return &dbServer{testServer: ts, pool: pool}
}

func (s *dbServer) rows(t *testing.T) []dbRow {
	t.Helper()
	rows, err := s.pool.Query(context.Background(), `
		SELECT email, language, title_variant, community, survey_devices, survey_emulators,
		       survey_source, survey_answered_at IS NOT NULL
		FROM waitlist_signups ORDER BY created_at, email`)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (dbRow, error) {
		var d dbRow
		err := r.Scan(&d.Email, &d.Language, &d.TitleVariant, &d.Community, &d.Devices, &d.Emulators, &d.Source, &d.Answered)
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
