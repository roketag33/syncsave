package daemon_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
)

// Story 7.4: the purchase link is the address of the Service the Device is
// linked to joined with the path the Service gives, with the expiry of the
// Service clock; a Device not linked gets not_enrolled without a request,
// and a Service without a payment provider purchase_unavailable.
func TestPurchaseLink(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.ops.PurchaseLink(ctx); codeOf(err) != daemon.CodeNotEnrolled {
		t.Errorf("purchase link before enrolment: %v, want not_enrolled", err)
	}
	if n := svc.Calls(http.MethodPost, "/v1/purchases"); n != 0 {
		t.Errorf("%d purchase requests before enrolment", n)
	}

	f.enroll(svc)
	link, err := f.ops.PurchaseLink(ctx)
	if err != nil {
		t.Fatal(err)
	}
	refs := svc.PurchaseRefs()
	if len(refs) != 1 || len(refs[0]) != len("spr_")+43 {
		t.Fatalf("references issued: %q", refs)
	}
	wantExpiry := svc.Now().UTC().Truncate(time.Second).Add(servicetest.PurchaseValidity).Format(time.RFC3339)
	if want := svc.URL + "/buy?ref=" + refs[0]; link.URL != want || link.ExpiresAt != wantExpiry {
		t.Errorf("purchase link = %+v; want %s expiring at %s", link, want, wantExpiry)
	}
	// Every request gives a new single-use reference.
	again, err := f.ops.PurchaseLink(ctx)
	if err != nil || again.URL == link.URL || len(svc.PurchaseRefs()) != 2 {
		t.Errorf("second purchase link = %+v, %v; references %q", again, err, svc.PurchaseRefs())
	}

	svc.SetPurchasesUnavailable(true)
	if _, err := f.ops.PurchaseLink(ctx); codeOf(err) != daemon.CodePurchaseUnavailable {
		t.Errorf("without a payment provider: %v, want purchase_unavailable", err)
	}
	svc.SetPurchasesUnavailable(false)

	svc.Down()
	if _, err := f.ops.PurchaseLink(ctx); codeOf(err) != daemon.CodeServiceUnreachable {
		t.Errorf("Service down: %v, want service_unreachable", err)
	}
	svc.Up()
}

// Story 7.4: a path that does not stay on the Service is refused as a
// service_error; the Daemon never hands such a link to the player.
func TestPurchaseLinkRefusesForeignPath(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	f.enroll(svc)
	for _, p := range []string{
		"buy?ref=spr_x", "//evil.example/buy", `/\evil.example/buy`, "https://evil.example/buy", "/buy?ref=a b\x00",
	} {
		svc.SetPurchasePath(p)
		link, err := f.ops.PurchaseLink(context.Background())
		if codeOf(err) != daemon.CodeServiceError {
			t.Errorf("path %q: %+v, %v; want service_error", p, link, err)
		}
		if err != nil && strings.Contains(err.Error(), "evil.example") {
			t.Errorf("path %q: the message quotes the path: %v", p, err)
		}
	}
	svc.SetPurchasePath("")
	if _, err := f.ops.PurchaseLink(context.Background()); err != nil {
		t.Errorf("generated path again: %v", err)
	}
}

// Story 7.4: a Service served under a path prefix keeps the prefix in the
// link, whether or not its address was given with a trailing "/".
func TestPurchaseLinkKeepsPathPrefix(t *testing.T) {
	svc := servicetest.New(t)
	target, err := url.Parse(svc.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httptest.NewServer(http.StripPrefix("/base", httputil.NewSingleHostReverseProxy(target)))
	t.Cleanup(proxy.Close)

	f := newFixture(t)
	if _, err := f.ops.Enroll(context.Background(), proxy.URL+"/base/", servicetest.Token); err != nil {
		t.Fatal(err)
	}
	link, err := f.ops.PurchaseLink(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	refs := svc.PurchaseRefs()
	if len(refs) != 1 {
		t.Fatalf("references issued: %q", refs)
	}
	if want := proxy.URL + "/base/buy?ref=" + refs[0]; link.URL != want {
		t.Errorf("purchase link = %s, want %s", link.URL, want)
	}
}
