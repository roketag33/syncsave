package store

import (
	"context"
	"fmt"
)

// The anonymous aggregates of the telemetry relay (story 2.4, AD-21). They
// keep no Device, Player, address nor message (INV-19); the day of
// reception comes from the Service clock (INV-16).

const insertFirstSyncSQL = `
INSERT INTO telemetry_first_sync (received_on, client, outcome, duration_ms)
VALUES ($1::date, $2, $3, $4)`

const upsertClientErrorSQL = `
INSERT INTO telemetry_client_errors (received_on, client, code, count)
VALUES ($1::date, $2, $3, 1)
ON CONFLICT (received_on, client, code)
DO UPDATE SET count = telemetry_client_errors.count + 1`

// receivedOn is the day of the Service clock, in UTC.
func (s *Store) receivedOn() string { return s.now().UTC().Format("2006-01-02") }

// RecordFirstSync keeps one first synchronisation: its client, its outcome
// (measured or interrupted) and, when measured, its duration in
// milliseconds on the monotonic clock of the client.
func (s *Store) RecordFirstSync(ctx context.Context, client, outcome string, durationMS *int64) error {
	if _, err := s.pool.Exec(ctx, insertFirstSyncSQL, s.receivedOn(), client, outcome, durationMS); err != nil {
		return fmt.Errorf("record first_sync: %w", err)
	}
	return nil
}

// RecordClientError counts one error of a client by day, kind of client
// and code.
func (s *Store) RecordClientError(ctx context.Context, client, code string) error {
	if _, err := s.pool.Exec(ctx, upsertClientErrorSQL, s.receivedOn(), client, code); err != nil {
		return fmt.Errorf("record client_error: %w", err)
	}
	return nil
}
