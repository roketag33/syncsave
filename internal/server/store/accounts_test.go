package store_test

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roketag33/syncsave/internal/server/store"
)

// accountsStart is a Service time far from the clock of the machine, so
// that a date taken from the wrong clock shows.
var accountsStart = time.Date(2031, 3, 4, 5, 6, 7, 123456000, time.UTC)

// unknownDevice is a well-formed UUID that names no Device.
const unknownDevice = "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"

// approvalLeft is the validity a code must have left to be approved, as the
// API asks it: the collection interval of 2 s and a margin of 10 s.
const approvalLeft = 12 * time.Second

// newAccount creates an account whose device token digest is
// tokenDigest(token).
func newAccount(t *testing.T, st *store.Store, name, typ, token string) store.Account {
	t.Helper()
	acc, err := st.CreateAccount(context.Background(), store.NewAccount{Name: name, Type: typ, TokenSHA256: tokenDigest(token)})
	if err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	return acc
}

// newPairing records a 10-minute pairing for a steam_deck Device whose code
// and wait token digests are tokenDigest(code) and tokenDigest(wait).
func newPairing(t *testing.T, st *store.Store, code, wait, name string) store.Pairing {
	t.Helper()
	p, err := st.CreatePairing(context.Background(), store.NewPairing{
		CodeSHA256: tokenDigest(code), WaitSHA256: tokenDigest(wait), Name: name, Type: "steam_deck", TTL: 10 * time.Minute,
	})
	if err != nil {
		t.Fatalf("CreatePairing: %v", err)
	}
	return p
}

// lastSeen reads devices.last_seen_at.
func lastSeen(t *testing.T, pool *pgxpool.Pool, deviceID string) *time.Time {
	t.Helper()
	var seen *time.Time
	if err := pool.QueryRow(context.Background(), `SELECT last_seen_at FROM devices WHERE id = $1`, deviceID).Scan(&seen); err != nil {
		t.Fatalf("read last_seen_at: %v", err)
	}
	return seen
}

// E07-REQ-01, E07-REQ-02, E07-REQ-03, INV-16: an account is a new Player in
// trial from the Service time and its first Device, active since then.
func TestCreateAccountStartsTrialAtServiceTime(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	newTestClock(st, accountsStart)
	if store.TrialDays != 14 {
		t.Errorf("TrialDays = %d, want 14", store.TrialDays)
	}

	acc := newAccount(t, st, "Desk", "steam_deck", "ssd_first")
	if !acc.TrialStartedAt.Equal(accountsStart) {
		t.Errorf("trial started at %v, want the Service time %v", acc.TrialStartedAt, accountsStart)
	}
	d := acc.Device
	if d.PlayerID == "" || d.ID == "" || d.Name != "Desk" || d.Type != "steam_deck" {
		t.Fatalf("device = %+v", d)
	}
	var trial *time.Time
	if err := pool.QueryRow(ctx, `SELECT trial_started_at FROM players WHERE id = $1`, d.PlayerID).Scan(&trial); err != nil {
		t.Fatal(err)
	}
	if trial == nil || !trial.Equal(accountsStart) {
		t.Errorf("players.trial_started_at = %v, want %v", trial, accountsStart)
	}
	var created time.Time
	var typ string
	if err := pool.QueryRow(ctx, `SELECT created_at, type FROM devices WHERE id = $1`, d.ID).Scan(&created, &typ); err != nil {
		t.Fatal(err)
	}
	if !created.Equal(accountsStart) || typ != "steam_deck" {
		t.Errorf("device row: created %v, type %q", created, typ)
	}
	if seen := lastSeen(t, pool, d.ID); seen == nil || !seen.Equal(accountsStart) {
		t.Errorf("last_seen_at = %v, want %v", seen, accountsStart)
	}
	got, err := st.DeviceByToken(ctx, tokenDigest("ssd_first"))
	if err != nil || got != d {
		t.Errorf("DeviceByToken = %+v, %v; want %+v", got, err, d)
	}

	// An empty type is pc; every account is a new Player.
	second := newAccount(t, st, "Laptop", "", "ssd_second")
	if second.Device.Type != "pc" || second.Device.PlayerID == d.PlayerID {
		t.Errorf("second account = %+v", second.Device)
	}
	if n := count(t, pool, `SELECT count(*) FROM players`); n != 2 {
		t.Errorf("%d players, want 2", n)
	}
	if _, err := st.CreateAccount(ctx, store.NewAccount{Name: "X", TokenSHA256: []byte("short")}); err == nil {
		t.Error("a digest of the wrong length must be refused")
	}
}

