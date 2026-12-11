package store_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/billing"
	"github.com/roketag33/syncsave/internal/server/store"
)

func digest32(s string) [32]byte { return sha256.Sum256([]byte(s)) }

func refund(id, order string) billing.Event {
	return billing.Event{ID: id, Kind: billing.KindRefund, OrderID: order}
}

// E07-REQ-61, E07-REQ-62, INV-16: an access link opens one web session on
// the account of its issuer; it is refused once used, after 10 minutes by
// the Service clock, and once its issuer was removed.
func TestAccountLinkOpensOneSession(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	clock := newTestClock(st, accountsStart)
	acc := newAccount(t, st, "Desk", "pc", "ssd_link_desk")

	expires, err := st.CreateAccountLink(ctx, acc.Device, digest32("sal_one"))
	if err != nil || !expires.Equal(accountsStart.Add(10*time.Minute)) {
		t.Fatalf("CreateAccountLink = %v, %v", expires, err)
	}
	sess, err := st.OpenAccountLink(ctx, digest32("sal_one"), digest32("sws_one"))
	if err != nil {
		t.Fatalf("OpenAccountLink: %v", err)
	}
	if sess.Device.PlayerID != acc.Device.PlayerID || sess.Device.Type != "web" || !sess.ExpiresAt.Equal(accountsStart.Add(24*time.Hour)) {
		t.Errorf("session = %+v", sess)
	}
	if _, err := st.OpenAccountLink(ctx, digest32("sal_one"), digest32("sws_two")); !errors.Is(err, store.ErrAccountLinkInvalid) {
		t.Errorf("second opening: %v", err)
	}
	if _, err := st.OpenAccountLink(ctx, digest32("sal_unknown"), digest32("sws_three")); !errors.Is(err, store.ErrAccountLinkInvalid) {
		t.Errorf("unknown link: %v", err)
	}

	if _, err := st.CreateAccountLink(ctx, acc.Device, digest32("sal_late")); err != nil {
		t.Fatal(err)
	}
	clock.Add(10 * time.Minute)
	if _, err := st.OpenAccountLink(ctx, digest32("sal_late"), digest32("sws_late")); !errors.Is(err, store.ErrAccountLinkInvalid) {
		t.Errorf("link after 10 minutes: %v", err)
	}

	other := enroll(t, st, acc.Device.PlayerID, "Other")
	if _, err := st.CreateAccountLink(ctx, other, digest32("sal_removed")); err != nil {
		t.Fatal(err)
	}
	if _, err := st.RemoveDevice(ctx, acc.Device.PlayerID, other.ID, acc.Device.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.OpenAccountLink(ctx, digest32("sal_removed"), digest32("sws_removed")); !errors.Is(err, store.ErrAccountLinkInvalid) {
		t.Errorf("link of a removed device: %v", err)
	}
	if _, err := st.CreateAccountLink(ctx, other, digest32("sal_again")); !errors.Is(err, store.ErrUnknownToken) {
		t.Errorf("a removed device issued a link: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM devices WHERE player_id = $1 AND type = 'web'`, acc.Device.PlayerID).Scan(&n); err != nil || n != 1 {
		t.Errorf("web sessions = %d, %v; want 1", n, err)
	}
}

// E07-REQ-64, INV-16: a web session is closed at 24 hours by the Service
// clock; it holds no seat and is not listed among the Devices.
func TestWebSessionClosesAfterADay(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	clock := newTestClock(st, accountsStart)
	acc := newAccount(t, st, "Desk", "pc", "ssd_session_desk")
	if _, err := st.CreateAccountLink(ctx, acc.Device, digest32("sal_s")); err != nil {
		t.Fatal(err)
	}
	opened, err := st.OpenAccountLink(ctx, digest32("sal_s"), digest32("sws_s"))
	if err != nil {
		t.Fatal(err)
	}
	clock.Add(24*time.Hour - time.Minute)
	if s, err := st.WebSession(ctx, digest32("sws_s")); err != nil || s.Device.ID != opened.Device.ID {
		t.Fatalf("session before 24 h: %+v, %v", s, err)
	}
	devices, err := st.Devices(ctx, acc.Device.PlayerID)
	if err != nil || len(devices) != 1 || devices[0].ID != acc.Device.ID {
		t.Errorf("Devices lists %+v, %v; want the desk only", devices, err)
	}
	if e := entitlement(t, st, opened.Device); e.Seated {
		t.Errorf("the web session holds a seat")
	}
	clock.Add(2 * time.Minute)
	if _, err := st.WebSession(ctx, digest32("sws_s")); !errors.Is(err, store.ErrUnknownToken) {
		t.Errorf("session after 24 h 1 min: %v", err)
	}
	clock.Add(-time.Hour)
	if _, err := st.WebSession(ctx, digest32("sws_s")); !errors.Is(err, store.ErrUnknownToken) {
		t.Errorf("a closed session opened again: %v", err)
	}
	if _, err := st.DeviceByToken(ctx, tokenDigest("ssd_session_desk")); err != nil {
		t.Errorf("closing the session touched the desk: %v", err)
	}
}

// Follow-up review, E07-REQ-62: two clicks at once on one access link open
// one web session only.
func TestAccountLinkSingleUseUnderConcurrency(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	newTestClock(st, accountsStart)
	acc := newAccount(t, st, "Desk", "pc", "ssd_race_desk")
	if _, err := st.CreateAccountLink(ctx, acc.Device, digest32("sal_race")); err != nil {
		t.Fatal(err)
	}
	const clicks = 8
	errs := make(chan error, clicks)
	start := make(chan struct{})
	for i := 0; i < clicks; i++ {
		go func() {
			<-start
			_, err := st.OpenAccountLink(ctx, digest32("sal_race"), digest32(fmt.Sprintf("sws_race_%d", i)))
			errs <- err
		}()
	}
	close(start)
	opened := 0
	for i := 0; i < clicks; i++ {
		switch err := <-errs; {
		case err == nil:
			opened++
		case !errors.Is(err, store.ErrAccountLinkInvalid):
			t.Errorf("click: %v", err)
		}
	}
	if opened != 1 {
		t.Errorf("%d sessions opened by one link, want 1", opened)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM devices WHERE player_id = $1 AND type = 'web'`, acc.Device.PlayerID).Scan(&n); err != nil || n != 1 {
		t.Errorf("web session rows = %d, %v; want 1", n, err)
	}
}

// Follow-up review: the token of a web session never authenticates a
// Device on /v1, even with the shape of a device token.
func TestWebSessionTokenIsNoDeviceToken(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	newTestClock(st, accountsStart)
	acc := newAccount(t, st, "Desk", "pc", "ssd_v1_desk")
	if _, err := st.CreateAccountLink(ctx, acc.Device, digest32("sal_v1")); err != nil {
		t.Fatal(err)
	}
	if _, err := st.OpenAccountLink(ctx, digest32("sal_v1"), digest32("ssd_looks_like_a_device")); err != nil {
		t.Fatal(err)
	}
	if _, err := st.WebSession(ctx, digest32("ssd_looks_like_a_device")); err != nil {
		t.Fatalf("the web session is not open: %v", err)
	}
	if d, err := st.DeviceByToken(ctx, tokenDigest("ssd_looks_like_a_device")); !errors.Is(err, store.ErrUnknownToken) {
		t.Errorf("DeviceByToken of a web session = %+v, %v; want ErrUnknownToken", d, err)
	}
}

// Follow-up review: removing a Device closes the web sessions its access
// links opened, but the session that removes it; the sessions of the other
// Devices stay open.
func TestRemovingADeviceClosesItsWebSessions(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	newTestClock(st, accountsStart)
	acc := newAccount(t, st, "Desk", "pc", "ssd_rm_desk")
	lost := enroll(t, st, acc.Device.PlayerID, "Lost")
	open := func(issuer store.Device, name string) store.WebSession {
		t.Helper()
		if _, err := st.CreateAccountLink(ctx, issuer, digest32("sal_"+name)); err != nil {
			t.Fatal(err)
		}
		s, err := st.OpenAccountLink(ctx, digest32("sal_"+name), digest32("sws_"+name))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	isOpen := func(name string) bool {
		t.Helper()
		_, err := st.WebSession(ctx, digest32("sws_"+name))
		if err != nil && !errors.Is(err, store.ErrUnknownToken) {
			t.Fatal(err)
		}
		return err == nil
	}
	open(acc.Device, "desk")
	open(lost, "thief1")
	open(lost, "thief2")

	if _, err := st.RemoveDevice(ctx, acc.Device.PlayerID, lost.ID, acc.Device.ID); err != nil {
		t.Fatal(err)
	}
	if isOpen("thief1") || isOpen("thief2") {
		t.Error("a web session opened by the removed Device is still open")
	}
	if !isOpen("desk") {
		t.Error("the web session of another Device was closed")
	}

	// The session that removes the Device which opened it stays open; the
	// other sessions of that Device close.
	third := enroll(t, st, acc.Device.PlayerID, "Third")
	asking := open(third, "asking")
	open(third, "sibling")
	if _, err := st.RemoveDevice(ctx, acc.Device.PlayerID, third.ID, asking.Device.ID); err != nil {
		t.Fatal(err)
	}
	if !isOpen("asking") || isOpen("sibling") {
		t.Errorf("asking open %v, sibling open %v; want true, false", isOpen("asking"), isOpen("sibling"))
	}

	// Story 6.3 (DELETE /v1/devices/current): a Device that removes itself
	// gives no current Device, so every web session it opened closes; the
	// sessions of the other Devices stay, and the Device of another Player
	// is out of reach.
	console := enroll(t, st, acc.Device.PlayerID, "Console")
	open(console, "console1")
	open(console, "console2")
	other := newAccount(t, st, "Other", "pc", "ssd_rm_other")
	open(other.Device, "other")
	if _, err := st.RemoveDevice(ctx, acc.Device.PlayerID, other.Device.ID, ""); !errors.Is(err, store.ErrDeviceNotFound) {
		t.Errorf("removing the Device of another Player: %v, want ErrDeviceNotFound", err)
	}
	if d, err := st.RemoveDevice(ctx, console.PlayerID, console.ID, ""); err != nil || d.RemovedAt == nil {
		t.Fatalf("self removal: %+v, %v", d, err)
	}
	if isOpen("console1") || isOpen("console2") {
		t.Error("a web session opened by the Device that removed itself is still open")
	}
	if !isOpen("desk") || !isOpen("asking") || !isOpen("other") {
		t.Errorf("desk %v asking %v other %v, want the sessions of the other Devices open", isOpen("desk"), isOpen("asking"), isOpen("other"))
	}
}

// Follow-up review: opening a web session deletes the closed and expired
// sessions of the Player that no pairing code names, and keeps at most
// MaxWebSessions open.
func TestWebSessionsArePurgedAndBounded(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	clock := newTestClock(st, accountsStart)
	acc := newAccount(t, st, "Desk", "pc", "ssd_purge_desk")
	n := 0
	open := func() string {
		t.Helper()
		n++
		name := fmt.Sprintf("p%02d", n)
		if _, err := st.CreateAccountLink(ctx, acc.Device, digest32("sal_"+name)); err != nil {
			t.Fatal(err)
		}
		if _, err := st.OpenAccountLink(ctx, digest32("sal_"+name), digest32("sws_"+name)); err != nil {
			t.Fatal(err)
		}
		return name
	}
	rows := func() int {
		t.Helper()
		var c int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM devices WHERE player_id = $1 AND type = 'web'`, acc.Device.PlayerID).Scan(&c); err != nil {
			t.Fatal(err)
		}
		return c
	}

	// A closed session that approved a pairing code stays; another closed
	// session and an expired one go at the next opening.
	approver := open()
	sess, err := st.WebSession(ctx, digest32("sws_"+approver))
	if err != nil {
		t.Fatal(err)
	}
	newPairing(t, st, "PURGE234", "ssw_purge", "Deck")
	if _, err := st.ApprovePairing(ctx, tokenDigest("PURGE234"), sess.Device, approvalLeft); err != nil {
		t.Fatal(err)
	}
	if err := st.CloseWebSession(ctx, sess.Device.ID); err != nil {
		t.Fatal(err)
	}
	closed := open()
	closedSess, err := st.WebSession(ctx, digest32("sws_"+closed))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CloseWebSession(ctx, closedSess.Device.ID); err != nil {
		t.Fatal(err)
	}
	open() // expires below
	clock.Add(24 * time.Hour)
	open()
	if got := rows(); got != 2 {
		t.Errorf("%d web session rows after the purge, want 2 (the approver and the new one)", got)
	}

	// Beyond MaxWebSessions open, the oldest closes.
	var names []string
	for i := 0; i < store.MaxWebSessions+1; i++ {
		names = append(names, open())
	}
	if _, err := st.WebSession(ctx, digest32("sws_"+names[0])); !errors.Is(err, store.ErrUnknownToken) {
		t.Errorf("the oldest session is still open: %v", err)
	}
	if _, err := st.WebSession(ctx, digest32("sws_"+names[len(names)-1])); err != nil {
		t.Errorf("the newest session: %v", err)
	}
	var openCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM devices WHERE player_id = $1 AND type = 'web' AND removed_at IS NULL`, acc.Device.PlayerID).Scan(&openCount); err != nil {
		t.Fatal(err)
	}
	if openCount != store.MaxWebSessions {
		t.Errorf("%d web sessions open, want %d", openCount, store.MaxWebSessions)
	}
}

// E07-REQ-63, E07-REQ-69, INV-15: a key attached to an account finds it,
// even refunded; an unattached key opens no web session.
func TestKeyFindsItsAccountEvenRefunded(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	newTestClock(st, accountsStart)
	acc := newAccount(t, st, "Desk", "pc", "ssd_key_desk")
	ref, _ := purchaseRef(t, st, acc.Device.PlayerID)
	apply(t, st, paid("evt_k1", "ord_k1", billing.ProductLicence, ref, "ABCD-EFGH-1234"))
	apply(t, st, refund("evt_k1r", "ord_k1"))

	sess, err := st.WebSessionByKey(ctx, " abcd efgh-1234 ", digest32("sws_key"))
	if err != nil || sess.Device.PlayerID != acc.Device.PlayerID {
		t.Fatalf("WebSessionByKey = %+v, %v", sess, err)
	}
	rec, err := st.RecoverByKey(ctx, "abcdefgh1234", store.NewAccount{Name: "Deck", Type: "steam_deck", TokenSHA256: tokenDigest("ssd_key_deck")})
	if err != nil || rec.Outcome != protocol.KeyJoined || rec.Device.PlayerID != acc.Device.PlayerID || rec.LicenceState != protocol.LicenceRefunded {
		t.Fatalf("RecoverByKey = %+v, %v", rec, err)
	}
	if d, err := st.DeviceByToken(ctx, tokenDigest("ssd_key_deck")); err != nil || d.Type != "steam_deck" {
		t.Errorf("recovered device = %+v, %v", d, err)
	}

	apply(t, st, paid("evt_k2", "ord_k2", billing.ProductLicence, "", "LOOSE-KEY"))
	if _, err := st.WebSessionByKey(ctx, "loose-key", digest32("sws_loose")); !errors.Is(err, store.ErrLicenceKeyNotAttached) {
		t.Errorf("unattached key in a browser: %v", err)
	}
	for _, key := range []string{"INVENTED", "", " - ", string(make([]byte, 300))} {
		if _, err := st.WebSessionByKey(ctx, key, digest32("sws_x")); !errors.Is(err, store.ErrLicenceKeyUnknown) {
			t.Errorf("key %q: %v", key, err)
		}
	}
}

// E07-REQ-70, E07-REQ-78, OKR-2: the key of a preorder on a Device without
// an account creates an account whose licence is active, without a trial,
// and counts as a conversion.
func TestPreorderKeyCreatesActiveAccount(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	newTestClock(st, accountsStart)
	apply(t, st, paid("evt_p1", "ord_p1", billing.ProductPreorder, "", "PRE-0001"))
	apply(t, st, paid("evt_p2", "ord_p2", billing.ProductPreorder, "", "PRE-0002"))

	rec, err := st.RecoverByKey(ctx, "pre0001", store.NewAccount{Name: "New PC", TokenSHA256: tokenDigest("ssd_pre")})
	if err != nil || rec.Outcome != protocol.KeyCreated || rec.LicenceState != protocol.LicenceActive || rec.Device.Type != "pc" {
		t.Fatalf("RecoverByKey = %+v, %v", rec, err)
	}
	var trial *time.Time
	var state string
	if err := pool.QueryRow(ctx, `SELECT licence_state, trial_started_at FROM players WHERE id = $1`, rec.Device.PlayerID).Scan(&state, &trial); err != nil {
		t.Fatal(err)
	}
	if state != protocol.LicenceActive || trial != nil {
		t.Errorf("player: %s, trial %v; want active without a trial", state, trial)
	}
	if e := entitlement(t, st, rec.Device); e.State != protocol.LicenceActive || !e.Seated {
		t.Errorf("entitlement = %+v", e)
	}
	row := readPurchase(t, pool, "ord_p1", billing.ProductPreorder)
	if row.player == nil || *row.player != rec.Device.PlayerID || row.state != protocol.LicenceActive {
		t.Errorf("preorder after the key: %+v", row)
	}
	if c := counters(t, st); c.Conversions != 1 || c.Preorders != 2 {
		t.Errorf("counters = %+v", c)
	}

	// A second Device with the same key joins that account; no second
	// conversion.
	again, err := st.RecoverByKey(ctx, "PRE-0001", store.NewAccount{Name: "Deck", Type: "steam_deck", TokenSHA256: tokenDigest("ssd_pre2")})
	if err != nil || again.Outcome != protocol.KeyJoined || again.Device.PlayerID != rec.Device.PlayerID {
		t.Errorf("second recovery = %+v, %v", again, err)
	}
	// A preorder attached to an existing account converts too.
	acc := newAccount(t, st, "Trial", "pc", "ssd_trial")
	if res, err := st.RedeemLicenceKey(ctx, acc.Device.PlayerID, "pre-0002"); err != nil || res.Outcome != protocol.KeyAttached {
		t.Fatalf("RedeemLicenceKey = %+v, %v", res, err)
	}
	if c := counters(t, st); c.Conversions != 2 {
		t.Errorf("conversions = %d, want 2", c.Conversions)
	}
}

// E07-REQ-57, INV-15: a preorder converted by its key is the licence of
// the Player: the refund of its order makes the licence refunded.
func TestRefundOfAConvertedPreorder(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	newTestClock(st, accountsStart)
	apply(t, st, paid("evt_cp", "ord_cp", billing.ProductPreorder, "", "PRE-CONV"))
	rec, err := st.RecoverByKey(ctx, "PRE-CONV", store.NewAccount{Name: "PC", TokenSHA256: tokenDigest("ssd_conv")})
	if err != nil || rec.LicenceState != protocol.LicenceActive {
		t.Fatalf("RecoverByKey = %+v, %v", rec, err)
	}
	apply(t, st, refund("evt_cp_refund", "ord_cp"))
	var state string
	if err := pool.QueryRow(ctx, `SELECT licence_state FROM players WHERE id = $1`, rec.Device.PlayerID).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != protocol.LicenceRefunded {
		t.Errorf("licence = %s, want refunded", state)
	}
}

// E07-REQ-71, E07-REQ-72, E07-REQ-73, E07-REQ-74: a key attaches to the
// account in trial, which becomes active; the same key again is already
// attached; from another account it is refused and nothing changes; an
// invented key and a refunded unattached purchase are unknown.
func TestRedeemLicenceKeyRules(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	newTestClock(st, accountsStart)
	mine := newAccount(t, st, "Mine", "pc", "ssd_mine")
	theirs := newAccount(t, st, "Theirs", "pc", "ssd_theirs")
	apply(t, st, paid("evt_r1", "ord_r1", billing.ProductLicence, "", "KEY-AAAA-BBBB"))

	res, err := st.RedeemLicenceKey(ctx, mine.Device.PlayerID, " key aaaa-bbbb ")
	if err != nil || res != (store.KeyResult{Outcome: protocol.KeyAttached, LicenceState: protocol.LicenceActive}) {
		t.Fatalf("attach = %+v, %v", res, err)
	}
	row := readPurchase(t, pool, "ord_r1", billing.ProductLicence)
	if row.player == nil || *row.player != mine.Device.PlayerID {
		t.Errorf("purchase = %+v", row)
	}
	if res, err := st.RedeemLicenceKey(ctx, mine.Device.PlayerID, "KEYAAAABBBB"); err != nil || res.Outcome != protocol.KeyAlreadyAttached {
		t.Errorf("again = %+v, %v", res, err)
	}
	if _, err := st.RedeemLicenceKey(ctx, theirs.Device.PlayerID, "KEYAAAABBBB"); !errors.Is(err, store.ErrLicenceKeyOtherAccount) {
		t.Errorf("other account: %v", err)
	}
	if e := entitlement(t, st, theirs.Device); e.State != protocol.LicenceTrial {
		t.Errorf("the other account changed to %s", e.State)
	}

	apply(t, st, paid("evt_r2", "ord_r2", billing.ProductLicence, "", "KEY-REFUNDED"))
	apply(t, st, refund("evt_r2r", "ord_r2"))
	for _, key := range []string{"KEY-REFUNDED", "INVENTED-KEY"} {
		if _, err := st.RedeemLicenceKey(ctx, theirs.Device.PlayerID, key); !errors.Is(err, store.ErrLicenceKeyUnknown) {
			t.Errorf("%s: %v", key, err)
		}
		if _, err := st.RecoverByKey(ctx, key, store.NewAccount{Name: "X", TokenSHA256: tokenDigest("ssd_x" + key)}); !errors.Is(err, store.ErrLicenceKeyUnknown) {
			t.Errorf("%s from a new device: %v", key, err)
		}
	}
	if c := counters(t, st); c.Conversions != 0 {
		t.Errorf("a licence counted as a conversion: %+v", c)
	}
}
