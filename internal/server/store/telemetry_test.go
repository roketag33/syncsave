package store_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/server/store"
)

// Story 2.4, AD-21, INV-19: the aggregates of the relay keep the day of the
// Service clock, the kind of client and what the event measures, nothing
// that names a device, a player, an address or a message.
func TestTelemetryAggregates(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	day := time.Date(2026, 12, 12, 23, 30, 0, 0, time.UTC)
	store.SetClock(st, func() time.Time { return day })

	d := int64(240000)
	if err := st.RecordFirstSync(ctx, "desktop", "measured", &d); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordFirstSync(ctx, "console", "interrupted", nil); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := st.RecordClientError(ctx, "daemon", "storage.write_failed"); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.RecordClientError(ctx, "desktop", "storage.write_failed"); err != nil {
		t.Fatal(err)
	}

	var measured, interrupted int
	var sum int64
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE outcome = 'measured'),
		       count(*) FILTER (WHERE outcome = 'interrupted' AND duration_ms IS NULL),
		       coalesce(sum(duration_ms), 0)
		FROM telemetry_first_sync WHERE received_on = '2026-12-12'`).Scan(&measured, &interrupted, &sum); err != nil {
		t.Fatal(err)
	}
	if measured != 1 || interrupted != 1 || sum != d {
		t.Errorf("first_sync: measured %d, interrupted %d, sum %d", measured, interrupted, sum)
	}

	var count int64
	if err := pool.QueryRow(ctx, `
		SELECT count FROM telemetry_client_errors
		WHERE received_on = '2026-12-12' AND client = 'daemon' AND code = 'storage.write_failed'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Errorf("client_error daemon: count %d, want 2", count)
	}

	// The checks of the tables refuse what the schema of the events refuses.
	if err := st.RecordFirstSync(ctx, "phone", "measured", &d); err == nil {
		t.Error("unknown client accepted")
	}
	if err := st.RecordFirstSync(ctx, "desktop", "measured", nil); err == nil {
		t.Error("measured without a duration accepted")
	}
	if err := st.RecordClientError(ctx, "desktop", "Bad Code"); err == nil {
		t.Error("invalid code accepted")
	}

	rows, err := pool.Query(ctx, `
		SELECT column_name FROM information_schema.columns
		WHERE table_name IN ('telemetry_first_sync', 'telemetry_client_errors')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		for _, never := range []string{"device", "player", "address", "ip", "message", "token"} {
			if strings.Contains(name, never) {
				t.Errorf("column %q names a %s (INV-19)", name, never)
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}
