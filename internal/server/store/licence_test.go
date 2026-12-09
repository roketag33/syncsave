package store_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/store"
)

const day = 24 * time.Hour

// licenceRow reads the licence columns of a Player.
func licenceRow(t *testing.T, pool *pgxpool.Pool, playerID string) (state string, trial, changed, hosting *time.Time) {
	t.Helper()
	if err := pool.QueryRow(context.Background(), `
		SELECT licence_state, trial_started_at, licence_changed_at, hosting_ends_at FROM players WHERE id = $1`, playerID,
	).Scan(&state, &trial, &changed, &hosting); err != nil {
		t.Fatalf("read licence of %s: %v", playerID, err)
	}
	return state, trial, changed, hosting
}

func entitlement(t *testing.T, st *store.Store, d store.Device) store.Entitlement {
	t.Helper()
	e, err := st.Entitlement(context.Background(), d.PlayerID, d.ID)
	if err != nil {
		t.Fatalf("Entitlement of %s: %v", d.Name, err)
	}
	return e
}

func setLicence(t *testing.T, st *store.Store, playerID string, ch store.LicenceChange) store.Licence {
	t.Helper()
	l, err := st.SetLicence(context.Background(), playerID, ch)
	if err != nil {
		t.Fatalf("SetLicence: %v", err)
	}
	return l
}

func sameTime(a *time.Time, b time.Time) bool { return a != nil && a.Equal(b) }

// E07-REQ-20, E07-REQ-21, INV-16: a trial lasts 14 days by the Service
// clock; at 13 days 23 h 59 min it is still a trial, at 14 days the reading
// ends it and writes the change.
func TestTrialEndsAfterFourteenDays(t *testing.T) {
	st, pool := setup(t)
	clock := newTestClock(st, accountsStart)
	acc := newAccount(t, st, "Desk", "pc", "ssd_trial")
	d := acc.Device
	trialEnd := accountsStart.Add(14 * day)

	e := entitlement(t, st, d)
	if e.State != protocol.LicenceTrial || !e.TrialEndsAt.Equal(trialEnd) || !e.Seated || !e.Now.Equal(accountsStart) {
		t.Fatalf("new account: %+v", e)
	}
	expires := e.Now.Add(30 * day)
	if u := e.UploadUntil(expires); !sameTime(u, trialEnd) {
		t.Errorf("trial UploadUntil = %v, want the end of the trial %v", u, trialEnd)
	}
	if e.Denial() != "" {
		t.Errorf("trial Denial = %q", e.Denial())
	}

	clock.Add(14*day - time.Minute)
	if e := entitlement(t, st, d); e.State != protocol.LicenceTrial || e.Denial() != "" {
		t.Errorf("at 13 days 23 h 59 min: %+v", e)
	}
	if state, _, changed, _ := licenceRow(t, pool, d.PlayerID); state != protocol.LicenceTrial || changed != nil {
		t.Errorf("row at 13 days 23 h 59 min: %q, changed %v", state, changed)
	}
	// Near its end, the right to upload stops at the end of the trial.
	e = entitlement(t, st, d)
	if u := e.UploadUntil(e.Now.Add(30 * day)); !sameTime(u, trialEnd) {
		t.Errorf("UploadUntil near the end = %v, want %v", u, trialEnd)
	}

	now := clock.Add(time.Minute)
	e = entitlement(t, st, d)
	if e.State != protocol.LicenceTrialEnded || e.Denial() != protocol.CodeLicenceTrialEnded || e.UploadUntil(now.Add(30*day)) != nil {
		t.Errorf("at 14 days: %+v, denial %q", e, e.Denial())
	}
	state, trial, changed, _ := licenceRow(t, pool, d.PlayerID)
	if state != protocol.LicenceTrialEnded || !sameTime(changed, now) || !sameTime(trial, accountsStart) {
		t.Errorf("row at 14 days: %q, changed %v, trial %v", state, changed, trial)
	}
	// The end is written once: a later reading keeps its time.
	clock.Add(time.Hour)
	entitlement(t, st, d)
	if _, _, again, _ := licenceRow(t, pool, d.PlayerID); !sameTime(again, now) {
		t.Errorf("licence_changed_at moved to %v", again)
	}
}

