package store_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/billing"
	"github.com/roketag33/syncsave/internal/server/billing/billingtest"
	"github.com/roketag33/syncsave/internal/server/store"
)

// preorderRow is the preorder of an order as the table keeps it.
type preorderRow struct {
	player  *string
	state   string
	formula *string
	price   *int
	list    *int
	curr    *string
}

func readPreorder(t *testing.T, pool *pgxpool.Pool, provider, order string) preorderRow {
	t.Helper()
	var r preorderRow
	if err := pool.QueryRow(context.Background(), `
		SELECT player_id::text, state, formula, price_cents, list_cents, currency
		FROM purchases WHERE provider = $1 AND order_id = $2 AND product = 'preorder'`, provider, order,
	).Scan(&r.player, &r.state, &r.formula, &r.price, &r.list, &r.curr); err != nil {
		t.Fatalf("read preorder %s/%s: %v", provider, order, err)
	}
	return r
}

func countRows(t *testing.T, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

// deliver posts a webhook signed by s to a handler backed by the store.
func deliver(t *testing.T, h http.Handler, s billingtest.Signer, w billingtest.Webhook, secret string) int {
	t.Helper()
	hdr, body := s.Sign(w, secret, billingtest.ConformanceNow)
	req := httptest.NewRequest(http.MethodPost, billing.WebhookPath, bytes.NewReader(body))
	for k, v := range hdr {
		req.Header[k] = v
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

// E01-REQ-21, E01-REQ-22, E01-REQ-23, INV-16: a signed paid order of the
// preorder with hosting is recorded once as an unattached preorder of the
// hosted formula at the price seen, with no year of the hosted option; a
// webhook signed by another secret writes nothing; a replay changes
// nothing; a signed refund marks it refunded at the Service time.
func TestPreorderThroughTheWebhook(t *testing.T) {
	for _, s := range billingtest.Signers() {
		t.Run(s.Name(), func(t *testing.T) {
			st, pool := setup(t)
			clock := newTestClock(st, accountsStart)
			p, err := s.Provider()
			if err != nil {
				t.Fatal(err)
			}
			h := billing.NewWebhookHandler(p, st, func() time.Time { return billingtest.ConformanceNow }, nil)
			hosted := billingtest.Webhook{
				What: billingtest.Paid, EventID: "evt_pre_h", OrderID: "ord_pre_h", Product: billing.ProductPreorderHosted,
				LicenceKey: "SYNC-PRE-HOST", Formula: billing.FormulaHosted, PriceEUR: 21, ListCents: 2100, Currency: "EUR",
			}

			if code := deliver(t, h, s, hosted, billingtest.WrongSecret); code != http.StatusBadRequest {
				t.Fatalf("wrong secret: %d", code)
			}
			if n := countRows(t, pool, `SELECT count(*) FROM purchases`) + countRows(t, pool, `SELECT count(*) FROM billing_events`); n != 0 {
				t.Fatalf("a wrong signature wrote %d rows", n)
			}

			for i := 0; i < 2; i++ {
				if code := deliver(t, h, s, hosted, billingtest.Secret); code != http.StatusOK {
					t.Fatalf("delivery %d: %d", i+1, code)
				}
			}
			row := readPreorder(t, pool, s.Name(), "ord_pre_h")
			if row.player != nil || row.state != protocol.LicencePreordered {
				t.Errorf("preorder = %+v, want unattached and preordered", row)
			}
			if row.formula == nil || *row.formula != "hosted" || row.price == nil || *row.price != 2100 {
				t.Errorf("formula %v, price %v; want hosted at 2100 cents", row.formula, row.price)
			}
			if row.list == nil || *row.list != 2100 || row.curr == nil || *row.curr != "eur" {
				t.Errorf("list price %v %v; want 2100 eur", row.list, row.curr)
			}
			if n := countRows(t, pool, `SELECT count(*) FROM purchases WHERE order_id = 'ord_pre_h'`); n != 1 {
				t.Errorf("%d rows for the order, want the preorder alone (no year of hosting)", n)
			}

			// A replay of the order under another event id changes nothing.
			hosted.EventID = "evt_pre_h_again"
			if code := deliver(t, h, s, hosted, billingtest.Secret); code != http.StatusOK {
				t.Fatalf("replay: %d", code)
			}
			if n := countRows(t, pool, `SELECT count(*) FROM purchases WHERE product = 'preorder'`); n != 1 {
				t.Errorf("%d preorders after a replay, want 1", n)
			}

			clock.Add(time.Hour)
			refund := billingtest.Webhook{What: billingtest.Refund, EventID: "evt_pre_r", OrderID: "ord_pre_h"}
			if code := deliver(t, h, s, refund, billingtest.Secret); code != http.StatusOK {
				t.Fatalf("refund: %d", code)
			}
			var refunded *time.Time
			if err := pool.QueryRow(context.Background(), `
				SELECT refunded_at FROM purchases WHERE provider = $1 AND order_id = 'ord_pre_h'`, s.Name()).Scan(&refunded); err != nil {
				t.Fatal(err)
			}
			if row := readPreorder(t, pool, s.Name(), "ord_pre_h"); row.state != "refunded" || !sameTime(refunded, accountsStart.Add(time.Hour)) {
				t.Errorf("after the refund: %+v at %v", row, refunded)
			}
		})
	}
}

// A preorder whose order carries no price, or another formula, keeps its
// formula from the product and no price; the table refuses a formula on
// another product.
func TestPreorderWithoutPriceSeen(t *testing.T) {
	st, pool := setup(t)
	newTestClock(st, accountsStart)
	apply(t, st, billing.Event{ID: "e1", Kind: billing.KindPaid, OrderID: "o1", Products: []billing.Product{billing.ProductPreorder}, Formula: billing.FormulaLicence})
	if row := readPreorder(t, pool, "fake", "o1"); row.formula == nil || *row.formula != "licence" || row.price != nil {
		t.Errorf("preorder = %+v, want licence without price", row)
	}
	apply(t, st, billing.Event{ID: "e2", Kind: billing.KindPaid, OrderID: "o2", Products: []billing.Product{billing.ProductPreorder}})
	if row := readPreorder(t, pool, "fake", "o2"); row.formula != nil || row.price != nil {
		t.Errorf("preorder = %+v, want no formula nor price", row)
	}
	// Formula and price belong to a preorder only.
	apply(t, st, billing.Event{ID: "e3", Kind: billing.KindPaid, OrderID: "o3", Products: []billing.Product{billing.ProductLicence}, Formula: billing.FormulaHosted, PriceCents: 900})
	if n := countRows(t, pool, `SELECT count(*) FROM purchases WHERE order_id = 'o3' AND (formula IS NOT NULL OR price_cents IS NOT NULL)`); n != 0 {
		t.Error("a licence kept a formula or a price")
	}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO purchases (provider, order_id, product, state, created_at, formula)
		VALUES ('fake', 'o4', 'licence', 'active', now(), 'hosted')`); err == nil {
		t.Error("the table accepted a formula on a licence")
	}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO purchases (provider, order_id, product, state, created_at, formula)
		VALUES ('fake', 'o5', 'preorder', 'preordered', now(), 'lifetime')`); err == nil {
		t.Error("the table accepted an unknown formula")
	}
}

// E01-REQ-26, OKR-2: the counters hold the preorders paid and not refunded,
// by formula, an unknown formula under the empty key; the waitlist is not
// touched by a payment.
func TestPreorderCounters(t *testing.T) {
	st, _ := setup(t)
	newTestClock(st, accountsStart)
	ctx := context.Background()
	if _, _, err := st.CreateSignup(ctx, store.NewSignup{Email: "a@example.com", Language: "fr", TitleVariant: "a", ConsentVersion: "test-1"}); err != nil {
		t.Fatal(err)
	}
	c, err := st.SignupCounters(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if c.PreordersPaid != 0 || len(c.PreordersByFormula) != 0 {
		t.Errorf("no preorder: %d %+v", c.PreordersPaid, c.PreordersByFormula)
	}
	preorder := func(id, order string, f billing.Formula) {
		apply(t, st, billing.Event{ID: id, Kind: billing.KindPaid, OrderID: order, Products: []billing.Product{billing.ProductPreorder}, Formula: f, PriceCents: 900})
	}
	preorder("p1", "o_h", billing.FormulaHosted)
	preorder("p2", "o_l", billing.FormulaLicence)
	preorder("p3", "o_r", billing.FormulaLicence)
	preorder("p4", "o_u", "")
	apply(t, st, paid("p5", "o_lic", billing.ProductLicence, "", "K-1"))
	apply(t, st, billing.Event{ID: "r1", Kind: billing.KindRefund, OrderID: "o_r"})

	c, err = st.SignupCounters(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if c.PreordersPaid != 3 {
		t.Errorf("PreordersPaid = %d, want 3", c.PreordersPaid)
	}
	want := []store.Count{{Key: "", Signups: 1}, {Key: "hosted", Signups: 1}, {Key: "licence", Signups: 1}}
	if len(c.PreordersByFormula) != len(want) {
		t.Fatalf("PreordersByFormula = %+v, want %+v", c.PreordersByFormula, want)
	}
	for i := range want {
		if c.PreordersByFormula[i] != want[i] {
			t.Errorf("PreordersByFormula = %+v, want %+v", c.PreordersByFormula, want)
		}
	}
	if c.Signups != 1 {
		t.Errorf("Signups = %d, want 1: a payment never touches the waitlist", c.Signups)
	}
}
