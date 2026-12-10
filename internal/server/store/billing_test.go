package store_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/billing"
	"github.com/roketag33/syncsave/internal/server/store"
)

// purchaseRef issues a purchase reference for the Player of acc.
func purchaseRef(t *testing.T, st *store.Store, playerID string) (string, time.Time) {
	t.Helper()
	ref, digest := billing.NewReference()
	expires, err := st.CreatePurchaseRef(context.Background(), playerID, digest)
	if err != nil {
		t.Fatalf("CreatePurchaseRef: %v", err)
	}
	return ref, expires
}

func apply(t *testing.T, st *store.Store, ev billing.Event) bool {
	t.Helper()
	replayed, err := st.ApplyBillingEvent(context.Background(), "fake", ev)
	if err != nil {
		t.Fatalf("ApplyBillingEvent %s: %v", ev.ID, err)
	}
	return replayed
}

func paid(id, order string, product billing.Product, ref, key string) billing.Event {
	return billing.Event{ID: id, Kind: billing.KindPaid, OrderID: order, Products: []billing.Product{product}, Reference: ref, LicenceKey: key}
}

type purchaseRow struct {
	player       *string
	state        string
	key          []byte
	subscription *string
	created      time.Time
	refunded     *time.Time
}

func readPurchase(t *testing.T, pool *pgxpool.Pool, order string, product billing.Product) purchaseRow {
	t.Helper()
	var r purchaseRow
	if err := pool.QueryRow(context.Background(), `
		SELECT player_id::text, state, licence_key_sha256, subscription_id, created_at, refunded_at
		FROM purchases WHERE provider = 'fake' AND order_id = $1 AND product = $2`, order, string(product),
	).Scan(&r.player, &r.state, &r.key, &r.subscription, &r.created, &r.refunded); err != nil {
		t.Fatalf("read purchase %s/%s: %v", order, product, err)
	}
	return r
}

func refUsable(t *testing.T, st *store.Store, ref string) bool {
	t.Helper()
	ok, err := st.PurchaseRefUsable(context.Background(), billing.HashReference(ref))
	if err != nil {
		t.Fatalf("PurchaseRefUsable: %v", err)
	}
	return ok
}

func counters(t *testing.T, st *store.Store) store.SalesCounters {
	t.Helper()
	c, err := st.SalesCounters(context.Background())
	if err != nil {
		t.Fatalf("SalesCounters: %v", err)
	}
	return c
}

// E07-REQ-47: a reference is valid 24 h by the Service clock and names a
// Player that exists.
func TestPurchaseRefValidity(t *testing.T) {
	st, _ := setup(t)
	clock := newTestClock(st, accountsStart)
	acc := newAccount(t, st, "Desk", "pc", "ssd_ref")
	ref, expires := purchaseRef(t, st, acc.Device.PlayerID)
	if !expires.Equal(accountsStart.Add(store.PurchaseRefTTL)) || store.PurchaseRefTTL != 24*time.Hour {
		t.Errorf("expires = %v", expires)
	}
	if !refUsable(t, st, ref) {
		t.Fatal("new reference not usable")
	}
	clock.Add(24*time.Hour - time.Second)
	if !refUsable(t, st, ref) {
		t.Error("reference not usable before its expiry")
	}
	clock.Add(time.Second)
	if refUsable(t, st, ref) {
		t.Error("reference usable at its expiry")
	}
	other, _ := billing.NewReference()
	if refUsable(t, st, other) {
		t.Error("unknown reference usable")
	}
	_, digest := billing.NewReference()
	for _, player := range []string{unknownDevice, "nope"} {
		if _, err := st.CreatePurchaseRef(context.Background(), player, digest); err != store.ErrPlayerNotFound {
			t.Errorf("CreatePurchaseRef(%q) = %v, want ErrPlayerNotFound", player, err)
		}
	}
}