// E07-REQ-42: a Player without a trial start (enrolled by the CLI) gets the
// Service time of its first reading as its start.
func TestTrialStartFilledWhenNull(t *testing.T) {
	st, pool := setup(t)
	clock := newTestClock(st, accountsStart)
	d := enroll(t, st, "", "Enrolled")
	if _, trial, _, _ := licenceRow(t, pool, d.PlayerID); trial != nil {
		t.Fatalf("an enrolled Player has a trial start %v", trial)
	}
	e := entitlement(t, st, d)
	if e.State != protocol.LicenceTrial || !e.TrialEndsAt.Equal(accountsStart.Add(14*day)) {
		t.Errorf("first reading: %+v", e)
	}
	if _, trial, _, _ := licenceRow(t, pool, d.PlayerID); !sameTime(trial, accountsStart) {
		t.Errorf("trial_started_at = %v, want %v", trial, accountsStart)
	}
	clock.Add(day)
	if e := entitlement(t, st, d); !e.TrialEndsAt.Equal(accountsStart.Add(14 * day)) {
		t.Errorf("the start moved: %+v", e)
	}
}

// E07-REQ-40, E07-REQ-41: each state set by hand gives its right to upload;
// the hosted option ends N days after the Service time, 0 removes it.
func TestSetLicenceStatesAndHosting(t *testing.T) {
	st, pool := setup(t)
	clock := newTestClock(st, accountsStart)
	acc := newAccount(t, st, "Desk", "pc", "ssd_set")
	d := acc.Device

	now := clock.Add(time.Hour)
	l := setLicence(t, st, d.PlayerID, store.LicenceChange{State: ptr(protocol.LicenceActive)})
	if l.PlayerID != d.PlayerID || l.State != protocol.LicenceActive || !sameTime(l.ChangedAt, now) ||
		!sameTime(l.TrialStartedAt, accountsStart) || l.HostingEndsAt != nil {
		t.Errorf("active: %+v", l)
	}
	e := entitlement(t, st, d)
	expires := e.Now.Add(30 * day)
	if e.State != protocol.LicenceActive || e.Denial() != "" || !sameTime(e.UploadUntil(expires), expires) || e.HostingEndsAt != nil {
		t.Errorf("active entitlement: %+v", e)
	}
	// An active licence does not end with the trial.
	clock.Add(20 * day)
	if e := entitlement(t, st, d); e.State != protocol.LicenceActive {
		t.Errorf("active after 20 days: %q", e.State)
	}

	hostNow := clock.Add(time.Minute)
	l = setLicence(t, st, d.PlayerID, store.LicenceChange{HostingDays: ptr(365)})
	if !sameTime(l.HostingEndsAt, hostNow.Add(365*day)) || l.State != protocol.LicenceActive || !sameTime(l.ChangedAt, now) {
		t.Errorf("hosting 365: %+v", l)
	}
	if e := entitlement(t, st, d); !sameTime(e.HostingEndsAt, hostNow.Add(365*day)) {
		t.Errorf("hosting in the entitlement: %v", e.HostingEndsAt)
	}
	if _, _, _, h := licenceRow(t, pool, d.PlayerID); !sameTime(h, hostNow.Add(365*day)) {
		t.Errorf("hosting_ends_at = %v", h)
	}
	if l := setLicence(t, st, d.PlayerID, store.LicenceChange{HostingDays: ptr(0)}); l.HostingEndsAt != nil {
		t.Errorf("hosting 0: %+v", l)
	}

	// The same state again changes nothing.
	clock.Add(time.Minute)
	if l := setLicence(t, st, d.PlayerID, store.LicenceChange{State: ptr(protocol.LicenceActive)}); !sameTime(l.ChangedAt, now) {
		t.Errorf("same state moved licence_changed_at to %v", l.ChangedAt)
	}

	setLicence(t, st, d.PlayerID, store.LicenceChange{State: ptr(protocol.LicenceRefunded)})
	if e := entitlement(t, st, d); e.Denial() != protocol.CodeLicenceRefunded || e.UploadUntil(e.Now.Add(30*day)) != nil {
		t.Errorf("refunded: %+v, denial %q", e, e.Denial())
	}
	setLicence(t, st, d.PlayerID, store.LicenceChange{State: ptr(protocol.LicencePreordered)})
	if e := entitlement(t, st, d); e.Denial() != "" || !sameTime(e.UploadUntil(e.Now.Add(30*day)), e.Now.Add(30*day)) {
		t.Errorf("preordered: %+v", e)
	}
	// Back to trial keeps the start of the trial: 21 days later, the next
	// reading ends it again.
	l = setLicence(t, st, d.PlayerID, store.LicenceChange{State: ptr(protocol.LicenceTrial)})
	if l.State != protocol.LicenceTrial || !sameTime(l.TrialStartedAt, accountsStart) {
		t.Errorf("trial again: %+v", l)
	}
	if e := entitlement(t, st, d); e.State != protocol.LicenceTrialEnded {
		t.Errorf("trial set after its end: %q", e.State)
	}

	// Follow-up review of 7.2 (assumption): RestartTrial puts the start of
	// the trial at the Service time, so the trial runs 14 days more; it
	// ends again at 14 days by the Service clock.
	restart := clock.Add(time.Minute)
	l = setLicence(t, st, d.PlayerID, store.LicenceChange{State: ptr(protocol.LicenceTrial), RestartTrial: true})
	if l.State != protocol.LicenceTrial || !sameTime(l.TrialStartedAt, restart) || !sameTime(l.ChangedAt, restart) {
		t.Errorf("trial restarted: %+v", l)
	}
	if e := entitlement(t, st, d); e.State != protocol.LicenceTrial || e.Denial() != "" || !e.TrialEndsAt.Equal(restart.Add(14*day)) {
		t.Errorf("restarted trial entitlement: %+v, denial %q", e, e.Denial())
	}
	clock.Add(14*day - time.Minute)
	if e := entitlement(t, st, d); e.State != protocol.LicenceTrial {
		t.Errorf("restarted trial ended before 14 days: %q", e.State)
	}
	clock.Add(time.Minute)
	if e := entitlement(t, st, d); e.State != protocol.LicenceTrialEnded {
		t.Errorf("restarted trial after 14 days: %q", e.State)
	}

	for name, ch := range map[string]store.LicenceChange{
		"unknown state":            {State: ptr("lifetime")},
		"nothing":                  {},
		"negative hosts":           {HostingDays: ptr(-1)},
		"restart without a state":  {RestartTrial: true},
		"restart of another state": {State: ptr(protocol.LicenceActive), RestartTrial: true},
	} {
		if _, err := st.SetLicence(context.Background(), d.PlayerID, ch); !errors.Is(err, store.ErrInvalidLicenceChange) {
			t.Errorf("%s: err = %v, want ErrInvalidLicenceChange", name, err)
		}
	}
}

