package store_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roketag33/syncsave/internal/server/pgtest"
	"github.com/roketag33/syncsave/internal/server/store"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

var tokenPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// testConsentVersion is a valid consent text version (E01-REQ-49).
const testConsentVersion = "0123456789abcdef"

type signupRow struct {
	ID             string
	Email          string
	Language       string
	TitleVariant   string
	Community      *string
	ConsentAt      time.Time
	ConsentVersion string
	CreatedAt      time.Time
	Token          string
	Devices        []string
	Emulators      []string
	Source         *string
	AnsweredAt     *time.Time
}

func setup(t *testing.T) (*store.Store, *pgxpool.Pool) {
	t.Helper()
	url := pgtest.NewDatabase(t)
	ctx := context.Background()
	st, err := store.Open(ctx, url)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(st.Close)
	if err := st.Ping(ctx); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)
	return st, pool
}

func readSignups(t *testing.T, pool *pgxpool.Pool) []signupRow {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT id::text, email, language, title_variant, community, consent_at, consent_version, created_at,
		       survey_token, survey_devices, survey_emulators, survey_source, survey_answered_at
		FROM waitlist_signups ORDER BY created_at`)
	if err != nil {
		t.Fatalf("query signups: %v", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (signupRow, error) {
		var s signupRow
		err := r.Scan(&s.ID, &s.Email, &s.Language, &s.TitleVariant, &s.Community, &s.ConsentAt, &s.ConsentVersion, &s.CreatedAt,
			&s.Token, &s.Devices, &s.Emulators, &s.Source, &s.AnsweredAt)
		return s, err
	})
	if err != nil {
		t.Fatalf("scan signups: %v", err)
	}
	return out
}

// E01-REQ-06, E01-REQ-10
func TestCreateSignupStoresContext(t *testing.T) {
	st, pool := setup(t)
	before := time.Now().Add(-time.Second)

	token, created, err := st.CreateSignup(context.Background(), store.NewSignup{
		Email: "sam@example.com", Language: "es", TitleVariant: "b", Community: "reddit-sd",
		ConsentVersion: testConsentVersion,
	})
	if err != nil {
		t.Fatalf("CreateSignup: %v", err)
	}
	if !created {
		t.Error("created = false for a new address")
	}
	if !tokenPattern.MatchString(token) {
		t.Errorf("token %q is not 128-bit hex", token)
	}

	rows := readSignups(t, pool)
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(rows))
	}
	r := rows[0]
	if r.Email != "sam@example.com" || r.Language != "es" || r.TitleVariant != "b" {
		t.Errorf("unexpected row: %+v", r)
	}
	if r.Community == nil || *r.Community != "reddit-sd" {
		t.Errorf("community = %v, want reddit-sd", r.Community)
	}
	if r.Token != token {
		t.Errorf("stored token %q, returned %q", r.Token, token)
	}
	id, err := uuid.Parse(r.ID)
	if err != nil || id.Version() != 7 {
		t.Errorf("id %q is not a UUIDv7 (err %v)", r.ID, err)
	}
	if r.CreatedAt.Before(before) || r.CreatedAt.After(time.Now().Add(time.Second)) {
		t.Errorf("created_at %v is not the Service clock", r.CreatedAt)
	}
	if !r.ConsentAt.Equal(r.CreatedAt) {
		t.Errorf("consent_at %v differs from created_at %v", r.ConsentAt, r.CreatedAt)
	}
	if r.ConsentVersion != testConsentVersion {
		t.Errorf("consent_version = %q, want %q", r.ConsentVersion, testConsentVersion)
	}
	if r.Devices != nil || r.Emulators != nil || r.Source != nil || r.AnsweredAt != nil {
		t.Errorf("survey columns should be empty before the survey: %+v", r)
	}
}

func TestCreateSignupWithoutCommunityStoresNull(t *testing.T) {
	st, pool := setup(t)
	if _, _, err := st.CreateSignup(context.Background(), store.NewSignup{
		Email: "a@example.org", Language: "en", TitleVariant: "a",
		ConsentVersion: testConsentVersion,
	}); err != nil {
		t.Fatalf("CreateSignup: %v", err)
	}
	rows := readSignups(t, pool)
	if len(rows) != 1 || rows[0].Community != nil {
		t.Fatalf("community should be NULL: %+v", rows)
	}
}

// E01-REQ-09
func TestCreateSignupDuplicateKeepsOneRow(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()

	first, created, err := st.CreateSignup(ctx, store.NewSignup{Email: "Sam@Example.com", Language: "fr", TitleVariant: "a", ConsentVersion: testConsentVersion})
	if err != nil || !created {
		t.Fatalf("first CreateSignup: created=%v err=%v", created, err)
	}
	second, created, err := st.CreateSignup(ctx, store.NewSignup{Email: "sam@example.COM", Language: "en", TitleVariant: "b", Community: "other", ConsentVersion: testConsentVersion})
	if err != nil {
		t.Fatalf("second CreateSignup: %v", err)
	}
	if created {
		t.Error("created = true for an address already on the list")
	}
	if second != first {
		t.Errorf("duplicate got token %q, want the existing %q", second, first)
	}

	rows := readSignups(t, pool)
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(rows))
	}
	if rows[0].Email != "Sam@Example.com" || rows[0].Language != "fr" || rows[0].Community != nil {
		t.Errorf("the first signup must be kept unchanged: %+v", rows[0])
	}
}

func TestCreateSignupConcurrentDuplicates(t *testing.T) {
	st, pool := setup(t)
	var wg sync.WaitGroup
	tokens := make([]string, 8)
	errs := make([]error, 8)
	for i := range tokens {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tokens[i], _, errs[i] = st.CreateSignup(context.Background(), store.NewSignup{
				Email: "race@example.com", Language: "en", TitleVariant: "a",
				ConsentVersion: testConsentVersion,
			})
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("CreateSignup %d: %v", i, err)
		}
		if tokens[i] != tokens[0] {
			t.Errorf("token %d = %q, want %q", i, tokens[i], tokens[0])
		}
	}
	if n := len(readSignups(t, pool)); n != 1 {
		t.Fatalf("got %d rows, want 1", n)
	}
}

func TestDatabaseRejectsInvalidValues(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	bad := []store.NewSignup{
		{Email: "a@example.com", Language: "de", TitleVariant: "a", ConsentVersion: testConsentVersion},
		{Email: "b@example.com", Language: "en", TitleVariant: "c", ConsentVersion: testConsentVersion},
		{Email: "c@example.com", Language: "en", TitleVariant: "a", Community: "Not Normalised", ConsentVersion: testConsentVersion},
	}
	for _, in := range bad {
		if _, _, err := st.CreateSignup(ctx, in); err == nil {
			t.Errorf("%+v: expected a constraint error", in)
		}
	}
}

// E01-REQ-49: the version of the accepted consent text is kept; a duplicate
// signup with another version changes nothing.
func TestCreateSignupKeepsConsentVersion(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	if _, _, err := st.CreateSignup(ctx, store.NewSignup{
		Email: "proof@example.com", Language: "fr", TitleVariant: "a", ConsentVersion: "aaaa1111bbbb2222",
	}); err != nil {
		t.Fatalf("CreateSignup: %v", err)
	}
	_, created, err := st.CreateSignup(ctx, store.NewSignup{
		Email: "PROOF@example.com", Language: "en", TitleVariant: "b", ConsentVersion: "cccc3333dddd4444",
	})
	if err != nil || created {
		t.Fatalf("duplicate CreateSignup: created=%v err=%v", created, err)
	}
	rows := readSignups(t, pool)
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(rows))
	}
	if rows[0].ConsentVersion != "aaaa1111bbbb2222" {
		t.Errorf("consent_version = %q: a duplicate must not change the first proof", rows[0].ConsentVersion)
	}
	if !rows[0].ConsentAt.Equal(rows[0].CreatedAt) {
		t.Errorf("consent_at %v differs from created_at %v", rows[0].ConsentAt, rows[0].CreatedAt)
	}
}

// E01-REQ-49: the consent version is required and checked by the database.
func TestDatabaseRejectsBadConsentVersion(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	for i, version := range []string{"", "Not-Lower", "has space", "under_score", strings.Repeat("a", 65)} {
		in := store.NewSignup{Email: fmt.Sprintf("v%d@example.com", i), Language: "en", TitleVariant: "a", ConsentVersion: version}
		if _, _, err := st.CreateSignup(ctx, in); err == nil {
			t.Errorf("consent version %q: expected a constraint error", version)
		}
	}
	if _, _, err := st.CreateSignup(ctx, store.NewSignup{
		Email: "max@example.com", Language: "en", TitleVariant: "a", ConsentVersion: strings.Repeat("a", 64),
	}); err != nil {
		t.Errorf("a 64-character version must be accepted: %v", err)
	}

	// An insert that names no version, as an older image of the Service does
	// after a rollback, gets 'unversioned'.
	if _, err := pool.Exec(ctx, `
		INSERT INTO waitlist_signups (id, email, language, title_variant, consent_at, created_at, survey_token)
		VALUES ($1, 'raw@example.com', 'en', 'a', now(), now(), 'ffffffffffffffffffffffffffffffff')`,
		uuid.Must(uuid.NewV7()).String()); err != nil {
		t.Fatalf("an insert without consent_version must be accepted: %v", err)
	}
	rows := readSignups(t, pool)
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want the valid one and the raw one", len(rows))
	}
	for _, r := range rows {
		if r.Email == "raw@example.com" && r.ConsentVersion != "unversioned" {
			t.Errorf("raw insert: consent_version = %q, want 'unversioned'", r.ConsentVersion)
		}
	}
}

// E01-REQ-49: on a database of story 1.1, migration 0003 gives the existing
// signups the version 'unversioned', and an insert of the story 1.1 Service
// (no version named) still works, so that a rollback keeps the page up.
func TestMigrationMarksExistingSignupsUnversioned(t *testing.T) {
	_, pool := setup(t)
	ctx := context.Background()
	waitlist, err := os.ReadFile("migrations/0001_waitlist.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"); err != nil {
		t.Fatalf("reset schema: %v", err)
	}
	if _, err := pool.Exec(ctx, string(waitlist)); err != nil {
		t.Fatalf("apply 0001: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		CREATE TABLE schema_migrations (version integer PRIMARY KEY, name text NOT NULL, applied_at timestamptz NOT NULL);
		INSERT INTO schema_migrations (version, name, applied_at) VALUES (1, 'waitlist', now());
		INSERT INTO waitlist_signups (id, email, language, title_variant, consent_at, created_at, survey_token)
		VALUES ('0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b', 'early@example.com', 'fr', 'a', now(), now(), 'eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee');`); err != nil {
		t.Fatalf("seed a story 1.1 database: %v", err)
	}

	if err := store.Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	rows := readSignups(t, pool)
	if len(rows) != 1 || rows[0].ConsentVersion != "unversioned" {
		t.Fatalf("rows = %+v, want one row with consent_version 'unversioned'", rows)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO waitlist_signups (id, email, language, title_variant, consent_at, created_at, survey_token)
		VALUES ($1, 'late@example.com', 'en', 'b', now(), now(), 'dddddddddddddddddddddddddddddddd')`,
		uuid.Must(uuid.NewV7()).String()); err != nil {
		t.Fatalf("after 0003, an insert of the story 1.1 Service must still work: %v", err)
	}
	if rows := readSignups(t, pool); len(rows) != 2 || rows[1].ConsentVersion != "unversioned" {
		t.Errorf("rows = %+v, want the late signup marked 'unversioned'", rows)
	}
}

// E01-REQ-12
func TestSaveSurveyFirstWriteWins(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	token, _, err := st.CreateSignup(ctx, store.NewSignup{Email: "inès@example.fr", Language: "fr", TitleVariant: "a", ConsentVersion: testConsentVersion})
	if err != nil {
		t.Fatalf("CreateSignup: %v", err)
	}

	saved, err := st.SaveSurvey(ctx, token, store.SurveyAnswers{
		Devices:   []string{"windows_pc", "linux_handheld"},
		Emulators: []string{"retroarch"},
		Source:    "un fil de discussion",
	})
	if err != nil || !saved {
		t.Fatalf("SaveSurvey: saved=%v err=%v", saved, err)
	}
	saved, err = st.SaveSurvey(ctx, token, store.SurveyAnswers{Devices: []string{"mac"}})
	if err != nil {
		t.Fatalf("second SaveSurvey: %v", err)
	}
	if saved {
		t.Error("second SaveSurvey must not overwrite the first answers")
	}

	r := readSignups(t, pool)[0]
	if !slices.Equal(r.Devices, []string{"windows_pc", "linux_handheld"}) || !slices.Equal(r.Emulators, []string{"retroarch"}) {
		t.Errorf("answers = %v / %v", r.Devices, r.Emulators)
	}
	if r.Source == nil || *r.Source != "un fil de discussion" {
		t.Errorf("source = %v", r.Source)
	}
	if r.AnsweredAt == nil {
		t.Error("survey_answered_at should be set")
	}
}

func TestSaveSurveyEmptyListsAndSource(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	token, _, err := st.CreateSignup(ctx, store.NewSignup{Email: "e@example.com", Language: "en", TitleVariant: "b", ConsentVersion: testConsentVersion})
	if err != nil {
		t.Fatalf("CreateSignup: %v", err)
	}
	if saved, err := st.SaveSurvey(ctx, token, store.SurveyAnswers{Source: "forum"}); err != nil || !saved {
		t.Fatalf("SaveSurvey: saved=%v err=%v", saved, err)
	}
	r := readSignups(t, pool)[0]
	if r.Devices == nil || len(r.Devices) != 0 || r.Emulators == nil || len(r.Emulators) != 0 {
		t.Errorf("unanswered lists should be stored empty, got %v / %v", r.Devices, r.Emulators)
	}
}

func TestSaveSurveyUnknownToken(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	if _, _, err := st.CreateSignup(ctx, store.NewSignup{Email: "u@example.com", Language: "en", TitleVariant: "a", ConsentVersion: testConsentVersion}); err != nil {
		t.Fatalf("CreateSignup: %v", err)
	}
	saved, err := st.SaveSurvey(ctx, "00000000000000000000000000000000", store.SurveyAnswers{Devices: []string{"mac"}})
	if err != nil {
		t.Fatalf("SaveSurvey: %v", err)
	}
	if saved {
		t.Error("an unknown token must not write anything")
	}
	if r := readSignups(t, pool)[0]; r.AnsweredAt != nil || r.Devices != nil {
		t.Errorf("row changed: %+v", r)
	}
}

func TestMigrateIsIdempotent(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("Migrate on a migrated database: %v", err)
	}
	var count int
	var name string
	if err := pool.QueryRow(ctx, "SELECT count(*), min(name) FROM schema_migrations WHERE version = 1").Scan(&count, &name); err != nil {
		t.Fatalf("read schema_migrations: %v", err)
	}
	if count != 1 || name != "waitlist" {
		t.Errorf("schema_migrations: count=%d name=%q", count, name)
	}
}

func TestMigrateConcurrentlyFromScratch(t *testing.T) {
	_, pool := setup(t)
	ctx := context.Background()
	// Start from an empty schema, whatever the migrations created.
	if _, err := pool.Exec(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public"); err != nil {
		t.Fatalf("reset schema: %v", err)
	}
	files, err := os.ReadDir("migrations")
	if err != nil {
		t.Fatalf("list migrations: %v", err)
	}
	want := 0
	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".sql") {
			want++
		}
	}

	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = store.Migrate(ctx, pool)
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("Migrate %d: %v", i, err)
		}
	}
	// Each migration is applied once, whatever their number.
	var count, latest int
	if err := pool.QueryRow(ctx, "SELECT count(*), max(version) FROM schema_migrations").Scan(&count, &latest); err != nil {
		t.Fatalf("read schema_migrations: %v", err)
	}
	if count != want || latest != want {
		t.Errorf("schema_migrations has %d rows up to version %d, want one row per embedded migration (%d)", count, latest, want)
	}
	if _, err := pool.Exec(ctx, "SELECT 1 FROM waitlist_signups"); err != nil {
		t.Errorf("waitlist_signups missing after migration: %v", err)
	}
}
