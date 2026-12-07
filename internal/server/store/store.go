// Package store is the Postgres store of the Service.
package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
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

// newSurveyToken returns 128 random bits in hex.
func newSurveyToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // crypto/rand.Read never fails.
	return hex.EncodeToString(b)
}
