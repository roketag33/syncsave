package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/server/billing"
	"github.com/roketag33/syncsave/internal/server/pgtest"
	"github.com/roketag33/syncsave/internal/server/store"
)

// E01-REQ-25, OKR-1: admin counters prints the signups, the communities and
// the signups by community, device family and title variant; an empty
// waitlist prints empty sections and an extra argument is refused.
func TestAdminCounters(t *testing.T) {
	dbURL := pgtest.NewDatabase(t)
	t.Setenv("SYNCSAVE_DATABASE_URL", dbURL)
	t.Setenv("SYNCSAVE_DATABASE_URL_FILE", "")
	t.Setenv("SYNCSAVE_BILLING_PROVIDER", "")

	var stdout, stderr bytes.Buffer
	if code := run([]string{"admin", "counters"}, &stdout, &stderr); code != 0 {
		t.Fatalf("empty: exit code %d; stderr %s", code, stderr.String())
	}
	if want := "signups: 0\ncommunities: 0\nby_community:\nby_device_family:\nby_title_variant:\npreorders_paid: 0\npreorders_paid_by_formula:\npreorders_price_mismatch: 0\n"; stdout.String() != want {
		t.Errorf("empty:\n%s\nwant:\n%s", stdout.String(), want)
	}

	ctx := context.Background()
	st, err := store.Open(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	signup := func(email, community, variant string, devices []string) {
		t.Helper()
		token, _, err := st.CreateSignup(ctx, store.NewSignup{
			Email: email, Language: "en", TitleVariant: variant, Community: community, ConsentVersion: "test-1",
		})
		if err != nil {
			t.Fatalf("CreateSignup %s: %v", email, err)
		}
		if devices == nil {
			return
		}
		if ok, err := st.SaveSurvey(ctx, token, store.SurveyAnswers{Devices: devices}); err != nil || !ok {
			t.Fatalf("SaveSurvey %s: %v, %v", email, ok, err)
		}
	}
	signup("one@example.com", "essai", "a", []string{"steam_deck", "windows_pc"})
	signup("two@example.com", "reddit", "b", []string{"steam_deck"})
	signup("three@example.com", "", "a", nil)
	// E01-REQ-26, OKR-2: one preorder paid per formula, and one refunded.
	preorder := func(id, order string, f billing.Formula) {
		t.Helper()
		ev := billing.Event{ID: id, Kind: billing.KindPaid, OrderID: order, Products: []billing.Product{billing.ProductPreorder}, Formula: f}
		if _, err := st.ApplyBillingEvent(ctx, "polar", ev); err != nil {
			t.Fatalf("preorder %s: %v", id, err)
		}
	}
	preorder("evt_h", "ord_h", billing.FormulaHosted)
	preorder("evt_l", "ord_l", billing.FormulaLicence)
	preorder("evt_r", "ord_r", billing.FormulaLicence)
	if _, err := st.ApplyBillingEvent(ctx, "polar", billing.Event{ID: "evt_refund", Kind: billing.KindRefund, OrderID: "ord_r"}); err != nil {
		t.Fatalf("refund: %v", err)
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"admin", "counters"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code %d; stderr %s", code, stderr.String())
	}
	want := `signups: 3
communities: 2
by_community:
  (none): 1
  essai: 1
  reddit: 1
by_device_family:
  (no answer): 1
  steam_deck: 2
  windows_pc: 1
by_title_variant:
  a: 2
  b: 1
preorders_paid: 2
preorders_paid_by_formula:
  hosted: 1
  licence: 1
preorders_price_mismatch: 0
`
	if stdout.String() != want {
		t.Errorf("counters:\n%s\nwant:\n%s", stdout.String(), want)
	}

	// A preorder whose order carried no formula counts under (unknown).
	preorder("evt_u", "ord_u", "")
	stdout.Reset()
	if code := run([]string{"admin", "counters"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code %d; stderr %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "preorders_paid: 3\npreorders_paid_by_formula:\n  (unknown): 1\n  hosted: 1\n  licence: 1\n") {
		t.Errorf("unknown formula:\n%s", stdout.String())
	}

	// A preorder at the price shown does not count as a mismatch; one whose
	// list price at the provider drifted, or is in another currency, does.
	priced := func(id, order string, seen, list int, currency string) {
		t.Helper()
		ev := billing.Event{ID: id, Kind: billing.KindPaid, OrderID: order, Products: []billing.Product{billing.ProductPreorder},
			Formula: billing.FormulaLicence, PriceCents: seen, ListCents: list, Currency: currency}
		if _, err := st.ApplyBillingEvent(ctx, "polar", ev); err != nil {
			t.Fatalf("preorder %s: %v", id, err)
		}
	}
	priced("evt_same", "ord_same", 900, 900, "eur")
	priced("evt_drift", "ord_drift", 900, 1900, "eur")
	priced("evt_usd", "ord_usd", 900, 900, "usd")
	stdout.Reset()
	if code := run([]string{"admin", "counters"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code %d; stderr %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "preorders_paid: 6\n") || !strings.Contains(stdout.String(), "preorders_price_mismatch: 2\n") {
		t.Errorf("price mismatch:\n%s", stdout.String())
	}

	// A survey answered without any device counts as no answer.
	signup("four@example.com", "essai", "b", []string{})
	stdout.Reset()
	if code := run([]string{"admin", "counters"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code %d; stderr %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "  (no answer): 2\n") || !strings.Contains(stdout.String(), "  essai: 2\n") {
		t.Errorf("survey without device:\n%s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"admin", "counters", "extra"}, &stdout, &stderr); code != 2 {
		t.Errorf("extra argument: exit code %d, want 2", code)
	}
	if stdout.Len() != 0 || !strings.Contains(stderr.String(), "Usage:") {
		t.Errorf("extra argument: stdout %q, stderr %q", stdout.String(), stderr.String())
	}
}
