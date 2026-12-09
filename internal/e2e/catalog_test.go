package e2e

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/catalogtest"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/catalogsign"
	servercatalog "github.com/roketag33/syncsave/internal/server/catalog"
	"github.com/roketag33/syncsave/internal/server/store"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// Verify of the story 3.1 ticket: the test makes its key pair, publishes to
// the real Service a catalogue that adds sample-fork, sees a Daemon already
// open find it without a restart, then sees the Daemon refuse an envelope
// with a wrong signature served by the same Service.
func TestE2ESignedCatalogueReachesARunningDaemon(t *testing.T) {
	svc := startService(t)
	ctx := context.Background()
	token, _ := svc.enroll(t, "", "PC")
	pub, priv := catalogtest.NewKey(t)
	keys := catalogsign.NewKeySet(pub)

	appdata := t.TempDir()
	synthtest.EdenAndLichii(t, appdata)
	synthtest.SwitchSave(t, appdata, catalogtest.SampleFork, synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "fork progress"})
	dir := filepath.Join(t.TempDir(), "SyncSave")
	clock := &fakeClock{}
	dev, err := daemon.New(daemon.Config{
		StateDir: dir, GOOS: "windows", Getenv: synthtest.Env(appdata), Clock: clock, CatalogClock: clock,
		Processes:   func() (map[string]bool, error) { return map[string]bool{}, nil },
		TrustedKeys: keys,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dev.Enroll(ctx, svc.url, token); err != nil {
		t.Fatal(err)
	}
	emulators := func() []string {
		t.Helper()
		res, err := dev.Scan(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, e := range res.Emulators {
			ids = append(ids, e.Adapter)
		}
		return ids
	}
	catalog := func() daemon.CatalogResult {
		t.Helper()
		res, err := dev.Catalog(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	tick := func() state.CatalogCheck {
		t.Helper()
		if err := dev.CatalogTick(ctx); err != nil {
			t.Fatal(err)
		}
		c := catalog().LastCheck
		if c == nil {
			t.Fatal("no last_check after a check")
		}
		return *c
	}

	if ids := emulators(); !slices.Equal(ids, []string{"eden", "lichii"}) {
		t.Fatalf("emulators with the embedded catalogue: %v", ids)
	}
	// Nothing published yet.
	if c := tick(); c.Outcome != state.CatalogNonePublished {
		t.Fatalf("first check: %+v", c)
	}

	// The founder publishes catalogue 2, which adds sample-fork.
	env2 := catalogtest.Sign(t, catalogtest.Catalog(t, 2, catalogtest.AddSampleFork), priv)
	pubd, err := servercatalog.Publish(ctx, svc.st, keys, env2)
	if err != nil || !pubd.Stored || pubd.Version != 2 {
		t.Fatalf("publish v2 = %+v, %v", pubd, err)
	}

	// 24 h later on the monotonic clock, the Daemon already open takes it.
	clock.advance(24 * time.Hour)
	if c := tick(); c != (state.CatalogCheck{Outcome: state.CatalogAccepted, CatalogVersion: 2}) {
		t.Fatalf("check after the publication: %+v", c)
	}
	res := catalog()
	if res.Version != 2 || res.Origin != daemon.OriginReceived || len(res.NewEmulators) != 1 || res.NewEmulators[0].Adapter != catalogtest.SampleFork {
		t.Fatalf("catalogue in use: %+v", res)
	}
	if ids := emulators(); !slices.Equal(ids, []string{"eden", "lichii", catalogtest.SampleFork}) {
		t.Errorf("emulators with the received catalogue: %v", ids)
	}
	st, err := state.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	bound := false
	for _, b := range st.Bindings {
		bound = bound || (b.Adapter == catalogtest.SampleFork && b.TitleID == synthtest.TitleA)
	}
	if !bound || st.DetectionCatalogs[catalogtest.SampleFork] != 2 {
		t.Errorf("sample-fork bound %v, detected with catalogue %d", bound, st.DetectionCatalogs[catalogtest.SampleFork])
	}

	// An envelope with a wrong signature: the Service refuses to publish it...
	bad := catalogtest.Tamper(catalogtest.Sign(t, catalogtest.Catalog(t, 3, catalogtest.AddSampleFork), priv))
	_, err = servercatalog.Publish(ctx, svc.st, keys, bad)
	var refusal *servercatalog.Refusal
	if !errors.As(err, &refusal) || refusal.Code != catalogsign.CodeInvalidSignature || refusal.Status != http.StatusUnprocessableEntity {
		t.Fatalf("publish of a bad signature: %v", err)
	}
	if latest, err := svc.st.LatestCatalog(ctx); err != nil || latest.Version != 2 || !bytes.Equal(latest.Envelope, env2) {
		t.Fatalf("latest after a refusal: %d, %v", latest.Version, err)
	}
	// ...and when the database serves one anyway (altered behind the check),
	// the Daemon refuses it and keeps catalogue 2.
	if _, err := svc.st.PublishCatalog(ctx, store.CatalogRecord{Version: 3, KeyID: catalogsign.KeyID(pub), Envelope: bad}); err != nil {
		t.Fatal(err)
	}
	clock.advance(24 * time.Hour)
	if c := tick(); c != (state.CatalogCheck{Outcome: state.CatalogRefused, Code: catalogsign.CodeInvalidSignature}) {
		t.Fatalf("check of a bad signature: %+v", c)
	}
	if res := catalog(); res.Version != 2 || res.Origin != daemon.OriginReceived || len(res.NewEmulators) != 1 {
		t.Errorf("catalogue after the refusal: %+v", res)
	}
	if ids := emulators(); !slices.Equal(ids, []string{"eden", "lichii", catalogtest.SampleFork}) {
		t.Errorf("emulators after the refusal: %v", ids)
	}
	if n := len(svc.requests.of(token, http.MethodGet, "/v1/catalog")); n != 3 {
		t.Errorf("%d catalogue requests, want 3", n)
	}
}
