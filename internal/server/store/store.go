// Package store is the Postgres store of the Service.
package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MaxConns is the size of the connection pool. Postgres allows 20
// connections in the Compose stacks.
const MaxConns = 10

// Store accesses the Service database.
type Store struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

// Open creates the connection pool. It does not wait for the database; call
// Ping to check it is reachable.
func Open(ctx context.Context, databaseURL string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, errors.New("parse database URL: invalid connection string")
	}
	cfg.MaxConns = MaxConns
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create connection pool: %w", err)
	}
	return &Store{pool: pool, now: time.Now}, nil
}

// Close closes every connection of the pool.
func (s *Store) Close() { s.pool.Close() }

// Ping checks that the database answers.
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// Migrate applies the pending migrations.
func (s *Store) Migrate(ctx context.Context) error { return Migrate(ctx, s.pool) }

// NewSignup is a waitlist signup to record.
type NewSignup struct {
	// Email is the address as entered, trimmed.
	Email string
	// Language is the page language: en, fr or es.
	Language string
	// TitleVariant is the hero title the visitor saw: a or b.
	TitleVariant string
	// Community is the normalised community of the link, or empty.
	Community string
	// ConsentVersion identifies the consent text the visitor accepted
	// (E01-REQ-49): 1 to 64 characters among a-z, 0-9 and '-'. Required.
	ConsentVersion string
}

// SurveyAnswers are the answers to the optional survey. Codes are already
// filtered by the caller.
type SurveyAnswers struct {
	Devices   []string
	Emulators []string
	// Source is the free-text answer to "where did you find us", or empty.
	Source string
}

const insertSignupSQL = `
INSERT INTO waitlist_signups
    (id, email, language, title_variant, community, consent_at, consent_version, created_at, survey_token)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT ((lower(email))) DO NOTHING
RETURNING survey_token`

const existingTokenSQL = `SELECT survey_token FROM waitlist_signups WHERE lower(email) = lower($1)`

// CreateSignup records a signup. consent_at and created_at come from the
// Service clock. If the address is already on the list (in any letter case),
// it keeps the existing row unchanged, consent version included, and returns
// its survey token with created set to false.
func (s *Store) CreateSignup(ctx context.Context, in NewSignup) (token string, created bool, err error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", false, fmt.Errorf("generate signup id: %w", err)
	}
	newToken := newSurveyToken()
	now := s.now().UTC()
	var community *string
	if in.Community != "" {
		community = &in.Community
	}

	err = s.pool.QueryRow(ctx, insertSignupSQL,
		id.String(), in.Email, in.Language, in.TitleVariant, community, now, in.ConsentVersion, now, newToken,
	).Scan(&token)
	if err == nil {
		return token, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", false, fmt.Errorf("insert waitlist signup: %w", err)
	}

	if err := s.pool.QueryRow(ctx, existingTokenSQL, in.Email).Scan(&token); err != nil {
		return "", false, fmt.Errorf("read existing waitlist signup: %w", err)
	}
	return token, false, nil
}

const saveSurveySQL = `
UPDATE waitlist_signups
SET survey_devices = $2, survey_emulators = $3, survey_source = $4, survey_answered_at = $5
WHERE survey_token = $1 AND survey_answered_at IS NULL`