// E07-REQ-06, E07-REQ-07: the approval links the code to the Player of the
// approving Device without creating anything; the collection creates the
// Device and hands its token over once.
func TestPairingApproveCollectOnce(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	first := newAccount(t, st, "Desk", "pc", "ssd_first")
	p := newPairing(t, st, "ABCD2345", "ssw_wait", "Deck")
	if p.ID == "" || !p.ExpiresAt.Equal(p.CreatedAt.Add(10*time.Minute)) {
		t.Fatalf("pairing = %+v", p)
	}

	// Before the approval: pending, nothing written.
	res, err := st.CollectPairing(ctx, tokenDigest("ssw_wait"), tokenDigest("ssd_early"))
	if err != nil || res.Approved {
		t.Fatalf("collection before approval = %+v, %v; want pending", res, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM devices`); n != 1 {
		t.Fatalf("%d devices before approval, want 1", n)
	}

	info, err := st.ApprovePairing(ctx, tokenDigest("ABCD2345"), first.Device, approvalLeft)
	if err != nil || info != (store.PairingInfo{DeviceName: "Deck", DeviceType: "steam_deck"}) {
		t.Fatalf("ApprovePairing = %+v, %v", info, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM devices`); n != 1 {
		t.Fatalf("%d devices after approval, want 1: only the collection creates the Device", n)
	}

	res, err = st.CollectPairing(ctx, tokenDigest("ssw_wait"), tokenDigest("ssd_second"))
	if err != nil || !res.Approved {
		t.Fatalf("collection after approval = %+v, %v", res, err)
	}
	d := res.Device
	if d.ID == "" || d.ID == first.Device.ID || d.PlayerID != first.Device.PlayerID || d.Name != "Deck" || d.Type != "steam_deck" {
		t.Fatalf("new device = %+v", d)
	}
	got, err := st.DeviceByToken(ctx, tokenDigest("ssd_second"))
	if err != nil || got != d {
		t.Errorf("DeviceByToken = %+v, %v; want %+v", got, err, d)
	}
	if _, err := st.DeviceByToken(ctx, tokenDigest("ssd_early")); !errors.Is(err, store.ErrUnknownToken) {
		t.Errorf("the token drawn while pending must not be recorded: err = %v", err)
	}

	// The token is handed over once.
	if _, err := st.CollectPairing(ctx, tokenDigest("ssw_wait"), tokenDigest("ssd_third")); !errors.Is(err, store.ErrPairingUsed) {
		t.Errorf("second collection: err = %v, want ErrPairingUsed", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM devices`); n != 2 {
		t.Errorf("%d devices, want 2", n)
	}
	if n := count(t, pool, `
		SELECT count(*) FROM pairing_codes
		WHERE id = $1 AND player_id = $2 AND approved_by_device_id = $3 AND approved_at IS NOT NULL
		  AND device_id = $4 AND delivered_at IS NOT NULL`,
		p.ID, first.Device.PlayerID, first.Device.ID, d.ID); n != 1 {
		t.Error("the pairing row does not record the approval and the delivery")
	}
}

// E07-REQ-08: a code approves once, whoever types it again; unknown codes
// and wait tokens are refused, and a code digest is unique while its row
// lives.
func TestPairingCodeUsedTwice(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	first := newAccount(t, st, "Desk", "pc", "ssd_first")
	other := newAccount(t, st, "Elsewhere", "pc", "ssd_other")
	newPairing(t, st, "ABCD2345", "ssw_wait", "Deck")

	if _, err := st.ApprovePairing(ctx, tokenDigest("ABCD2345"), first.Device, approvalLeft); err != nil {
		t.Fatalf("first approval: %v", err)
	}
	if _, err := st.ApprovePairing(ctx, tokenDigest("ABCD2345"), first.Device, approvalLeft); !errors.Is(err, store.ErrPairingUsed) {
		t.Errorf("second approval: err = %v, want ErrPairingUsed", err)
	}
	if _, err := st.ApprovePairing(ctx, tokenDigest("ABCD2345"), other.Device, approvalLeft); !errors.Is(err, store.ErrPairingUsed) {
		t.Errorf("approval by another Player: err = %v, want ErrPairingUsed", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM pairing_codes WHERE player_id = $1 AND approved_by_device_id = $2`, first.Device.PlayerID, first.Device.ID); n != 1 {
		t.Error("a second approval changed the Player of the pairing")
	}

	if _, err := st.ApprovePairing(ctx, tokenDigest("ZZZZ9999"), first.Device, approvalLeft); !errors.Is(err, store.ErrPairingNotFound) {
		t.Errorf("unknown code: err = %v, want ErrPairingNotFound", err)
	}
	if _, err := st.CollectPairing(ctx, tokenDigest("ssw_unknown"), tokenDigest("ssd_x")); !errors.Is(err, store.ErrPairingNotFound) {
		t.Errorf("unknown wait token: err = %v, want ErrPairingNotFound", err)
	}

	_, err := st.CreatePairing(ctx, store.NewPairing{
		CodeSHA256: tokenDigest("ABCD2345"), WaitSHA256: tokenDigest("ssw_other"), Name: "Other", TTL: 10 * time.Minute,
	})
	if !errors.Is(err, store.ErrPairingCodeTaken) {
		t.Errorf("same code again: err = %v, want ErrPairingCodeTaken", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM pairing_codes`); n != 1 {
		t.Errorf("%d pairing rows, want 1", n)
	}
}

// E07-REQ-09, INV-16: a code is valid 10 minutes by the Service clock: its
// device token is collected at 9 min 59 s, refused at 10 min 1 s, at the
// approval and at the collection, even when it was approved in time.
func TestPairingExpiresAfterTenMinutes(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	clock := newTestClock(st, accountsStart)
	first := newAccount(t, st, "Desk", "pc", "ssd_first")
	newPairing(t, st, "AAAA2222", "ssw_a", "In time")
	newPairing(t, st, "BBBB3333", "ssw_b", "Approved late")
	newPairing(t, st, "CCCC4444", "ssw_c", "Collected late")

	clock.Set(accountsStart.Add(10*time.Minute - approvalLeft))
	if _, err := st.ApprovePairing(ctx, tokenDigest("AAAA2222"), first.Device, approvalLeft); err != nil {
		t.Fatalf("approval at 9 min 48 s: %v", err)
	}
	if _, err := st.ApprovePairing(ctx, tokenDigest("CCCC4444"), first.Device, approvalLeft); err != nil {
		t.Fatalf("approval at 9 min 48 s: %v", err)
	}
	clock.Set(accountsStart.Add(9*time.Minute + 59*time.Second))
	res, err := st.CollectPairing(ctx, tokenDigest("ssw_a"), tokenDigest("ssd_a"))
	if err != nil || !res.Approved {
		t.Fatalf("collection at 9 min 59 s = %+v, %v", res, err)
	}

	clock.Set(accountsStart.Add(10*time.Minute + time.Second))
	if _, err := st.ApprovePairing(ctx, tokenDigest("BBBB3333"), first.Device, approvalLeft); !errors.Is(err, store.ErrPairingExpired) {
		t.Errorf("approval at 10 min 1 s: err = %v, want ErrPairingExpired", err)
	}
	if _, err := st.CollectPairing(ctx, tokenDigest("ssw_b"), tokenDigest("ssd_b")); !errors.Is(err, store.ErrPairingExpired) {
		t.Errorf("collection of an expired pending code: err = %v, want ErrPairingExpired", err)
	}
	if _, err := st.CollectPairing(ctx, tokenDigest("ssw_c"), tokenDigest("ssd_c")); !errors.Is(err, store.ErrPairingExpired) {
		t.Errorf("collection at 10 min 1 s of a code approved in time: err = %v, want ErrPairingExpired", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM devices`); n != 2 {
		t.Errorf("%d devices, want the first one and the one collected in time", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM pairing_codes WHERE code_sha256 = $1 AND approved_at IS NULL AND player_id IS NULL`, tokenDigest("BBBB3333")); n != 1 {
		t.Error("a refused approval wrote the pairing row")
	}
	for _, token := range []string{"ssd_b", "ssd_c"} {
		if _, err := st.DeviceByToken(ctx, tokenDigest(token)); !errors.Is(err, store.ErrUnknownToken) {
			t.Errorf("token %s of an expired pairing is known: err = %v", token, err)
		}
	}
}

// Follow-up review: a code is approved only while it has minLeft of
// validity left, so that the joining Device collects its device token
// before the expiry. Exactly 12 s left is accepted; a microsecond less is
// refused as expired and writes nothing; the token of a code approved on
// the edge is still collected at the expiry itself. Without a margin, the
// approval holds until the expiry.
func TestPairingApprovalNeedsTimeToCollect(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	clock := newTestClock(st, accountsStart)
	first := newAccount(t, st, "Desk", "pc", "ssd_first")
	newPairing(t, st, "FFFF7777", "ssw_f", "On the edge")
	newPairing(t, st, "GGGG8888", "ssw_g", "Too late")
	newPairing(t, st, "HHHH9999", "ssw_h", "No margin")
	expiry := accountsStart.Add(10 * time.Minute)

	clock.Set(expiry.Add(-approvalLeft))
	if _, err := st.ApprovePairing(ctx, tokenDigest("FFFF7777"), first.Device, approvalLeft); err != nil {
		t.Fatalf("approval with 12 s left: %v", err)
	}
	clock.Set(expiry.Add(-approvalLeft + time.Microsecond))
	if _, err := st.ApprovePairing(ctx, tokenDigest("GGGG8888"), first.Device, approvalLeft); !errors.Is(err, store.ErrPairingExpired) {
		t.Errorf("approval with 12 s minus 1 µs left: err = %v, want ErrPairingExpired", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM pairing_codes WHERE code_sha256 = $1 AND approved_at IS NULL AND player_id IS NULL`, tokenDigest("GGGG8888")); n != 1 {
		t.Error("an approval refused for lack of time wrote the pairing row")
	}
	if res, err := st.CollectPairing(ctx, tokenDigest("ssw_g"), tokenDigest("ssd_g")); err != nil || res.Approved {
		t.Errorf("collection of the code refused for lack of time = %+v, %v; want pending", res, err)
	}

	clock.Set(expiry)
	res, err := st.CollectPairing(ctx, tokenDigest("ssw_f"), tokenDigest("ssd_f"))
	if err != nil || !res.Approved {
		t.Fatalf("collection at the expiry of the code approved on the edge = %+v, %v", res, err)
	}
	if _, err := st.ApprovePairing(ctx, tokenDigest("HHHH9999"), first.Device, 0); err != nil {
		t.Errorf("approval at the expiry without a margin: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM devices`); n != 2 {
		t.Errorf("%d devices, want the first one and the one collected on the edge", n)
	}
}

// Extra control of the plan: a code approved while the joining Daemon
// stopped creates no Device; a late collection is refused; a day after its
// expiry the row is deleted when a new code is asked (AD-18).
func TestPairingApprovedThenAbandonedCreatesNoDevice(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	clock := newTestClock(st, accountsStart)
	first := newAccount(t, st, "Desk", "pc", "ssd_first")
	p := newPairing(t, st, "DDDD5555", "ssw_d", "Abandoned")

	clock.Add(time.Minute)
	if _, err := st.ApprovePairing(ctx, tokenDigest("DDDD5555"), first.Device, approvalLeft); err != nil {
		t.Fatalf("approval: %v", err)
	}
	// Nothing collects the token: the joining Daemon stopped.
	clock.Add(10 * time.Minute)
	if n := count(t, pool, `SELECT count(*) FROM devices WHERE removed_at IS NULL`); n != 1 {
		t.Fatalf("%d active devices, want 1", n)
	}
	if _, err := st.CollectPairing(ctx, tokenDigest("ssw_d"), tokenDigest("ssd_late")); !errors.Is(err, store.ErrPairingExpired) {
		t.Errorf("late collection: err = %v, want ErrPairingExpired", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM devices`); n != 1 {
		t.Errorf("%d devices after a late collection, want 1", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM pairing_codes WHERE id = $1 AND device_id IS NULL AND delivered_at IS NULL`, p.ID); n != 1 {
		t.Error("the abandoned pairing row was delivered")
	}

	clock.Set(p.ExpiresAt.Add(24*time.Hour + time.Second))
	newPairing(t, st, "EEEE6666", "ssw_e", "Next")
	if n := count(t, pool, `SELECT count(*) FROM pairing_codes WHERE id = $1`, p.ID); n != 0 {
		t.Error("a pairing expired for more than a day was not deleted")
	}
	if n := count(t, pool, `SELECT count(*) FROM pairing_codes`); n != 1 {
		t.Errorf("%d pairing rows, want the new one", n)
	}
}

// E07-REQ-13: the tables keep only the SHA-256 digests of the device
// tokens, pairing codes and wait tokens; none of them is stored in clear or
// as bytes, in any column.
func TestOnlyDigestsAreStored(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	const (
		firstToken  = "ssd_c3ludGhldGljLWZpcnN0LXRva2VuLWZvci10ZXN0cw"
		secondToken = "ssd_c3ludGhldGljLXNlY29uZC10b2tlbi1mb3ItdGVzdA"
		code        = "KMNP2345"
		wait        = "ssw_c3ludGhldGljLXdhaXQtdG9rZW4tZm9yLXRlc3RzLg"
	)
	first := newAccount(t, st, "Desk", "pc", firstToken)
	newPairing(t, st, code, wait, "Deck")
	if _, err := st.ApprovePairing(ctx, tokenDigest(code), first.Device, approvalLeft); err != nil {
		t.Fatal(err)
	}
	if res, err := st.CollectPairing(ctx, tokenDigest(wait), tokenDigest(secondToken)); err != nil || !res.Approved {
		t.Fatalf("collection = %+v, %v", res, err)
	}

	for _, token := range []string{firstToken, secondToken} {
		if n := count(t, pool, `SELECT count(*) FROM devices WHERE token_sha256 = $1`, tokenDigest(token)); n != 1 {
			t.Errorf("devices.token_sha256 is not the SHA-256 of the token")
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM pairing_codes WHERE code_sha256 = $1 AND wait_sha256 = $2`, tokenDigest(code), tokenDigest(wait)); n != 1 {
		t.Error("pairing_codes does not hold the SHA-256 of the code and of the wait token")
	}
	for _, table := range []string{"players", "devices", "pairing_codes"} {
		for _, secret := range []string{firstToken, secondToken, code, wait} {
			for _, form := range []string{secret, hex.EncodeToString([]byte(secret))} {
				query := fmt.Sprintf(`SELECT count(*) FROM %s t WHERE strpos(lower(t::text), lower($1::text)) > 0`, table)
				if n := count(t, pool, query, form); n != 0 {
					t.Errorf("table %s holds a secret in clear (%d rows)", table, n)
				}
			}
		}
	}
}

// E07-REQ-16: the new name of a Device is the origin of its Versions in
// the Saves and in the history; only a Device of the Player is renamed.
func TestRenameDeviceShowsInHistoryAndSaves(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	clock := newTestClock(st, accountsStart)
	pc := enroll(t, st, "", "PC")
	laptop := enroll(t, st, pc.PlayerID, "Laptop")
	v1, v2, v3 := vid("one"), vid("two"), vid("three")
	if _, err := push(t, st, pc, testKey, v1, nil, nil); err != nil {
		t.Fatal(err)
	}
	clock.Add(time.Second)
	if _, err := push(t, st, pc, testKey, v2, ptr(v1), nil); err != nil {
		t.Fatal(err)
	}
	clock.Add(time.Second)
	var hc *store.HeadChangedError
	if _, err := push(t, st, laptop, testKey, v3, ptr(v1), nil); !errors.As(err, &hc) {
		t.Fatalf("stale push: err = %v, want a Conflict", err)
	}

	renamed, err := st.RenameDevice(ctx, pc.PlayerID, laptop.ID, "Portable")
	if err != nil || renamed.ID != laptop.ID || renamed.Name != "Portable" || renamed.Type != "pc" || renamed.RemovedAt != nil {
		t.Fatalf("RenameDevice = %+v, %v", renamed, err)
	}

	want := map[string]string{v1: "PC", v2: "PC", v3: "Portable"}
	saves, err := st.Saves(ctx, pc.PlayerID)
	if err != nil || len(saves) != 1 || len(saves[0].OpenConflicts) != 1 {
		t.Fatalf("saves = %+v, %v", saves, err)
	}
	for _, v := range saves[0].OpenConflicts[0].Versions {
		if v.DeviceName != want[v.VersionID] {
			t.Errorf("saves: version %s from %q, want %q", v.VersionID, v.DeviceName, want[v.VersionID])
		}
	}
	history, err := st.History(ctx, pc.PlayerID, saves[0].SaveID)
	if err != nil || len(history.Versions) != 3 {
		t.Fatalf("history = %+v, %v", history, err)
	}
	for _, v := range history.Versions {
		if v.DeviceName != want[v.VersionID] {
			t.Errorf("history: version %s from %q, want %q", v.VersionID, v.DeviceName, want[v.VersionID])
		}
	}

	other := enroll(t, st, "", "Other")
	for _, id := range []string{unknownDevice, "not-a-uuid", other.ID} {
		if _, err := st.RenameDevice(ctx, pc.PlayerID, id, "Mine"); !errors.Is(err, store.ErrDeviceNotFound) {
			t.Errorf("rename %q: err = %v, want ErrDeviceNotFound", id, err)
		}
	}
	devices, err := st.Devices(ctx, other.PlayerID)
	if err != nil || len(devices) != 1 || devices[0].Name != "Other" {
		t.Errorf("the other Player's Device = %+v, %v; want it unchanged", devices, err)
	}
}

// E07-REQ-17, E07-REQ-18: a removed Device's token is refused; its row,
// its Versions and their origin stay; removal is idempotent; the current
// Device cannot remove itself; a removed Device may be renamed.
func TestRemoveDeviceRevokesTokenKeepsVersions(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	clock := newTestClock(st, accountsStart)
	pc := enroll(t, st, "", "PC")
	laptop := enroll(t, st, pc.PlayerID, "Laptop")
	laptopToken := tokenDigest("Laptop" + pc.PlayerID)
	v1, v2, v3 := vid("one"), vid("two"), vid("three")
	if _, err := push(t, st, pc, testKey, v1, nil, nil); err != nil {
		t.Fatal(err)
	}
	clock.Add(time.Second)
	if _, err := push(t, st, pc, testKey, v2, ptr(v1), nil); err != nil {
		t.Fatal(err)
	}
	clock.Add(time.Second)
	var hc *store.HeadChangedError
	if _, err := push(t, st, laptop, testKey, v3, ptr(v1), nil); !errors.As(err, &hc) {
		t.Fatalf("stale push: err = %v, want a Conflict", err)
	}

	removedAt := clock.Add(time.Minute)
	removed, err := st.RemoveDevice(ctx, pc.PlayerID, laptop.ID, pc.ID)
	if err != nil || removed.ID != laptop.ID || removed.RemovedAt == nil || !removed.RemovedAt.Equal(removedAt) {
		t.Fatalf("RemoveDevice = %+v, %v", removed, err)
	}
	if _, err := st.DeviceByToken(ctx, laptopToken); !errors.Is(err, store.ErrUnknownToken) {
		t.Errorf("token of the removed Device: err = %v, want ErrUnknownToken", err)
	}
	if _, err := st.DeviceByToken(ctx, tokenDigest("PC")); err != nil {
		t.Errorf("token of the current Device: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM devices WHERE id = $1 AND token_sha256 = $2`, laptop.ID, laptopToken); n != 1 {
		t.Error("the row of the removed Device, or its digest, was not kept")
	}

	saves, err := st.Saves(ctx, pc.PlayerID)
	if err != nil || len(saves) != 1 || len(saves[0].OpenConflicts) != 1 {
		t.Fatalf("saves = %+v, %v", saves, err)
	}
	found := false
	for _, v := range saves[0].OpenConflicts[0].Versions {
		if v.VersionID == v3 {
			found = true
			if v.DeviceID != laptop.ID || v.DeviceName != "Laptop" {
				t.Errorf("version of the removed Device = %+v, want its origin", v)
			}
		}
	}
	if !found {
		t.Error("the Version of the removed Device is no longer in its Conflict")
	}
	history, err := st.History(ctx, pc.PlayerID, saves[0].SaveID)
	if err != nil || len(history.Versions) != 3 {
		t.Fatalf("history = %+v, %v", history, err)
	}
	for _, v := range history.Versions {
		if v.VersionID == v3 && v.DeviceName != "Laptop" {
			t.Errorf("history: version of the removed Device from %q", v.DeviceName)
		}
	}

	clock.Add(time.Minute)
	again, err := st.RemoveDevice(ctx, pc.PlayerID, laptop.ID, pc.ID)
	if err != nil || again.RemovedAt == nil || !again.RemovedAt.Equal(removedAt) {
		t.Errorf("second removal = %+v, %v; want the first removal time kept", again, err)
	}
	if _, err := st.RemoveDevice(ctx, pc.PlayerID, pc.ID, pc.ID); !errors.Is(err, store.ErrCurrentDevice) {
		t.Errorf("removing the current Device: err = %v, want ErrCurrentDevice", err)
	}
	other := enroll(t, st, "", "Other")
	if _, err := st.RemoveDevice(ctx, other.PlayerID, pc.ID, other.ID); !errors.Is(err, store.ErrDeviceNotFound) {
		t.Errorf("removal by another Player: err = %v, want ErrDeviceNotFound", err)
	}
	if _, err := st.RemoveDevice(ctx, pc.PlayerID, "not-a-uuid", pc.ID); !errors.Is(err, store.ErrDeviceNotFound) {
		t.Errorf("malformed id: err = %v, want ErrDeviceNotFound", err)
	}
	if _, err := st.DeviceByToken(ctx, tokenDigest("PC")); err != nil {
		t.Errorf("a refused removal touched the current Device: %v", err)
	}

	renamed, err := st.RenameDevice(ctx, pc.PlayerID, laptop.ID, "Old laptop")
	if err != nil || renamed.Name != "Old laptop" || renamed.RemovedAt == nil {
		t.Errorf("renaming a removed Device = %+v, %v", renamed, err)
	}
	devices, err := st.Devices(ctx, pc.PlayerID)
	if err != nil || len(devices) != 2 {
		t.Fatalf("devices = %+v, %v", devices, err)
	}
	if devices[0].ID != pc.ID || devices[0].RemovedAt != nil || devices[1].ID != laptop.ID || devices[1].RemovedAt == nil {
		t.Errorf("devices = %+v, want PC active then the laptop removed", devices)
	}
}

// E02-REQ-17 for the new queries: a Player lists, renames and removes only
// its own Devices.
func TestDevicesAreFilteredByPlayer(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	clock := newTestClock(st, accountsStart)
	a1 := enroll(t, st, "", "A1")
	clock.Add(time.Second)
	a2 := enroll(t, st, a1.PlayerID, "A2")
	b1 := enroll(t, st, "", "B1")

	devices, err := st.Devices(ctx, a1.PlayerID)
	if err != nil || len(devices) != 2 {
		t.Fatalf("devices of A = %+v, %v", devices, err)
	}
	if devices[0].Device != a1 || devices[1].Device != a2 {
		t.Errorf("devices of A = %+v, want A1 then A2", devices)
	}
	if !devices[0].CreatedAt.Equal(accountsStart) || !devices[1].CreatedAt.Equal(accountsStart.Add(time.Second)) {
		t.Errorf("created_at = %v, %v; want the Service times", devices[0].CreatedAt, devices[1].CreatedAt)
	}
	if devices[0].LastSeenAt != nil || devices[0].RemovedAt != nil {
		t.Errorf("an enrolled Device that never called: %+v", devices[0])
	}
	devices, err = st.Devices(ctx, b1.PlayerID)
	if err != nil || len(devices) != 1 || devices[0].Device != b1 {
		t.Errorf("devices of B = %+v, %v", devices, err)
	}
	devices, err = st.Devices(ctx, unknownDevice)
	if err != nil || devices == nil || len(devices) != 0 {
		t.Errorf("devices of an unknown Player = %#v, %v; want an empty list", devices, err)
	}

	if _, err := st.RenameDevice(ctx, a1.PlayerID, b1.ID, "Mine"); !errors.Is(err, store.ErrDeviceNotFound) {
		t.Errorf("A renames B's Device: err = %v", err)
	}
	if _, err := st.RemoveDevice(ctx, a1.PlayerID, b1.ID, a1.ID); !errors.Is(err, store.ErrDeviceNotFound) {
		t.Errorf("A removes B's Device: err = %v", err)
	}
	devices, err = st.Devices(ctx, b1.PlayerID)
	if err != nil || len(devices) != 1 || devices[0].Name != "B1" || devices[0].RemovedAt != nil {
		t.Errorf("B's Device = %+v, %v; want it unchanged", devices, err)
	}
}

// E07-REQ-15, INV-16: the last activity of a Device is the Service time of
// its authenticated requests, written at most once a minute; never a time
// of the Device.
func TestLastSeenIsServiceTime(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	clock := newTestClock(st, accountsStart)
	acc := newAccount(t, st, "Desk", "pc", "ssd_desk")
	if seen := lastSeen(t, pool, acc.Device.ID); seen == nil || !seen.Equal(accountsStart) {
		t.Fatalf("last_seen_at after creation = %v, want %v", seen, accountsStart)
	}

	clock.Set(accountsStart.Add(30 * time.Second))
	if _, err := st.DeviceByToken(ctx, tokenDigest("ssd_desk")); err != nil {
		t.Fatal(err)
	}
	if seen := lastSeen(t, pool, acc.Device.ID); seen == nil || !seen.Equal(accountsStart) {
		t.Errorf("last_seen_at after 30 s = %v, want it unchanged (%v)", seen, accountsStart)
	}
	clock.Set(accountsStart.Add(61 * time.Second))
	if _, err := st.DeviceByToken(ctx, tokenDigest("ssd_desk")); err != nil {
		t.Fatal(err)
	}
	if seen := lastSeen(t, pool, acc.Device.ID); seen == nil || !seen.Equal(accountsStart.Add(61*time.Second)) {
		t.Errorf("last_seen_at after 61 s = %v, want %v", seen, accountsStart.Add(61*time.Second))
	}

	// An enrolled Device has no activity until its first request.
	pc := enroll(t, st, acc.Device.PlayerID, "PC")
	if seen := lastSeen(t, pool, pc.ID); seen != nil {
		t.Errorf("last_seen_at of an enrolled Device = %v, want none", seen)
	}
	firstCall := clock.Add(time.Minute)
	if _, err := st.DeviceByToken(ctx, tokenDigest("PC"+acc.Device.PlayerID)); err != nil {
		t.Fatal(err)
	}
	if seen := lastSeen(t, pool, pc.ID); seen == nil || !seen.Equal(firstCall) {
		t.Errorf("last_seen_at after the first call = %v, want %v", seen, firstCall)
	}
	// A Service clock moved back writes nothing.
	clock.Set(accountsStart)
	if _, err := st.DeviceByToken(ctx, tokenDigest("PC"+acc.Device.PlayerID)); err != nil {
		t.Fatal(err)
	}
	devices, err := st.Devices(ctx, acc.Device.PlayerID)
	if err != nil || len(devices) != 2 {
		t.Fatalf("devices = %+v, %v", devices, err)
	}
	for _, d := range devices {
		want := accountsStart.Add(61 * time.Second)
		if d.ID == pc.ID {
			want = firstCall
		}
		if d.LastSeenAt == nil || !d.LastSeenAt.Equal(want) {
			t.Errorf("device %s: last seen %v, want %v", d.Name, d.LastSeenAt, want)
		}
	}
}

// Must not change: EnrollDevice (admin enroll) still links a Device, of
// type pc, to a Player outside any trial; an insert of an older image of
// the Service, which names no type, gets pc.
func TestEnrollDeviceStillWorks(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	d, err := st.EnrollDevice(ctx, store.NewDevice{Name: "PC", TokenSHA256: tokenDigest("ssd_enrolled")})
	if err != nil {
		t.Fatalf("EnrollDevice: %v", err)
	}
	if d.Type != "pc" || d.PlayerID == "" || d.ID == "" || d.Name != "PC" {
		t.Fatalf("device = %+v", d)
	}
	got, err := st.DeviceByToken(ctx, tokenDigest("ssd_enrolled"))
	if err != nil || got != d {
		t.Fatalf("DeviceByToken = %+v, %v; want %+v", got, err, d)
	}
	if n := count(t, pool, `SELECT count(*) FROM players WHERE id = $1 AND trial_started_at IS NULL`, d.PlayerID); n != 1 {
		t.Error("an enrolled Player must have no trial start")
	}
	if n := count(t, pool, `SELECT count(*) FROM devices WHERE id = $1 AND type = 'pc' AND removed_at IS NULL`, d.ID); n != 1 {
		t.Error("the enrolled Device is not an active pc")
	}

	rawID := uuid.Must(uuid.NewV7()).String()
	if _, err := pool.Exec(ctx, `
		INSERT INTO devices (id, player_id, name, token_sha256, created_at)
		VALUES ($1, $2, 'Raw', $3, now())`, rawID, d.PlayerID, tokenDigest("ssd_raw")); err != nil {
		t.Fatalf("an insert without type must be accepted: %v", err)
	}
	raw, err := st.DeviceByToken(ctx, tokenDigest("ssd_raw"))
	if err != nil || raw.ID != rawID || raw.Type != "pc" {
		t.Errorf("raw device = %+v, %v; want type pc", raw, err)
	}

	second, err := st.EnrollDevice(ctx, store.NewDevice{PlayerID: d.PlayerID, Name: "Deck", TokenSHA256: tokenDigest("ssd_deck")})
	if err != nil || second.PlayerID != d.PlayerID || second.Type != "pc" {
		t.Fatalf("second device = %+v, %v", second, err)
	}
	devices, err := st.Devices(ctx, d.PlayerID)
	if err != nil || len(devices) != 3 {
		t.Errorf("devices = %+v, %v; want 3", devices, err)
	}
}