// E07-REQ-53, E07-REQ-52, INV-16: a paid licence with the reference of an
// account in trial makes it active at the Service time and consumes the
// reference; the same event again changes nothing; a seated Device may
// upload.
func TestPaidLicenceAttached(t *testing.T) {
	st, pool := setup(t)
	clock := newTestClock(st, accountsStart)
	acc := newAccount(t, st, "Desk", "pc", "ssd_attached")
	player := acc.Device.PlayerID
	ref, _ := purchaseRef(t, st, player)
	at := clock.Add(time.Hour)

	if apply(t, st, paid("evt_1", "ord_1", billing.ProductLicence, ref, "sync-aaaa-bbbb")) {
		t.Fatal("first delivery seen as a replay")
	}
	state, _, changed, _ := licenceRow(t, pool, player)
	if state != protocol.LicenceActive || !sameTime(changed, at) {
		t.Errorf("licence = %s changed %v, want active at %v", state, changed, at)
	}
	row := readPurchase(t, pool, "ord_1", billing.ProductLicence)
	want := billing.HashKey("SYNC AAAA BBBB")
	if row.player == nil || *row.player != player || row.state != "active" || !bytes.Equal(row.key, want[:]) || !row.created.Equal(at) {
		t.Errorf("purchase = %+v", row)
	}
	if refUsable(t, st, ref) {
		t.Error("the reference is still usable after the purchase")
	}
	if e := entitlement(t, st, acc.Device); e.Denial() != "" || e.UploadUntil(e.Now.Add(time.Hour)) == nil {
		t.Errorf("entitlement after purchase: %+v", e)
	}

	clock.Add(time.Hour)
	if !apply(t, st, paid("evt_1", "ord_1", billing.ProductLicence, ref, "sync-aaaa-bbbb")) {
		t.Error("replay not seen as one")
	}
	if _, _, again, _ := licenceRow(t, pool, player); !sameTime(again, at) {
		t.Errorf("replay changed the licence date to %v", again)
	}
	if c := counters(t, st); c.Licences != 1 {
		t.Errorf("counters after replay = %+v", c)
	}
	var events int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM billing_events`).Scan(&events); err != nil || events != 1 {
		t.Errorf("billing_events = %d (%v)", events, err)
	}
	// The same order under another event id is not applied twice.
	apply(t, st, paid("evt_1bis", "ord_1", billing.ProductLicence, ref, "sync-aaaa-bbbb"))
	if c := counters(t, st); c.Licences != 1 {
		t.Errorf("counters after a second event of the order = %+v", c)
	}
}

// E07-REQ-54, E07-REQ-55: without a usable reference the licence is kept
// unattached, active, with the digest of its key; a preorder is always
// unattached and preordered; no account changes. A confirmed purchase is
// never lost: expired, consumed or unknown references give an unattached
// purchase too.
func TestPaidUnattached(t *testing.T) {
	st, pool := setup(t)
	clock := newTestClock(st, accountsStart)
	acc := newAccount(t, st, "Desk", "pc", "ssd_unattached")
	player := acc.Device.PlayerID
	expired, _ := purchaseRef(t, st, player)
	clock.Add(25 * time.Hour)
	unknown, _ := billing.NewReference()

	cases := []struct {
		order, ref string
	}{{"ord_none", ""}, {"ord_expired", expired}, {"ord_unknown", unknown}, {"ord_malformed", "spr_nope"}}
	for i, c := range cases {
		apply(t, st, paid("evt_u"+c.order, c.order, billing.ProductLicence, c.ref, "KEY-"+string(rune('A'+i))))
		row := readPurchase(t, pool, c.order, billing.ProductLicence)
		if row.player != nil || row.state != "active" || len(row.key) != 32 {
			t.Errorf("%s: purchase = %+v", c.order, row)
		}
	}
	apply(t, st, paid("evt_pre", "ord_pre", billing.ProductPreorder, "", "PRE-1"))
	pre := readPurchase(t, pool, "ord_pre", billing.ProductPreorder)
	want := billing.HashKey("pre1")
	if pre.player != nil || pre.state != "preordered" || !bytes.Equal(pre.key, want[:]) {
		t.Errorf("preorder = %+v", pre)
	}
	// A preorder with a usable reference still stays unattached and
	// leaves the reference usable.
	ref, _ := purchaseRef(t, st, player)
	apply(t, st, paid("evt_pre2", "ord_pre2", billing.ProductPreorder, ref, "PRE-2"))
	if row := readPurchase(t, pool, "ord_pre2", billing.ProductPreorder); row.player != nil {
		t.Errorf("preorder attached: %+v", row)
	}
	if !refUsable(t, st, ref) {
		t.Error("a preorder consumed the reference")
	}
	// A licence without a key is kept without its digest.
	apply(t, st, paid("evt_nokey", "ord_nokey", billing.ProductLicence, "", ""))
	if row := readPurchase(t, pool, "ord_nokey", billing.ProductLicence); row.key != nil {
		t.Errorf("licence without key: %+v", row)
	}
	if state, _, _, _ := licenceRow(t, pool, player); state != protocol.LicenceTrial {
		t.Errorf("licence of the account = %s, want trial unchanged", state)
	}
	if c := counters(t, st); c.Licences != 5 || c.Preorders != 2 {
		t.Errorf("counters = %+v", c)
	}
	// No clear licence key is stored anywhere.
	var clear int
	if err := pool.QueryRow(context.Background(), `
		SELECT count(*) FROM purchases WHERE position(convert_to('PRE', 'UTF8') in licence_key_sha256) > 0`).Scan(&clear); err != nil || clear != 0 {
		t.Errorf("a clear key is stored (%d, %v)", clear, err)
	}
}

// E07-REQ-56, INV-16: the option bought with a reference ends one year
// later by the Service clock; its renewal, found by the subscription, ends
// one more year after the current end; after the end has passed, one year
// from the reception.
func TestHostingYears(t *testing.T) {
	st, pool := setup(t)
	clock := newTestClock(st, accountsStart)
	acc := newAccount(t, st, "Desk", "pc", "ssd_hosting")
	player := acc.Device.PlayerID
	ref, _ := purchaseRef(t, st, player)

	t0 := clock.Add(time.Hour)
	apply(t, st, billing.Event{ID: "h1", Kind: billing.KindPaid, OrderID: "oh1", SubscriptionID: "sub_1", Products: []billing.Product{billing.ProductHosting}, Reference: ref})
	if _, _, _, hosting := licenceRow(t, pool, player); !sameTime(hosting, t0.AddDate(1, 0, 0)) {
		t.Fatalf("hosting = %v, want %v", hosting, t0.AddDate(1, 0, 0))
	}
	row := readPurchase(t, pool, "oh1", billing.ProductHosting)
	if row.player == nil || *row.player != player || row.subscription == nil || *row.subscription != "sub_1" || row.key != nil {
		t.Errorf("hosting purchase = %+v", row)
	}
	if refUsable(t, st, ref) {
		t.Error("the reference is still usable")
	}

	clock.Add(300 * 24 * time.Hour)
	apply(t, st, billing.Event{ID: "h2", Kind: billing.KindPaid, OrderID: "oh2", SubscriptionID: "sub_1", Products: []billing.Product{billing.ProductHosting}})
	if _, _, _, hosting := licenceRow(t, pool, player); !sameTime(hosting, t0.AddDate(2, 0, 0)) {
		t.Errorf("after renewal hosting = %v, want %v", hosting, t0.AddDate(2, 0, 0))
	}

	late := clock.Set
	afterEnd := t0.AddDate(2, 0, 10)
	late(afterEnd)
	apply(t, st, billing.Event{ID: "h3", Kind: billing.KindPaid, OrderID: "oh3", SubscriptionID: "sub_1", Products: []billing.Product{billing.ProductHosting}})
	if _, _, _, hosting := licenceRow(t, pool, player); !sameTime(hosting, afterEnd.AddDate(1, 0, 0)) {
		t.Errorf("after a late renewal hosting = %v, want %v", hosting, afterEnd.AddDate(1, 0, 0))
	}

	// An option without a reference nor a known subscription is kept
	// unattached.
	apply(t, st, billing.Event{ID: "h4", Kind: billing.KindPaid, OrderID: "oh4", SubscriptionID: "sub_other", Products: []billing.Product{billing.ProductHosting}})
	if row := readPurchase(t, pool, "oh4", billing.ProductHosting); row.player != nil {
		t.Errorf("unknown subscription attached: %+v", row)
	}
	if c := counters(t, st); c.HostingYears != 4 {
		t.Errorf("counters = %+v", c)
	}
}

// E07-REQ-57, INV-15: a full refund of the licence makes it refunded and
// refuses new Versions; a refund of the option closes it now; nothing is
// deleted; an unknown order changes nothing; a replay counts once.
func TestRefunds(t *testing.T) {
	st, pool := setup(t)
	clock := newTestClock(st, accountsStart)
	acc := newAccount(t, st, "Desk", "pc", "ssd_refund")
	player := acc.Device.PlayerID
	ref, _ := purchaseRef(t, st, player)
	apply(t, st, paid("p1", "ord_l", billing.ProductLicence, ref, "K-1"))
	ref2, _ := purchaseRef(t, st, player)
	apply(t, st, billing.Event{ID: "p2", Kind: billing.KindPaid, OrderID: "ord_h", SubscriptionID: "sub", Products: []billing.Product{billing.ProductHosting}, Reference: ref2})

	at := clock.Add(48 * time.Hour)
	apply(t, st, billing.Event{ID: "r1", Kind: billing.KindRefund, OrderID: "ord_l"})
	state, _, changed, hosting := licenceRow(t, pool, player)
	if state != protocol.LicenceRefunded || !sameTime(changed, at) {
		t.Errorf("licence = %s at %v, want refunded at %v", state, changed, at)
	}
	if hosting == nil || !hosting.After(at) {
		t.Errorf("the licence refund closed the option: %v", hosting)
	}
	if e := entitlement(t, st, acc.Device); e.Denial() != protocol.CodeLicenceRefunded {
		t.Errorf("Denial = %q, want licence_refunded", e.Denial())
	}
	row := readPurchase(t, pool, "ord_l", billing.ProductLicence)
	if row.state != "refunded" || row.refunded == nil || !row.refunded.Equal(at) {
		t.Errorf("refunded purchase = %+v", row)
	}

	at2 := clock.Add(time.Hour)
	apply(t, st, billing.Event{ID: "r2", Kind: billing.KindRefund, OrderID: "ord_h"})
	if _, _, _, hosting := licenceRow(t, pool, player); !sameTime(hosting, at2) {
		t.Errorf("hosting after refund = %v, want %v", hosting, at2)
	}
	if !apply(t, st, billing.Event{ID: "r2", Kind: billing.KindRefund, OrderID: "ord_h"}) {
		t.Error("refund replay not seen")
	}
	apply(t, st, billing.Event{ID: "r3", Kind: billing.KindRefund, OrderID: "ord_unknown"})
	apply(t, st, billing.Event{ID: "r4", Kind: billing.KindIgnored})
	if c := counters(t, st); c != (store.SalesCounters{Licences: 1, HostingYears: 1, Refunds: 2}) {
		t.Errorf("counters = %+v", c)
	}
	var players, devices int
	if err := pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM players), (SELECT count(*) FROM devices WHERE removed_at IS NULL)`).Scan(&players, &devices); err != nil || players != 1 || devices != 1 {
		t.Errorf("players %d devices %d (%v)", players, devices, err)
	}
}