// SaveSurvey stores the survey answers on the signup that owns token. The
// first answers win: it returns false, without writing, when the token is
// unknown or the survey was already answered.
func (s *Store) SaveSurvey(ctx context.Context, token string, answers SurveyAnswers) (bool, error) {
	devices := answers.Devices
	if devices == nil {
		devices = []string{}
	}
	emulators := answers.Emulators
	if emulators == nil {
		emulators = []string{}
	}
	var source *string
	if answers.Source != "" {
		source = &answers.Source
	}
	tag, err := s.pool.Exec(ctx, saveSurveySQL, token, devices, emulators, source, s.now().UTC())
	if err != nil {
		return false, fmt.Errorf("save survey answers: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// Count is the number of signups that share a key.
type Count struct {
	// Key is the community, device family or title variant; empty means
	// no community, or no device answered.
	Key string
	// Signups is the number of signups with this key.
	Signups int64
}

// SignupCounters are the waitlist counters of OKR-1 (E01-REQ-25). Each list
// is sorted by key, the empty key first, and holds no zero count.
type SignupCounters struct {
	// Signups is the number of waitlist signups.
	Signups int64
	// Communities is the number of distinct communities, no community aside.
	Communities int64
	// ByCommunity counts the signups by community; the empty key counts the
	// signups that came without one.
	ByCommunity []Count
	// ByDeviceFamily counts the signups by device family of the survey. The
	// survey takes several answers, so a signup can count in several
	// families; the empty key counts the signups that gave no device, survey
	// unanswered or answered without one.
	ByDeviceFamily []Count
	// ByTitleVariant counts the signups by hero title variant.
	ByTitleVariant []Count
	// PreordersPaid is the number of preorders paid and not refunded
	// (E01-REQ-26, OKR-2); a converted preorder still counts.
	PreordersPaid int64
	// PreordersByFormula counts those preorders by formula (licence or
	// hosted); the empty key counts the preorders whose formula is unknown.
	// Each Count holds a number of preorders in its Signups field.
	PreordersByFormula []Count
	// PreordersPriceMismatch counts those preorders whose list price at the
	// provider differs from the price the buyer saw, or is not in euros;
	// a preorder whose price seen or list price is unknown does not count.
	PreordersPriceMismatch int64
}

const (
	signupTotalsSQL = `SELECT count(*), count(DISTINCT community) FROM waitlist_signups`
	byCommunitySQL  = `SELECT coalesce(community, ''), count(*) FROM waitlist_signups GROUP BY community`
	byDeviceSQL     = `
SELECT d.family, count(DISTINCT w.id)
FROM waitlist_signups w CROSS JOIN LATERAL unnest(w.survey_devices) AS d(family)
GROUP BY d.family
UNION ALL
SELECT '', count(*) FROM waitlist_signups WHERE coalesce(cardinality(survey_devices), 0) = 0`
	byTitleVariantSQL = `SELECT title_variant, count(*) FROM waitlist_signups GROUP BY title_variant`
	preordersPaidSQL  = `
SELECT count(*),
       count(*) FILTER (WHERE price_cents IS NOT NULL AND list_cents IS NOT NULL
                          AND (currency <> 'eur' OR list_cents <> price_cents))
FROM purchases WHERE product = 'preorder' AND state <> 'refunded'`
	byFormulaSQL = `
SELECT coalesce(formula, ''), count(*) FROM purchases
WHERE product = 'preorder' AND state <> 'refunded'
GROUP BY coalesce(formula, '')`
)

// SignupCounters reads the waitlist counters and the preorders paid from
// one snapshot, so that the sections agree with the totals.
func (s *Store) SignupCounters(ctx context.Context) (SignupCounters, error) {
	var c SignupCounters
	err := pgx.BeginTxFunc(ctx, s.pool, readOnlySnapshot, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, signupTotalsSQL).Scan(&c.Signups, &c.Communities); err != nil {
			return fmt.Errorf("read signup totals: %w", err)
		}
		var err error
		if c.ByCommunity, err = readCounts(ctx, tx, byCommunitySQL); err != nil {
			return fmt.Errorf("count signups by community: %w", err)
		}
		if c.ByDeviceFamily, err = readCounts(ctx, tx, byDeviceSQL); err != nil {
			return fmt.Errorf("count signups by device family: %w", err)
		}
		if c.ByTitleVariant, err = readCounts(ctx, tx, byTitleVariantSQL); err != nil {
			return fmt.Errorf("count signups by title variant: %w", err)
		}
		if err := tx.QueryRow(ctx, preordersPaidSQL).Scan(&c.PreordersPaid, &c.PreordersPriceMismatch); err != nil {
			return fmt.Errorf("count preorders: %w", err)
		}
		if c.PreordersByFormula, err = readCounts(ctx, tx, byFormulaSQL); err != nil {
			return fmt.Errorf("count preorders by formula: %w", err)
		}
		return nil
	})
	if err != nil {
		return SignupCounters{}, err
	}
	return c, nil
}

// readCounts runs a query of (key, count) rows and returns the non-zero
// counts sorted by key, in byte order.
func readCounts(ctx context.Context, tx pgx.Tx, query string) ([]Count, error) {
	rows, err := tx.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	counts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Count])
	if err != nil {
		return nil, err
	}
	out := counts[:0]
	for _, c := range counts {
		if c.Signups > 0 {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// newSurveyToken returns 128 random bits in hex.
func newSurveyToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // crypto/rand.Read never fails.
	return hex.EncodeToString(b)
}
