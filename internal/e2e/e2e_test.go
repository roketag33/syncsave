// Package e2e runs the Daemon operations against the real Service: /v1 API,
// Postgres (embedded, pgtest) and the file driver of the BlobStore. It is
// the Verify of the ticket in a test, with synthetic save folders only.
package e2e

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/blob/fsblob"
	"github.com/roketag33/syncsave/internal/server/pgtest"
	"github.com/roketag33/syncsave/internal/server/store"
	"github.com/roketag33/syncsave/internal/synthtest"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

type service struct {
	url      string
	st       *store.Store
	pool     *pgxpool.Pool
	blobRoot string
}

func startService(t *testing.T) *service {
	t.Helper()
	ctx := context.Background()
	dbURL := pgtest.NewDatabase(t)
	st, err := store.Open(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	root := t.TempDir()
	blobs, err := fsblob.New(root)
	if err != nil {
		t.Fatal(err)
	}
	h, err := api.New(api.Options{Store: st, Blobs: blobs})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &service{url: srv.URL, st: st, pool: pool, blobRoot: root}
}

// enroll creates a Device of player (a new Player when empty) and returns
// its token, as `syncsave-server admin enroll` does.
func (s *service) enroll(t *testing.T, player, name string) (token, playerID string) {
	t.Helper()
	token, digest := api.NewDeviceToken()
	d, err := s.st.EnrollDevice(context.Background(), store.NewDevice{PlayerID: player, Name: name, TokenSHA256: digest[:]})
	if err != nil {
		t.Fatal(err)
	}
	return token, d.PlayerID
}

func (s *service) blobExists(t *testing.T, player, id string) bool {
	t.Helper()
	key, err := version.BlobKey(player, id)
	if err != nil {
		t.Fatal(err)
	}
	_, err = os.Stat(filepath.Join(s.blobRoot, filepath.FromSlash(key)))
	return err == nil
}

// newDaemon returns the operations of a Windows device whose APPDATA is a
// temporary folder.
func newDaemon(t *testing.T, appdata string) (*daemon.Ops, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "SyncSave")
	ops, err := daemon.New(daemon.Config{
		StateDir: dir,
		GOOS:     "windows",
		Getenv:   synthtest.Env(appdata),
	})
	if err != nil {
		t.Fatal(err)
	}
	return ops, dir
}

func byKey(res daemon.PushResult) map[string]daemon.PushItem {
	out := map[string]daemon.PushItem{}
	for _, it := range res.Items {
		out[it.Adapter+"/"+it.Key.TitleID] = it
	}
	return out
}

