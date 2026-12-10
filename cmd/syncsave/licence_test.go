package main

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
)

// purchaseExec answers PurchaseLink with a canned result and counts the
// calls. The other operations are not called.
type purchaseExec struct {
	daemon.Executor

	mu    sync.Mutex
	calls int
	link  daemon.PurchaseLink
	err   error
}

func (f *purchaseExec) PurchaseLink(context.Context) (daemon.PurchaseLink, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.link, f.err
}

func (f *purchaseExec) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// Story 7.4: syncsave licence buy prints the purchase link of the Daemon
// and its expiry; it takes no argument, and a refusal of the Daemon exits
// 1 with its message.
func TestLicenceBuyCommand(t *testing.T) {
	dv := newDevice(t)
	f := &purchaseExec{link: daemon.PurchaseLink{
		URL:       "https://sync.example/buy?ref=spr_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		ExpiresAt: "2026-12-02T12:00:00Z",
	}}
	r := dv.runWith(f, "licence", "buy")
	want := "Open this link to buy the licence or the hosted option:\n" + f.link.URL +
		"\nThe link works once and expires at 2026-12-02T12:00:00Z.\n"
	if r.code != 0 || r.stdout != want {
		t.Errorf("licence buy (code %d):\n%q\nwant\n%q\n%s", r.code, r.stdout, want, r.stderr)
	}

	for _, args := range [][]string{{"licence"}, {"licence", "sell"}, {"licence", "buy", "extra"}, {"licence", "buy", "--nope"}} {
		if r := dv.runWith(f, args...); r.code != 2 {
			t.Errorf("%v: exit code %d, want 2 (stderr %q)", args, r.code, r.stderr)
		}
	}
	if n := f.count(); n != 1 {
		t.Errorf("a refused command reached the Daemon: %d calls", n)
	}

	f.err = &daemon.OpError{Code: daemon.CodePurchaseUnavailable, Message: "this Service sells nothing: its administrator has not configured a payment provider"}
	if r := dv.runWith(f, "licence", "buy"); r.code != 1 || !strings.Contains(r.stderr, "sells nothing") || r.stdout != "" {
		t.Errorf("purchase_unavailable (code %d): %q %q", r.code, r.stdout, r.stderr)
	}
	if !strings.Contains(usage, "syncsave licence buy") {
		t.Errorf("the help lacks syncsave licence buy")
	}
}

// Story 7.4: on a real state folder, licence buy prints the address of the
// Service joined with the path of its single-use reference, and the expiry
// of the Service clock.
func TestLicenceBuyPrintsTheServiceLink(t *testing.T) {
	svc := servicetest.New(t)
	dv := newDevice(t)
	dv.enroll(svc)
	r := dv.run("", "licence", "buy")
	refs := svc.PurchaseRefs()
	if r.code != 0 || len(refs) != 1 {
		t.Fatalf("licence buy (code %d): %s %s; references %q", r.code, r.stdout, r.stderr, refs)
	}
	expires := svc.Now().UTC().Truncate(time.Second).Add(servicetest.PurchaseValidity).Format(time.RFC3339)
	if !strings.Contains(r.stdout, "\n"+svc.URL+"/buy?ref="+refs[0]+"\n") || !strings.Contains(r.stdout, "expires at "+expires+".") {
		t.Errorf("licence buy:\n%s", r.stdout)
	}

	svc.SetPurchasesUnavailable(true)
	if r := dv.run("", "licence", "buy"); r.code != 1 || !strings.Contains(r.stderr, "payment provider") {
		t.Errorf("without a payment provider (code %d): %q", r.code, r.stderr)
	}
}