// A refunded licence stays active while another paid licence of the Player
// is not refunded.
func TestRefundKeepsAnotherLicence(t *testing.T) {
	st, pool := setup(t)
	newTestClock(st, accountsStart)
	acc := newAccount(t, st, "Desk", "pc", "ssd_two")
	player := acc.Device.PlayerID
	r1, _ := purchaseRef(t, st, player)
	apply(t, st, paid("a", "o_a", billing.ProductLicence, r1, "A"))
	r2, _ := purchaseRef(t, st, player)
	apply(t, st, paid("b", "o_b", billing.ProductLicence, r2, "B"))
	apply(t, st, billing.Event{ID: "ra", Kind: billing.KindRefund, OrderID: "o_a"})
	if state, _, _, _ := licenceRow(t, pool, player); state != protocol.LicenceActive {
		t.Errorf("licence = %s, want active", state)
	}
}

func TestApplyBillingEventRefusesBadInput(t *testing.T) {
	st, _ := setup(t)
	for _, ev := range []billing.Event{{Kind: billing.KindPaid}, {ID: "x", Kind: "other"}} {
		if _, err := st.ApplyBillingEvent(context.Background(), "fake", ev); err == nil {
			t.Errorf("ApplyBillingEvent(%+v) accepted", ev)
		}
	}
	if _, err := st.ApplyBillingEvent(context.Background(), "", billing.Event{ID: "x", Kind: billing.KindIgnored}); err == nil {
		t.Error("empty provider accepted")
	}
}