// Verify of the ticket: device A scans Eden and Lichii and pushes; device B
// of the same Player pushes another content for game A from a base that is
// no longer the Head: 409, a Conflict with both Versions, both archives
// kept; the same push again reuses the Conflict; game B, identical, stays
// a single Version.
func TestE2EScanPushConflict(t *testing.T) {
	svc := startService(t)
	ctx := context.Background()
	tokenA, player := svc.enroll(t, "", "PC")
	tokenB, _ := svc.enroll(t, player, "Deck")

	appA := t.TempDir()
	synthtest.EdenAndLichii(t, appA)
	devA, _ := newDaemon(t, appA)
	if _, err := devA.Enroll(ctx, svc.url, tokenA); err != nil {
		t.Fatal(err)
	}
	scan, err := devA.Scan(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(scan.Emulators) != 2 || len(scan.Saves) != 2 || len(scan.Saves[0].Bindings) != 2 {
		t.Fatalf("scan of A: %+v", scan)
	}
	resA, err := devA.Push(ctx)
	if err != nil {
		t.Fatal(err)
	}
	itemsA := byKey(resA)
	if len(itemsA) != 4 {
		t.Fatalf("push of A: %+v", resA)
	}
	for k, it := range itemsA {
		if it.Status != daemon.StatusPushed {
			t.Errorf("push of A, %s: %+v", k, it)
		}
	}
	headA := itemsA["eden/"+synthtest.TitleA].VersionID
	if !svc.blobExists(t, player, headA) {
		t.Errorf("archive of %s is not at its blob key", headA)
	}
	resA, err = devA.Push(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for k, it := range byKey(resA) {
		if it.Status != daemon.StatusUpToDate {
			t.Errorf("second push of A, %s: %+v", k, it)
		}
	}

	appB := t.TempDir()
	synthtest.SwitchSave(t, appB, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{
		"save.bin": "progress of game A on the Deck", "prod.keys": "never sent",
	})
	synthtest.SwitchSave(t, appB, "eden", synthtest.ProfileA, synthtest.TitleB, map[string]string{"save.bin": "progress of game B"})
	devB, stateB := newDaemon(t, appB)
	if _, err := devB.Enroll(ctx, svc.url, tokenB); err != nil {
		t.Fatal(err)
	}
	if _, err := devB.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	resB, err := devB.Push(ctx)
	if err != nil {
		t.Fatal(err)
	}
	itemsB := byKey(resB)
	conflictA := itemsB["eden/"+synthtest.TitleA]
	if conflictA.Status != daemon.StatusConflict || conflictA.Head != headA || conflictA.ConflictID == "" {
		t.Fatalf("stale push of B: %+v", conflictA)
	}
	if itB := itemsB["eden/"+synthtest.TitleB]; itB.Status != daemon.StatusPushed || itB.VersionID != itemsA["eden/"+synthtest.TitleB].VersionID {
		t.Errorf("identical game B on B: %+v", itB)
	}
	if !svc.blobExists(t, player, conflictA.VersionID) || !svc.blobExists(t, player, headA) {
		t.Error("an archive of the Conflict is missing")
	}

	again, err := devB.Push(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if it := byKey(again)["eden/"+synthtest.TitleA]; it.Status != daemon.StatusConflict || it.ConflictID != conflictA.ConflictID {
		t.Errorf("repeated push: %+v, want conflict %s", it, conflictA.ConflictID)
	}

	saves, err := devB.Saves(ctx)
	if err != nil {
		t.Fatal(err)
	}
	keyA := protocol.SaveKey{System: "switch", TitleID: synthtest.TitleA, FormatFamily: "switch-save-fs", Slot: "account"}
	var found bool
	for _, s := range saves.Saves {
		if s.Key != keyA {
			if len(s.OpenConflicts) != 0 {
				t.Errorf("%s has a conflict", s.Key.TitleID)
			}
			continue
		}
		found = true
		if s.Head == nil || *s.Head != headA {
			t.Errorf("Head of A moved: %v", s.Head)
		}
		if len(s.OpenConflicts) != 1 || len(s.OpenConflicts[0].Versions) != 2 {
			t.Fatalf("conflicts of A: %+v", s.OpenConflicts)
		}
		c := s.OpenConflicts[0]
		ids := map[string]bool{c.Versions[0].VersionID: true, c.Versions[1].VersionID: true}
		if c.ConflictID != conflictA.ConflictID || !ids[headA] || !ids[conflictA.VersionID] {
			t.Errorf("conflict %+v", c)
		}
		for _, v := range c.Versions {
			if v.ReceivedAt.IsZero() || v.SessionDurationMS != nil {
				t.Errorf("version %+v: received_at set by the Service, session duration unknown", v)
			}
		}
	}
	if !found || len(saves.Saves) != 2 {
		t.Errorf("saves %+v", saves)
	}

	var conflicts int
	if err := svc.pool.QueryRow(ctx, `SELECT count(*) FROM conflicts WHERE status = 'open'`).Scan(&conflicts); err != nil || conflicts != 1 {
		t.Errorf("%d open conflicts (%v), want 1", conflicts, err)
	}

	// INV-4: the conflict left the base of B unchanged (none yet).
	stB, err := state.Load(stateB)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range stB.Bindings {
		if b.TitleID == synthtest.TitleA && b.BaseVersionID != nil {
			t.Errorf("the conflict moved the base of B to %s", *b.BaseVersionID)
		}
	}
}