func TestSetLicenceUnknownPlayer(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	for _, id := range []string{unknownID, "not-a-uuid", ""} {
		if _, err := st.SetLicence(ctx, id, store.LicenceChange{State: ptr(protocol.LicenceActive)}); !errors.Is(err, store.ErrPlayerNotFound) {
			t.Errorf("SetLicence(%q): err = %v, want ErrPlayerNotFound", id, err)
		}
	}
	if _, err := st.Entitlement(ctx, unknownID, unknownDevice); !errors.Is(err, store.ErrPlayerNotFound) {
		t.Errorf("Entitlement of an unknown Player: %v", err)
	}
}

// seatedDevices creates a Player with four Devices, a minute apart, plus a
// web session created before them all.
func seatedDevices(t *testing.T, st *store.Store, pool *pgxpool.Pool, clock *testClock) (devs []store.Device, web store.Device) {
	t.Helper()
	acc := newAccount(t, st, "First", "pc", "ssd_seat_1")
	devs = append(devs, acc.Device)
	for _, name := range []string{"Second", "Third", "Fourth"} {
		clock.Add(time.Minute)
		devs = append(devs, enroll(t, st, acc.Device.PlayerID, name))
	}
	web = store.Device{ID: uuid.Must(uuid.NewV7()).String(), PlayerID: acc.Device.PlayerID, Name: "Browser", Type: "web"}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO devices (id, player_id, name, token_sha256, created_at, type)
		VALUES ($1, $2, 'Browser', $3, $4, 'web')`,
		web.ID, web.PlayerID, tokenDigest("ssd_web"), accountsStart.Add(-time.Hour)); err != nil {
		t.Fatalf("insert a web session: %v", err)
	}
	return devs, web
}

// E07-REQ-37: the three oldest active Devices hold the seats; a web session
// does not count, and the fourth Device has no seat.
func TestThreeSeatsWebNotCounted(t *testing.T) {
	st, pool := setup(t)
	clock := newTestClock(st, accountsStart)
	devs, web := seatedDevices(t, st, pool, clock)
	for i, d := range devs[:3] {
		if e := entitlement(t, st, d); !e.Seated || e.Denial() != "" {
			t.Errorf("device %d (%s): %+v", i+1, d.Name, e)
		}
	}
	e := entitlement(t, st, devs[3])
	if e.Seated || e.Denial() != protocol.CodeLicenceDeviceLimit || e.UploadUntil(e.Now.Add(30*day)) != nil {
		t.Errorf("fourth device: %+v, denial %q", e, e.Denial())
	}
	if e := entitlement(t, st, web); e.Seated {
		t.Errorf("the web session holds a seat: %+v", e)
	}
	// The state comes before the seat in the refusal.
	setLicence(t, st, devs[0].PlayerID, store.LicenceChange{State: ptr(protocol.LicenceRefunded)})
	if e := entitlement(t, st, devs[3]); e.Denial() != protocol.CodeLicenceRefunded {
		t.Errorf("refunded fourth device: denial %q", e.Denial())
	}
}

// E07-REQ-38: removing one of the three seated Devices gives its seat to
// the next one.
func TestRemovedDeviceFreesSeat(t *testing.T) {
	st, pool := setup(t)
	clock := newTestClock(st, accountsStart)
	devs, _ := seatedDevices(t, st, pool, clock)
	if entitlement(t, st, devs[3]).Seated {
		t.Fatal("the fourth device holds a seat before any removal")
	}
	if _, err := st.RemoveDevice(context.Background(), devs[0].PlayerID, devs[1].ID, devs[0].ID); err != nil {
		t.Fatal(err)
	}
	if e := entitlement(t, st, devs[3]); !e.Seated || e.Denial() != "" {
		t.Errorf("fourth device after a removal: %+v", e)
	}
	if e := entitlement(t, st, devs[1]); e.Seated {
		t.Errorf("the removed device holds a seat: %+v", e)
	}
}

// E07-REQ-35, INV-15: with DenyNew, a Version the Save does not keep is
// refused and nothing is written, a new Save included; a Version the Save
// keeps (a restoration) is still validated; without DenyNew nothing
// changes.
func TestCommitDenyNewRefusesNewKeepsKept(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	dev := enroll(t, st, "", "PC")
	v1, v2, v3 := vid("deny-1"), vid("deny-2"), vid("deny-3")
	first := mustPush(t, st, dev, testKey, v1, nil)
	mustPush(t, st, dev, testKey, v2, ptr(v1))
	cursor := count(t, pool, `SELECT change_seq FROM players WHERE id = $1`, dev.PlayerID)

	recordBlob(t, st, dev.PlayerID, v3)
	_, err := st.Commit(ctx, store.CommitInput{
		PlayerID: dev.PlayerID, DeviceID: dev.ID, Key: testKey, VersionID: v3, BaseVersionID: ptr(v2),
		DenyNew: protocol.CodeLicenceRefunded,
	})
	var denied *store.UploadDeniedError
	if !errors.As(err, &denied) || denied.Code != protocol.CodeLicenceRefunded {
		t.Fatalf("new Version with DenyNew: err = %v, want *UploadDeniedError licence_refunded", err)
	}
	if h := headOf(t, pool, first.SaveID); h != v2 {
		t.Errorf("head = %s, want %s", h, v2)
	}
	if n := count(t, pool, `SELECT count(*) FROM versions WHERE save_id = $1`, first.SaveID); n != 2 {
		t.Errorf("%d versions, want 2", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM conflicts`); n != 0 {
		t.Errorf("%d conflicts, want 0", n)
	}

	// A new Save is refused too, and not created.
	other := testKey
	other.TitleID = "0400000000CD2000"
	recordBlob(t, st, dev.PlayerID, vid("deny-other"))
	_, err = st.Commit(ctx, store.CommitInput{
		PlayerID: dev.PlayerID, DeviceID: dev.ID, Key: other, VersionID: vid("deny-other"),
		DenyNew: protocol.CodeLicenceTrialEnded,
	})
	if !errors.As(err, &denied) || denied.Code != protocol.CodeLicenceTrialEnded {
		t.Fatalf("new Save with DenyNew: err = %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM saves WHERE player_id = $1`, dev.PlayerID); n != 1 {
		t.Errorf("%d saves, want 1", n)
	}
	if n := count(t, pool, `SELECT change_seq FROM players WHERE id = $1`, dev.PlayerID); n != cursor {
		t.Errorf("the refused commits moved the changes cursor from %d to %d", cursor, n)
	}

	// Restoring v1, kept by the Save, is still validated.
	res, err := st.Commit(ctx, store.CommitInput{
		PlayerID: dev.PlayerID, DeviceID: dev.ID, Key: testKey, VersionID: v1, BaseVersionID: ptr(v2),
		DenyNew: protocol.CodeLicenceRefunded,
	})
	if err != nil || res.Head != v1 || !res.Changed {
		t.Fatalf("restoration with DenyNew: %+v, %v", res, err)
	}

	// Without DenyNew, the new Version is accepted as before.
	res, err = st.Commit(ctx, store.CommitInput{PlayerID: dev.PlayerID, DeviceID: dev.ID, Key: testKey, VersionID: v3, BaseVersionID: ptr(v1)})
	if err != nil || res.Head != v3 {
		t.Fatalf("commit without DenyNew: %+v, %v", res, err)
	}
}