// E07-REQ-50: no column holds a card number nor any means of payment.
func TestNoPaymentMeansColumn(t *testing.T) {
	_, pool := setup(t)
	rows, err := pool.Query(context.Background(), `SELECT table_name || '.' || column_name FROM information_schema.columns WHERE table_schema = 'public'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		lower := strings.ToLower(name)
		for _, banned := range []string{"card", "iban", "bic", "cvc", "cvv", "pan", "payment_method", "account_number"} {
			for _, part := range strings.FieldsFunc(lower, func(r rune) bool { return r == '.' || r == '_' }) {
				if part == banned {
					t.Errorf("column %s looks like a means of payment", name)
				}
			}
			if banned == "payment_method" && strings.Contains(lower, banned) {
				t.Errorf("column %s looks like a means of payment", name)
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

// A second order of the same link (the licence, then the option from the
// same page) still attaches to the Player of the reference once it is
// consumed, until it expires.
func TestConsumedReferenceStillAttaches(t *testing.T) {
	st, pool := setup(t)
	newTestClock(st, accountsStart)
	acc := newAccount(t, st, "Desk", "pc", "ssd_twice")
	player := acc.Device.PlayerID
	ref, _ := purchaseRef(t, st, player)
	apply(t, st, paid("t1", "o_l", billing.ProductLicence, ref, "K-T"))
	apply(t, st, paid("t2", "o_h", billing.ProductHosting, ref, ""))
	if row := readPurchase(t, pool, "o_h", billing.ProductHosting); row.player == nil || *row.player != player {
		t.Errorf("second order of the link: %+v", row)
	}
	if _, _, _, hosting := licenceRow(t, pool, player); !sameTime(hosting, accountsStart.AddDate(1, 0, 0)) {
		t.Errorf("hosting = %v", hosting)
	}
	if refUsable(t, st, ref) {
		t.Error("the consumed reference is usable on the page again")
	}
}
