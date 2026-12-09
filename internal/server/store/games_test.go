package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/server/store"
)

// E03-REQ-33, E03-REQ-34: a binding is kept per Player, replaced by the
// next write of the same reference, never seen by another Player, and
// capped at MaxGameBindings references.
func TestGameBindings(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	start := time.Date(2026, 12, 9, 10, 0, 0, 0, time.FixedZone("UTC+1", 3600))
	clock := newTestClock(st, start)

	pc := enroll(t, st, "", "PC")
	deck := enroll(t, st, pc.PlayerID, "Deck")
	other := enroll(t, st, "", "Other")

	if got, err := st.GameBindings(ctx, pc.PlayerID); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("GameBindings before any write = %v, %v; want empty, not nil", got, err)
	}

	first, err := st.PutGameBinding(ctx, store.GameBindingInput{
		PlayerID: pc.PlayerID, DeviceID: pc.ID, System: "switch",
		Ref: "0400000000CD2000", GameID: "0400000000CD2000",
	})
	if err != nil {
		t.Fatalf("PutGameBinding: %v", err)
	}
	if !first.UpdatedAt.Equal(start) || first.UpdatedAt.Location() != time.UTC {
		t.Errorf("updated_at = %v, want %v in UTC (Service clock)", first.UpdatedAt, start)
	}

	// The second Device names it: the binding is replaced, not added.
	later := clock.Add(time.Minute)
	if _, err := st.PutGameBinding(ctx, store.GameBindingInput{
		PlayerID: pc.PlayerID, DeviceID: deck.ID, System: "switch",
		Ref: "0400000000CD2000", GameID: "0400000000CD2000", Name: "Synthetic Kart",
	}); err != nil {
		t.Fatalf("PutGameBinding again: %v", err)
	}
	if _, err := st.PutGameBinding(ctx, store.GameBindingInput{
		PlayerID: pc.PlayerID, DeviceID: pc.ID, System: "switch",
		Ref: "0400000000AB1000", GameID: "0400000000AB1000", Name: "Invented Quest",
	}); err != nil {
		t.Fatalf("PutGameBinding TitleA: %v", err)
	}
	got, err := st.GameBindings(ctx, pc.PlayerID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("GameBindings = %+v, want 2", got)
	}
	if got[0].Ref != "0400000000AB1000" || got[1].Ref != "0400000000CD2000" {
		t.Errorf("order = %s, %s; want by ref", got[0].Ref, got[1].Ref)
	}
	b := got[1]
	if b.Name != "Synthetic Kart" || b.DeviceID != deck.ID || b.GameID != "0400000000CD2000" || !b.UpdatedAt.Equal(later) {
		t.Errorf("replaced binding = %+v", b)
	}

	// Another Player sees nothing of it.
	if got, err := st.GameBindings(ctx, other.PlayerID); err != nil || len(got) != 0 {
		t.Errorf("GameBindings of another Player = %+v, %v", got, err)
	}

	// The cap: reach it by direct SQL, then a new reference is refused and
	// an existing one may still be replaced.
	if _, err := pool.Exec(ctx, `
		INSERT INTO game_bindings (player_id, system, ref, game_id, name, device_id, updated_at)
		SELECT $1, 'switch', 'FILL' || g::text, 'FILL' || g::text, '', $2, now()
		FROM generate_series(1, $3::int) AS g`,
		pc.PlayerID, pc.ID, store.MaxGameBindings-2,
	); err != nil {
		t.Fatalf("fill bindings: %v", err)
	}
	_, err = st.PutGameBinding(ctx, store.GameBindingInput{
		PlayerID: pc.PlayerID, DeviceID: pc.ID, System: "switch", Ref: "0400000000EF3000", GameID: "0400000000EF3000",
	})
	if !errors.Is(err, store.ErrTooManyGameBindings) {
		t.Fatalf("binding beyond the cap: %v, want ErrTooManyGameBindings", err)
	}
	if _, err := st.PutGameBinding(ctx, store.GameBindingInput{
		PlayerID: pc.PlayerID, DeviceID: pc.ID, System: "switch",
		Ref: "0400000000CD2000", GameID: "0400000000CD2000", Name: "Renamed Kart",
	}); err != nil {
		t.Errorf("replacing a binding at the cap: %v", err)
	}
	// The other Player is not capped by this one.
	if _, err := st.PutGameBinding(ctx, store.GameBindingInput{
		PlayerID: other.PlayerID, DeviceID: other.ID, System: "switch", Ref: "0400000000EF3000", GameID: "0400000000EF3000",
	}); err != nil {
		t.Errorf("binding of another Player: %v", err)
	}
}