// E07-REQ-42: on a database of stories 7.1, 3.1 and 3.3 (migrations 0001 to 0007),
// migration 0008 places every Player in trial, dates a missing trial start
// with the time of the migration and keeps a start already set.
func TestMigrationPlacesExistingPlayersInTrial(t *testing.T) {
	_, pool := setup(t)
	ctx := context.Background()
	files, err := filepath.Glob(filepath.Join("migrations", "*.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	if _, err := pool.Exec(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"); err != nil {
		t.Fatalf("reset schema: %v", err)
	}
	if _, err := pool.Exec(ctx, `CREATE TABLE schema_migrations (version integer PRIMARY KEY, name text NOT NULL, applied_at timestamptz NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	applied := 0
	for _, f := range files {
		base := strings.TrimSuffix(filepath.Base(f), ".sql")
		prefix, name, _ := strings.Cut(base, "_")
		version, err := strconv.Atoi(prefix)
		if err != nil {
			t.Fatalf("migration %s: %v", f, err)
		}
		if version >= 8 {
			continue
		}
		sql, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("apply %s: %v", f, err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO schema_migrations (version, name, applied_at) VALUES ($1, $2, now())`, version, name); err != nil {
			t.Fatal(err)
		}
		applied++
	}
	if applied != 7 {
		t.Fatalf("applied %d migrations before 0008, want 7", applied)
	}
	enrolled, started := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	start := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	if _, err := pool.Exec(ctx, `INSERT INTO players (id, created_at) VALUES ($1, $2)`, enrolled, start); err != nil {
		t.Fatalf("insert an enrolled Player: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO players (id, created_at, trial_started_at) VALUES ($1, $2, $2)`, started, start); err != nil {
		t.Fatalf("insert a Player in trial: %v", err)
	}

	before := time.Now().Add(-time.Minute)
	if err := store.Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	after := time.Now().Add(time.Minute)
	state, trial, changed, hosting := licenceRow(t, pool, enrolled)
	if state != protocol.LicenceTrial || trial == nil || trial.Before(before) || trial.After(after) || changed != nil || hosting != nil {
		t.Errorf("enrolled Player after 0008: %q, trial %v, changed %v, hosting %v", state, trial, changed, hosting)
	}
	state, trial, _, _ = licenceRow(t, pool, started)
	if state != protocol.LicenceTrial || !sameTime(trial, start) {
		t.Errorf("Player in trial after 0008: %q, trial %v, want %v", state, trial, start)
	}
	// A state outside the five is refused by the database.
	if _, err := pool.Exec(ctx, `UPDATE players SET licence_state = 'lifetime' WHERE id = $1`, started); err == nil {
		t.Error("the database accepted an unknown licence state")
	}
}
