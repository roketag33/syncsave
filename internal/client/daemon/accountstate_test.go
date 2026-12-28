package daemon_test

import (
	"context"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Story 10.3, E10-REQ-14, INV-9: the account and its licence are read
// without any emulator; a removed Device is told, a Service out of reach
// changes nothing.
func TestRefreshAccount(t *testing.T) {
	ctx := context.Background()
	d := licensed(t)
	lists := d.svc.Calls("GET", "/v1/changes")

	d.svc.SetLicence(protocol.LicenceActive, true, "")
	if got, err := d.ops.AccountState(ctx); err != nil || !got.Linked || got.Licence.LicenceState != protocol.LicenceTrial {
		t.Fatalf("before the refresh: %+v, %v", got, err)
	}
	got, err := d.ops.RefreshAccount(ctx)
	if err != nil || !got.Linked || got.Removed || got.DeviceName == "" || got.Licence.LicenceState != protocol.LicenceActive {
		t.Fatalf("refresh: %+v, %v", got, err)
	}
	if n := d.svc.Calls("GET", "/v1/changes"); n != lists {
		t.Errorf("the refresh synchronised: %d calls, want %d", n, lists)
	}

	d.svc.Down()
	if _, err := d.ops.RefreshAccount(ctx); codeOf(err) != daemon.CodeServiceUnreachable {
		t.Errorf("Service down: %v", err)
	}
	if got, err := d.ops.AccountState(ctx); err != nil || !got.Linked || got.Licence.LicenceState != protocol.LicenceActive {
		t.Errorf("after a failed refresh: %+v, %v", got, err)
	}
	d.svc.Up()

	if _, err := d.ops.Unpair(ctx); err != nil {
		t.Fatal(err)
	}
	if got, err := d.ops.AccountState(ctx); err != nil || got.Linked {
		t.Errorf("after the unpairing: %+v, %v", got, err)
	}
}

// A Device removed from another one learns it at its next refresh.
func TestRefreshAccountOfARemovedDevice(t *testing.T) {
	ctx := context.Background()
	svc := servicetest.New(t)
	a, b := newFixture(t), newFixture(t)
	a.enroll(svc)
	b.enrollToken(svc, servicetest.Token2)
	if _, err := a.ops.RemoveDevice(ctx, servicetest.DeviceID2); err != nil {
		t.Fatal(err)
	}
	if got, err := b.ops.RefreshAccount(ctx); err != nil || !got.Removed {
		t.Errorf("refresh of a removed device: %+v, %v", got, err)
	}
}
