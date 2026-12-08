package e2e

// Verify of story 2.3 with the real Service: two Daemons of one Player, A
// (the PC, Eden and Lichii under ProfileA) and B (the Deck, Eden only under
// ProfileB), each with its own APPDATA, state folder and simulated
// monotonic clock, against one Service (/v1 API, embedded Postgres, file
// driver of the BlobStore). Synthetic save folders only.

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// device is a Daemon of a test: its operations, its APPDATA, the profile
// its Eden uses, its state folder, its simulated clock and its token.
type device struct {
	ops      *daemon.Ops
	appdata  string
	profile  string
	stateDir string
	clock    *fakeClock
	token    string
}

// newDevice returns the Daemon of a Windows device whose APPDATA is
// appdata, enrolled with token.
func newDevice(t *testing.T, svc *service, appdata, profile, token string) *device {
	t.Helper()
	ops, dir, clock := newDaemonClock(t, appdata)
	if _, err := ops.Enroll(context.Background(), svc.url, token); err != nil {
		t.Fatal(err)
	}
	return &device{ops: ops, appdata: appdata, profile: profile, stateDir: dir, clock: clock, token: token}
}

// folderA is the save folder of game A of an emulator of d, under the
// profile of d.
func (d *device) folderA(emulator string) string {
	return saveFolder(d.appdata, emulator, d.profile, synthtest.TitleA)
}

// pair is one Player with two devices on one Service.
type pair struct {
	svc    *service
	player string
	a, b   *device
	// head is the Head of game A that the first sync of A committed.
	head string
}

// newPair starts the Service, enrols A ("PC") and B ("Deck") on one
// Player, builds the folders of A (EdenAndLichii) and synchronises A. B
// gets the folder of game A in Eden under ProfileB, holding filesB (empty
// when nil), and is not synchronised yet.
func newPair(t *testing.T, filesB map[string]string) *pair {
	t.Helper()
	svc := startService(t)
	tokenA, player := svc.enroll(t, "", "PC")
	tokenB, _ := svc.enroll(t, player, "Deck")

	appA := t.TempDir()
	synthtest.EdenAndLichii(t, appA)
	a := newDevice(t, svc, appA, synthtest.ProfileA, tokenA)
	res, err := a.ops.Sync(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for k, it := range byKey(res) {
		if it.State != daemon.StateUpToDate {
			t.Fatalf("first sync of A, %s: %+v", k, it)
		}
	}
	head := itemA(t, res, "eden").VersionID
	if !protocol.ValidVersionID(head) {
		t.Fatalf("first sync of A: no Version for game A: %+v", res)
	}

	appB := t.TempDir()
	synthtest.SwitchSave(t, appB, "eden", synthtest.ProfileB, synthtest.TitleA, filesB)
	b := newDevice(t, svc, appB, synthtest.ProfileB, tokenB)
	return &pair{svc: svc, player: player, a: a, b: b, head: head}
}

// saveFolder is the save folder of a game of an emulator under appdata.
func saveFolder(appdata, emulator, profile, title string) string {
	return filepath.Join(appdata, emulator, filepath.FromSlash(synthtest.SaveRoot), profile, title)
}

func switchKey(title string) protocol.SaveKey {
	return protocol.SaveKey{System: "switch", TitleID: title, FormatFamily: "switch-save-fs", Slot: "account"}
}

// itemA returns the item of game A of an emulator in res.
func itemA(t *testing.T, res daemon.SyncResult, adapter string) daemon.SyncItem {
	t.Helper()
	it, ok := byKey(res)[adapter+"/"+synthtest.TitleA]
	if !ok {
		t.Fatalf("no item for %s/%s in %+v", adapter, synthtest.TitleA, res)
	}
	return it
}

// tree returns the files under dir: '/' path to content.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// content returns the Version id and the size of the files of dir in the
// scope of Eden and Lichii ("**"), as the Daemon measures them; "" and 0
// when no file is in scope.
func content(t *testing.T, dir string) (string, int64) {
	t.Helper()
	m, err := version.Build(dir, []string{"**"})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Files) == 0 {
		return "", 0
	}
	id, err := m.ID()
	if err != nil {
		t.Fatal(err)
	}
	return id, m.SizeBytes()
}

func bindingOf(t *testing.T, st *state.State, adapter, profile, title string) state.Binding {
	t.Helper()
	for _, b := range st.Bindings {
		if b.Adapter == adapter && b.ProfileID == profile && b.TitleID == title {
			return b
		}
	}
	t.Fatalf("no Binding %s/%s/%s in %+v", adapter, profile, title, st.Bindings)
	return state.Binding{}
}

// checkVaulted checks that the vault of a Binding of d holds the archive of
// the Version id, put aside before a write replaced it (INV-7).
func checkVaulted(t *testing.T, d *device, adapter, title, id string) {
	t.Helper()
	st, err := state.Load(d.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	rel := strings.Join([]string{"vault", adapter, d.profile, title, strings.TrimPrefix(id, "sha256:") + ".tar.zst"}, "/")
	if b := bindingOf(t, st, adapter, d.profile, title); !slices.Contains(b.Vault, rel) {
		t.Errorf("vault of %s/%s lists %v, want %s", adapter, title, b.Vault, rel)
	}
	f, err := os.Open(filepath.Join(d.stateDir, filepath.FromSlash(rel)))
	if err != nil {
		t.Errorf("vault archive of %s: %v", id, err)
		return
	}
	defer f.Close()
	if _, err := version.VerifyArchive(f, id, 1<<30); err != nil {
		t.Errorf("the vault archive does not hold %s: %v", id, err)
	}
}

// versionFields are the JSON fields of a Version of a Conflict as the
// Daemon presents it: none marks, recommends or preselects one (INV-5).
var versionFields = []string{"adapter", "device_name", "received_at", "session_duration_ms", "size_bytes", "this_device", "version_id"}

func checkUnmarked(t *testing.T, vs []daemon.ConflictVersions) {
	t.Helper()
	for _, v := range vs {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		if keys := slices.Sorted(maps.Keys(fields)); !slices.Equal(keys, versionFields) {
			t.Errorf("fields of Version %s: %v, want %v", v.VersionID, keys, versionFields)
		}
	}
}

// distinctPrefix returns the shortest hex prefix of id, 8 digits at least,
// that starts none of others.
func distinctPrefix(id string, others ...string) string {
	hex := strings.TrimPrefix(id, "sha256:")
	n := 8
	for n < len(hex) && slices.ContainsFunc(others, func(o string) bool {
		return strings.HasPrefix(strings.TrimPrefix(o, "sha256:"), hex[:n])
	}) {
		n++
	}
	return hex[:n]
}

// serviceConflict is an open Conflict as Postgres holds it.
type serviceConflict struct {
	id, head, incoming string
	base               *string
}

func (s *service) openConflicts(t *testing.T) []serviceConflict {
	t.Helper()
	rows, err := s.pool.Query(context.Background(), `
		SELECT id::text, base_version_id, head_version_id, incoming_version_id
		FROM conflicts WHERE status = 'open' ORDER BY opened_at, id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []serviceConflict
	for rows.Next() {
		var c serviceConflict
		if err := rows.Scan(&c.id, &c.base, &c.head, &c.incoming); err != nil {
			t.Fatal(err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestE2ESecondDeviceFetchesUnderItsProfile (E02-REQ-43, E02-REQ-45,
// INV-14): A sent the Head of game A; B, whose Eden uses another profile
// and holds an empty folder for game A, prepares a game: the Head is
// downloaded once, verified and written under the profile of B, never
// under the one of A, and no folder of a game never launched on B appears.
func TestE2ESecondDeviceFetchesUnderItsProfile(t *testing.T) {
	ctx := context.Background()
	p := newPair(t, nil)

	res, err := p.b.ops.Prepare(ctx, "eden")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 1 {
		t.Fatalf("prepare of B: %+v, want one item", res)
	}
	it := itemA(t, res, "eden")
	if it.State != daemon.StateUpToDate || it.Cause != "" || !it.Written || it.Action != daemon.ActionFetch ||
		it.ProfileID != synthtest.ProfileB || it.VersionID != p.head || it.Head != p.head {
		t.Errorf("prepare of B: %+v, want up_to_date, %s written", it, p.head)
	}
	dirB := p.b.folderA("eden")
	if got, want := tree(t, dirB), tree(t, p.a.folderA("eden")); !maps.Equal(got, want) {
		t.Errorf("folder of game A on B holds %v, want the files of A %v", got, want)
	}
	if id, _ := content(t, dirB); id != p.head {
		t.Errorf("folder of game A on B holds %s, want %s", id, p.head)
	}
	if n := len(p.svc.requests.of(p.b.token, http.MethodGet, "/v1/blobs/"+p.head)); n != 1 {
		t.Errorf("B downloaded the Head %d times, want 1", n)
	}
	err = filepath.WalkDir(p.b.appdata, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && strings.EqualFold(d.Name(), synthtest.ProfileA) {
			t.Errorf("a folder of the profile of A appeared on B: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(saveFolder(p.b.appdata, "eden", synthtest.ProfileB, synthtest.TitleB)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder of game B, never launched on B, was created (%v)", err)
	}
	st, err := state.Load(p.b.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if b := bindingOf(t, st, "eden", synthtest.ProfileB, synthtest.TitleA); b.BaseVersionID == nil || *b.BaseVersionID != p.head {
		t.Errorf("base of B %v, want %s", b.BaseVersionID, p.head)
	}
}

// TestE2EOfflineEditsMakeAConflictWithTwoVersions (E02-REQ-44, E02-REQ-49,
// E02-REQ-50, INV-4, INV-5, INV-7): both devices hold the Head; the
// Service stops; B prepares a game (unverified, offline), then A and B
// each play and close Eden: both Versions wait in their queues. The
// Service comes back: A sends first and its Version becomes the Head; B
// meets a 409: a Conflict keeps both Versions and nothing is written on B.
// conflicts lists both in reception order without marking either; resolve
// takes the Version of A: the Conflict closes, both Versions stay in the
// history, the folder of B holds the Version of A and its own is vaulted.
func TestE2EOfflineEditsMakeAConflictWithTwoVersions(t *testing.T) {
	ctx := context.Background()
	p := newPair(t, nil)
	dirA, dirB := p.a.folderA("eden"), p.b.folderA("eden")
	res, err := p.b.ops.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if it := itemA(t, res, "eden"); it.State != daemon.StateUpToDate || !it.Written || it.VersionID != p.head {
		t.Fatalf("first sync of B: %+v", it)
	}

	p.svc.stop()
	// The gate: without the Service the game starts with what B holds.
	res, err = p.b.ops.Prepare(ctx, "eden")
	if err != nil {
		t.Fatal(err)
	}
	if it := itemA(t, res, "eden"); it.State != daemon.StateUnverified || it.Cause != daemon.CauseOffline || it.Written {
		t.Errorf("offline prepare of B: %+v, want unverified (offline), nothing written", it)
	}

	synthtest.SwitchSave(t, p.a.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "progress of game A on the PC, offline"})
	resA, err := p.a.ops.Finish(ctx, "eden")
	if err != nil {
		t.Fatal(err)
	}
	versionA, sizeA := content(t, dirA)
	if it := itemA(t, resA, "eden"); it.State != daemon.StateUploadPending || it.VersionID != versionA {
		t.Fatalf("offline finish of A: %+v, want %s upload_pending", it, versionA)
	}
	// B plays for an hour, by its monotonic clock.
	p.b.clock.advance(time.Hour)
	synthtest.SwitchSave(t, p.b.appdata, "eden", synthtest.ProfileB, synthtest.TitleA, map[string]string{"save.bin": "progress of game A on the Deck, offline, one hour later"})
	resB, err := p.b.ops.Finish(ctx, "eden")
	if err != nil {
		t.Fatal(err)
	}
	versionB, sizeB := content(t, dirB)
	if it := itemA(t, resB, "eden"); it.State != daemon.StateUploadPending || it.VersionID != versionB || versionB == versionA {
		t.Fatalf("offline finish of B: %+v, want %s upload_pending", it, versionB)
	}
	before := tree(t, dirB)

	p.svc.restart(t)
	resA, err = p.a.ops.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if it := itemA(t, resA, "eden"); it.State != daemon.StateUpToDate || it.Head != versionA {
		t.Fatalf("sync of A once the Service is back: %+v, want Head %s", it, versionA)
	}
	resB, err = p.b.ops.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	itB := itemA(t, resB, "eden")
	if itB.State != daemon.StateConflict || itB.Written || itB.ConflictID == "" || itB.VersionID != versionB || itB.Head != versionA {
		t.Fatalf("sync of B once the Service is back: %+v, want conflict with Head %s", itB, versionA)
	}
	if got := tree(t, dirB); !maps.Equal(got, before) {
		t.Errorf("the conflict changed the folder of B: %v, want %v", got, before)
	}
	open := p.svc.openConflicts(t)
	if len(open) != 1 || open[0].id != itB.ConflictID || open[0].head != versionA || open[0].incoming != versionB {
		t.Fatalf("open conflicts at the Service: %+v", open)
	}

	cs, err := p.b.ops.Conflicts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if cs.Offline || len(cs.Conflicts) != 1 {
		t.Fatalf("conflicts of B: %+v", cs)
	}
	c := cs.Conflicts[0]
	if c.Key != switchKey(synthtest.TitleA) || c.ConflictID != itB.ConflictID || c.Postponed || len(c.Versions) != 2 {
		t.Fatalf("conflict of B: %+v", c)
	}
	// Reception order at the Service: A sent first.
	va, vb := c.Versions[0], c.Versions[1]
	if va.VersionID != versionA || va.DeviceName != "PC" || va.ThisDevice || va.Adapter != "" || va.SessionDurationMS != nil ||
		va.SizeBytes == nil || *va.SizeBytes != sizeA || va.ReceivedAt == nil {
		t.Errorf("Version of A: %+v, want from PC, unknown session, %d bytes, received", va, sizeA)
	}
	if vb.VersionID != versionB || vb.DeviceName != "Deck" || !vb.ThisDevice || vb.Adapter != "eden" ||
		vb.SessionDurationMS == nil || *vb.SessionDurationMS != time.Hour.Milliseconds() ||
		vb.SizeBytes == nil || *vb.SizeBytes != sizeB || vb.ReceivedAt == nil {
		t.Errorf("Version of B: %+v, want Eden on this device, a one-hour session, %d bytes, received", vb, sizeB)
	}
	if va.ReceivedAt != nil && vb.ReceivedAt != nil && vb.ReceivedAt.Before(*va.ReceivedAt) {
		t.Errorf("Versions out of reception order: %v then %v", *va.ReceivedAt, *vb.ReceivedAt)
	}
	checkUnmarked(t, c.Versions)

	rr, err := p.b.ops.Resolve(ctx, distinctPrefix(versionA, versionB))
	if err != nil {
		t.Fatal(err)
	}
	if rr.Key != switchKey(synthtest.TitleA) || rr.ConflictID != itB.ConflictID || rr.Chosen != versionA || rr.Head != versionA {
		t.Errorf("resolve: %+v, want %s chosen as the Head", rr, versionA)
	}
	if it := itemA(t, rr.Sync, "eden"); it.State != daemon.StateUpToDate || !it.Written || it.VersionID != versionA || it.Head != versionA {
		t.Errorf("sync after resolve: %+v, want %s written", it, versionA)
	}
	var head, status string
	if err := p.svc.pool.QueryRow(ctx, `SELECT head_version_id FROM saves WHERE player_id::text = $1 AND title_id = $2`,
		p.player, synthtest.TitleA).Scan(&head); err != nil || head != versionA {
		t.Errorf("Head at the Service %q (%v), want %s", head, err, versionA)
	}
	if err := p.svc.pool.QueryRow(ctx, `SELECT status FROM conflicts WHERE id::text = $1`, itB.ConflictID).Scan(&status); err != nil || status != "resolved" {
		t.Errorf("conflict %q (%v), want resolved", status, err)
	}
	if cs, err := p.b.ops.Conflicts(ctx); err != nil || cs.Offline || len(cs.Conflicts) != 0 {
		t.Errorf("conflicts after resolve: %+v (%v), want none", cs, err)
	}
	h, err := p.b.ops.History(ctx, "eden", synthtest.TitleA)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, v := range h.Versions {
		ids = append(ids, v.VersionID)
		if v.Head != (v.VersionID == versionA) || v.InOpenConflict {
			t.Errorf("history entry %+v", v)
		}
	}
	if want := []string{versionB, versionA, p.head}; !slices.Equal(ids, want) {
		t.Errorf("history %v, want both Versions of the Conflict and the first Head, newest first %v", ids, want)
	}
	if got, want := tree(t, dirB), tree(t, dirA); !maps.Equal(got, want) {
		t.Errorf("folder of B after resolve %v, want the Version of A %v", got, want)
	}
	if id, _ := content(t, dirB); id != versionA {
		t.Errorf("folder of B holds %s, want %s", id, versionA)
	}
	checkVaulted(t, p.b, "eden", synthtest.TitleA, versionB)
}

// TestE2EConflictDecidedOnOtherDeviceIsFollowed (E02-REQ-50, INV-4,
// INV-5): the Conflict between the Version of A and the one of B is decided
// on A, keeping the Version of A. B follows that choice at its next
// synchronisation: its folder gets the Version of A, its own going to the
// vault (INV-7); no new Conflict is opened; the Version of B stays in the
// history.
func TestE2EConflictDecidedOnOtherDeviceIsFollowed(t *testing.T) {
	ctx := context.Background()
	p := newPair(t, nil)
	dirA, dirB := p.a.folderA("eden"), p.b.folderA("eden")
	res, err := p.b.ops.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if it := itemA(t, res, "eden"); it.State != daemon.StateUpToDate || !it.Written || it.VersionID != p.head {
		t.Fatalf("first sync of B: %+v", it)
	}

	synthtest.SwitchSave(t, p.a.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "progress of game A on the PC"})
	resA, err := p.a.ops.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	versionA, _ := content(t, dirA)
	if it := itemA(t, resA, "eden"); it.State != daemon.StateUpToDate || it.Head != versionA {
		t.Fatalf("sync of A: %+v, want Head %s", it, versionA)
	}
	synthtest.SwitchSave(t, p.b.appdata, "eden", synthtest.ProfileB, synthtest.TitleA, map[string]string{"save.bin": "progress of game A on the Deck"})
	resB, err := p.b.ops.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	versionB, _ := content(t, dirB)
	itB := itemA(t, resB, "eden")
	if itB.State != daemon.StateConflict || itB.Written || itB.ConflictID == "" || itB.VersionID != versionB {
		t.Fatalf("sync of B: %+v, want conflict", itB)
	}

	rr, err := p.a.ops.Resolve(ctx, distinctPrefix(versionA, versionB))
	if err != nil {
		t.Fatal(err)
	}
	if rr.ConflictID != itB.ConflictID || rr.Chosen != versionA || rr.Head != versionA {
		t.Fatalf("resolve on A: %+v, want %s kept", rr, versionA)
	}

	resB, err = p.b.ops.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if it := itemA(t, resB, "eden"); it.State != daemon.StateUpToDate || !it.Written || it.VersionID != versionA || it.Head != versionA {
		t.Errorf("sync of B after the choice on A: %+v, want %s written", it, versionA)
	}
	if id, _ := content(t, dirB); id != versionA {
		t.Errorf("folder of B holds %s, want %s", id, versionA)
	}
	checkVaulted(t, p.b, "eden", synthtest.TitleA, versionB)
	countConflicts := func() int {
		t.Helper()
		var n int
		if err := p.svc.pool.QueryRow(ctx, `SELECT count(*) FROM conflicts`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if open := p.svc.openConflicts(t); len(open) != 0 {
		t.Errorf("open conflicts at the Service: %+v, want none", open)
	}
	if n := countConflicts(); n != 1 {
		t.Errorf("%d conflicts at the Service, want only the decided one", n)
	}
	h, err := p.b.ops.History(ctx, "eden", synthtest.TitleA)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, v := range h.Versions {
		ids = append(ids, v.VersionID)
		if v.Head != (v.VersionID == versionA) || v.InOpenConflict {
			t.Errorf("history entry %+v, want only %s as the Head, none in an open conflict", v, versionA)
		}
	}
	if want := []string{versionB, versionA, p.head}; !slices.Equal(ids, want) {
		t.Errorf("history %v, want both Versions of the Conflict and the first Head, newest first %v", ids, want)
	}

	// B is settled: another synchronisation changes nothing.
	resB, err = p.b.ops.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if it := itemA(t, resB, "eden"); it.State != daemon.StateUpToDate || it.Written {
		t.Errorf("second sync of B: %+v, want up_to_date, nothing written", it)
	}
	if n := countConflicts(); n != 1 {
		t.Errorf("%d conflicts at the Service after a second sync, want 1", n)
	}
}

// TestE2EFirstReconciliation (E02-REQ-46, E02-REQ-47, INV-17): B meets game
// A for the first time, without a base. The same content as the Head
// takes the Head as base, without a Conflict; another content is sent with
// a null base and the Service opens a Conflict with both Versions, nothing
// being overwritten.
func TestE2EFirstReconciliation(t *testing.T) {
	t.Run("identical content", func(t *testing.T) {
		ctx := context.Background()
		p := newPair(t, map[string]string{"save.bin": "progress of game A", "meta/system.dat": "game A metadata"})
		dirB := p.b.folderA("eden")
		if id, _ := content(t, dirB); id != p.head {
			t.Fatalf("the same files make another Version: %s, want %s", id, p.head)
		}
		before := tree(t, dirB)
		res, err := p.b.ops.Prepare(ctx, "eden")
		if err != nil {
			t.Fatal(err)
		}
		if it := itemA(t, res, "eden"); it.State != daemon.StateUpToDate || it.Cause != "" || it.Written || it.ConflictID != "" ||
			it.VersionID != p.head || it.Head != p.head {
			t.Errorf("prepare of B: %+v, want up_to_date on %s without a write", it, p.head)
		}
		if got := tree(t, dirB); !maps.Equal(got, before) {
			t.Errorf("folder of B changed: %v, want %v", got, before)
		}
		st, err := state.Load(p.b.stateDir)
		if err != nil {
			t.Fatal(err)
		}
		if b := bindingOf(t, st, "eden", synthtest.ProfileB, synthtest.TitleA); b.BaseVersionID == nil || *b.BaseVersionID != p.head {
			t.Errorf("base of B %v, want the Head %s", b.BaseVersionID, p.head)
		}
		if open := p.svc.openConflicts(t); len(open) != 0 {
			t.Errorf("open conflicts at the Service: %+v", open)
		}
		if cs, err := p.b.ops.Conflicts(ctx); err != nil || cs.Offline || len(cs.Conflicts) != 0 {
			t.Errorf("conflicts of B: %+v (%v), want none", cs, err)
		}
	})

	t.Run("different content", func(t *testing.T) {
		ctx := context.Background()
		p := newPair(t, map[string]string{"save.bin": "progress of game A on the Deck"})
		dirB := p.b.folderA("eden")
		versionB, _ := content(t, dirB)
		before := tree(t, dirB)
		res, err := p.b.ops.Prepare(ctx, "eden")
		if err != nil {
			t.Fatal(err)
		}
		it := itemA(t, res, "eden")
		if it.State != daemon.StateConflict || it.Action != daemon.ActionConflict || it.Written || it.ConflictID == "" ||
			it.VersionID != versionB || it.Head != p.head {
			t.Fatalf("prepare of B: %+v, want conflict between %s and %s", it, p.head, versionB)
		}
		if got := tree(t, dirB); !maps.Equal(got, before) {
			t.Errorf("folder of B changed: %v, want %v", got, before)
		}
		st, err := state.Load(p.b.stateDir)
		if err != nil {
			t.Fatal(err)
		}
		if b := bindingOf(t, st, "eden", synthtest.ProfileB, synthtest.TitleA); b.BaseVersionID != nil {
			t.Errorf("the conflict gave B the base %s", *b.BaseVersionID)
		}
		open := p.svc.openConflicts(t)
		if len(open) != 1 || open[0].id != it.ConflictID || open[0].base != nil || open[0].head != p.head || open[0].incoming != versionB {
			t.Errorf("open conflicts at the Service: %+v, want one, null base, %s against %s", open, p.head, versionB)
		}
		cs, err := p.b.ops.Conflicts(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if cs.Offline || len(cs.Conflicts) != 1 || len(cs.Conflicts[0].Versions) != 2 {
			t.Fatalf("conflicts of B: %+v", cs)
		}
		va, vb := cs.Conflicts[0].Versions[0], cs.Conflicts[0].Versions[1]
		if va.VersionID != p.head || va.DeviceName != "PC" || va.ThisDevice || va.Adapter != "" {
			t.Errorf("Version of A: %+v", va)
		}
		if vb.VersionID != versionB || vb.DeviceName != "Deck" || !vb.ThisDevice || vb.Adapter != "eden" {
			t.Errorf("Version of B: %+v", vb)
		}
		checkUnmarked(t, cs.Conflicts[0].Versions)
	})
}

// TestE2ELaterKeepsLocalAndConflictOpen (E02-REQ-51, E02-REQ-52, INV-18):
// B decides a Conflict later: the next prepare leaves its folder as it
// is, byte for byte, and the Conflict open; B plays on its own version and
// closes Eden: the new Version is attached to the same open Conflict, with
// the duration of its session.
func TestE2ELaterKeepsLocalAndConflictOpen(t *testing.T) {
	ctx := context.Background()
	p := newPair(t, map[string]string{"save.bin": "progress of game A on the Deck"})
	dirB := p.b.folderA("eden")
	versionB, _ := content(t, dirB)
	res, err := p.b.ops.Prepare(ctx, "eden")
	if err != nil {
		t.Fatal(err)
	}
	it := itemA(t, res, "eden")
	if it.State != daemon.StateConflict || it.ConflictID == "" {
		t.Fatalf("prepare of B: %+v, want a conflict", it)
	}
	conflictID := it.ConflictID

	later, err := p.b.ops.Later(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := (daemon.LaterConflict{Key: switchKey(synthtest.TitleA), ConflictID: conflictID}); len(later.Conflicts) != 1 || later.Conflicts[0] != want {
		t.Fatalf("later: %+v, want %+v", later, want)
	}

	before := tree(t, dirB)
	res, err = p.b.ops.Prepare(ctx, "eden")
	if err != nil {
		t.Fatal(err)
	}
	if it := itemA(t, res, "eden"); it.State != daemon.StateConflict || it.Written || it.VersionID != versionB || it.ConflictID != conflictID {
		t.Errorf("prepare of B after later: %+v, want conflict %s, nothing written", it, conflictID)
	}
	if got := tree(t, dirB); !maps.Equal(got, before) {
		t.Errorf("prepare after later changed the folder of B: %v, want %v", got, before)
	}
	cs, err := p.b.ops.Conflicts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if cs.Offline || len(cs.Conflicts) != 1 {
		t.Fatalf("conflicts of B: %+v", cs)
	}
	if c := cs.Conflicts[0]; c.ConflictID != conflictID || !c.Postponed || len(c.Versions) != 2 ||
		c.Versions[0].VersionID != p.head || c.Versions[1].VersionID != versionB {
		t.Errorf("postponed conflict: %+v, want %s postponed, %s then %s", c, conflictID, p.head, versionB)
	}
	if open := p.svc.openConflicts(t); len(open) != 1 || open[0].id != conflictID || open[0].incoming != versionB {
		t.Errorf("open conflicts at the Service: %+v", open)
	}

	// B plays on its own version for half an hour, then closes Eden.
	p.b.clock.advance(30 * time.Minute)
	synthtest.SwitchSave(t, p.b.appdata, "eden", synthtest.ProfileB, synthtest.TitleA, map[string]string{"save.bin": "progress of game A on the Deck, played on"})
	versionB2, _ := content(t, dirB)
	if versionB2 == versionB {
		t.Fatal("the new progress did not change the Version")
	}
	res, err = p.b.ops.Finish(ctx, "eden")
	if err != nil {
		t.Fatal(err)
	}
	if it := itemA(t, res, "eden"); it.State != daemon.StateConflict || it.Written || it.VersionID != versionB2 || it.ConflictID != conflictID {
		t.Errorf("finish of B: %+v, want %s in conflict %s", it, versionB2, conflictID)
	}
	if id, _ := content(t, dirB); id != versionB2 {
		t.Errorf("folder of B holds %s, want its own %s", id, versionB2)
	}
	open := p.svc.openConflicts(t)
	if len(open) != 1 || open[0].id != conflictID || open[0].head != p.head || open[0].incoming != versionB2 {
		t.Errorf("open conflicts at the Service: %+v, want %s alone, %s against %s", open, conflictID, p.head, versionB2)
	}
	cs, err = p.b.ops.Conflicts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if cs.Offline || len(cs.Conflicts) != 1 || len(cs.Conflicts[0].Versions) != 2 {
		t.Fatalf("conflicts of B after finish: %+v", cs)
	}
	c := cs.Conflicts[0]
	v := c.Versions[1]
	if c.ConflictID != conflictID || c.Versions[0].VersionID != p.head || v.VersionID != versionB2 || !v.ThisDevice ||
		v.SessionDurationMS == nil || *v.SessionDurationMS != (30*time.Minute).Milliseconds() {
		t.Errorf("conflict after finish: %+v, new Version %+v, want %s with a 30-minute session", c, v, versionB2)
	}
}

// TestE2ERestoreEighthVersion (E02-REQ-53, E02-REQ-54, INV-7): A makes ten
// successive Versions of game A; history lists them, newest first; restore
// makes the eighth the Head again, writes it into Eden and Lichii and puts
// the replaced version in the vault. An unknown Version is refused.
func TestE2ERestoreEighthVersion(t *testing.T) {
	ctx := context.Background()
	svc := startService(t)
	token, _ := svc.enroll(t, "", "PC")
	app := t.TempDir()
	synthtest.EdenAndLichii(t, app)
	a := newDevice(t, svc, app, synthtest.ProfileA, token)
	step := func(i int) string { return "progress of game A, step " + strconv.Itoa(i) }

	var versions []string
	for i := 1; i <= 10; i++ {
		if i > 1 {
			synthtest.SwitchSave(t, app, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": step(i)})
		}
		res, err := a.ops.Sync(ctx)
		if err != nil {
			t.Fatal(err)
		}
		it := itemA(t, res, "eden")
		if it.State != daemon.StateUpToDate || it.Action != daemon.ActionUpload || it.Head != it.VersionID || slices.Contains(versions, it.VersionID) {
			t.Fatalf("sync %d of A: %+v", i, it)
		}
		versions = append(versions, it.VersionID)
	}
	key := switchKey(synthtest.TitleA)

	h, err := a.ops.History(ctx, "eden", synthtest.TitleA)
	if err != nil {
		t.Fatal(err)
	}
	if h.Key != key || h.SaveID == "" || len(h.Versions) != len(versions) {
		t.Fatalf("history: %+v, want %d Versions", h, len(versions))
	}
	for i, v := range h.Versions {
		if want := versions[len(versions)-1-i]; v.VersionID != want || v.Head != (i == 0) || v.InOpenConflict ||
			v.DeviceName != "PC" || !v.ThisDevice || v.ReceivedAt == nil {
			t.Errorf("history entry %d: %+v, want %s", i, v, want)
		}
	}

	eighth, tenth := versions[7], versions[9]
	rr, err := a.ops.Restore(ctx, "eden", synthtest.TitleA, eighth)
	if err != nil {
		t.Fatal(err)
	}
	if rr.Key != key || rr.VersionID != eighth || rr.Head != eighth {
		t.Errorf("restore: %+v, want %s as the Head", rr, eighth)
	}
	for _, adapter := range []string{"eden", "lichii"} {
		if it := itemA(t, rr.Sync, adapter); it.State != daemon.StateUpToDate || !it.Written || it.VersionID != eighth || it.Head != eighth {
			t.Errorf("sync after restore, %s: %+v, want %s written", adapter, it, eighth)
		}
		if id, _ := content(t, a.folderA(adapter)); id != eighth {
			t.Errorf("folder of %s holds %s, want %s", adapter, id, eighth)
		}
	}
	if b, err := os.ReadFile(filepath.Join(a.folderA("eden"), "save.bin")); err != nil || string(b) != step(8) {
		t.Errorf("Eden save.bin = %q (%v), want %q", b, err, step(8))
	}
	checkVaulted(t, a, "eden", synthtest.TitleA, tenth)

	h, err = a.ops.History(ctx, "eden", synthtest.TitleA)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Versions) != len(versions) {
		t.Errorf("history after restore: %d Versions, want %d", len(h.Versions), len(versions))
	}
	for _, v := range h.Versions {
		if v.Head != (v.VersionID == eighth) {
			t.Errorf("history after restore: %s head=%v, want the Head on %s", v.VersionID, v.Head, eighth)
		}
	}

	unknown := ""
	for _, c := range "0123456789abcdef" {
		p := strings.Repeat(string(c), 16)
		if !slices.ContainsFunc(versions, func(id string) bool { return strings.HasPrefix(strings.TrimPrefix(id, "sha256:"), p) }) {
			unknown = p
			break
		}
	}
	_, err = a.ops.Restore(ctx, "eden", synthtest.TitleA, unknown)
	var oe *daemon.OpError
	if !errors.As(err, &oe) || oe.Code != daemon.CodeUnknownVersion {
		t.Errorf("restore of an unknown Version: %v, want %s", err, daemon.CodeUnknownVersion)
	}
}

// TestE2ESessionMeasured (E02-REQ-56, OKR-3): in one process, B prepares
// a game (the Head of A is written), plays two hours by its monotonic
// clock and closes Eden: the session is recorded as fetched, sent, two
// hours long and without intervention, and the Service keeps its duration
// with the Version.
func TestE2ESessionMeasured(t *testing.T) {
	ctx := context.Background()
	p := newPair(t, nil)
	dirB := p.b.folderA("eden")
	res, err := p.b.ops.Prepare(ctx, "eden")
	if err != nil {
		t.Fatal(err)
	}
	if it := itemA(t, res, "eden"); it.State != daemon.StateUpToDate || !it.Written || it.VersionID != p.head {
		t.Fatalf("prepare of B: %+v, want %s written", it, p.head)
	}

	p.b.clock.advance(2 * time.Hour)
	synthtest.SwitchSave(t, p.b.appdata, "eden", synthtest.ProfileB, synthtest.TitleA, map[string]string{"save.bin": "progress of game A after two hours on the Deck"})
	versionB, _ := content(t, dirB)
	res, err = p.b.ops.Finish(ctx, "eden")
	if err != nil {
		t.Fatal(err)
	}
	if it := itemA(t, res, "eden"); it.State != daemon.StateUpToDate || it.Action != daemon.ActionUpload || it.VersionID != versionB || it.Head != versionB {
		t.Fatalf("finish of B: %+v, want %s sent", it, versionB)
	}

	const twoHours = int64(7_200_000)
	sameSession := func(s state.Session) bool {
		return s.Adapter == "eden" && s.Fetch == state.FetchOK && s.Upload == state.UploadSent &&
			s.DurationMS != nil && *s.DurationMS == twoHours && s.Unattended
	}
	st, err := state.Load(p.b.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Sessions) != 1 || !sameSession(st.Sessions[0]) {
		t.Errorf("sessions %+v, want one {eden ok sent %d true}", st.Sessions, twoHours)
	}
	if len(st.OpenSessions) != 0 {
		t.Errorf("open sessions after finish: %v", st.OpenSessions)
	}
	status, err := p.b.ops.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(status.Sessions); n == 0 || !sameSession(status.Sessions[n-1]) {
		t.Errorf("status sessions %+v", status.Sessions)
	}

	h, err := p.b.ops.History(ctx, "eden", synthtest.TitleA)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, v := range h.Versions {
		switch v.VersionID {
		case versionB:
			found = true
			if v.SessionDurationMS == nil || *v.SessionDurationMS != twoHours || !v.Head || v.DeviceName != "Deck" || !v.ThisDevice {
				t.Errorf("Version of the session at the Service: %+v, want a %d ms session, Head, from Deck", v, twoHours)
			}
		case p.head:
			// A synchronised without a prepare: no session was measured.
			if v.SessionDurationMS != nil {
				t.Errorf("Version of A carries a session of %d ms", *v.SessionDurationMS)
			}
		}
	}
	if !found {
		t.Errorf("history %+v lacks %s", h.Versions, versionB)
	}
}

// TestE2EChangesFeedNoSavesListing (E02-REQ-55, AD-17): B learns each new
// Head of A from the changes feed, with its stored cursor that moves on:
// first by sync, then by its loop once PollEvery elapsed on its monotonic
// clock, never sooner; it never lists the Saves (GET /v1/saves).
func TestE2EChangesFeedNoSavesListing(t *testing.T) {
	ctx := context.Background()
	p := newPair(t, nil)
	dirA, dirB := p.a.folderA("eden"), p.b.folderA("eden")
	changes := func() []request { return p.svc.requests.of(p.b.token, http.MethodGet, "/v1/changes") }
	cursor := func() int64 {
		t.Helper()
		st, err := state.Load(p.b.stateDir)
		if err != nil {
			t.Fatal(err)
		}
		n, err := strconv.ParseInt(st.ChangesCursor, 10, 64)
		if err != nil {
			t.Fatalf("cursor %q: %v", st.ChangesCursor, err)
		}
		return n
	}
	// newHead makes A play and send a new Head of game A.
	newHead := func(progress string) string {
		t.Helper()
		synthtest.SwitchSave(t, p.a.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": progress})
		res, err := p.a.ops.Sync(ctx)
		if err != nil {
			t.Fatal(err)
		}
		it := itemA(t, res, "eden")
		if it.State != daemon.StateUpToDate || it.Action != daemon.ActionUpload || it.Head != it.VersionID {
			t.Fatalf("sync of A: %+v", it)
		}
		return it.VersionID
	}
	// written checks that B holds the Version id of A, downloaded once.
	written := func(what string, res daemon.SyncResult, id string) {
		t.Helper()
		if it := itemA(t, res, "eden"); it.State != daemon.StateUpToDate || !it.Written || it.VersionID != id || it.Head != id {
			t.Errorf("%s: %+v, want %s written", what, it, id)
		}
		if got, want := tree(t, dirB), tree(t, dirA); !maps.Equal(got, want) {
			t.Errorf("%s: folder of B %v, want %v", what, got, want)
		}
		if n := len(p.svc.requests.of(p.b.token, http.MethodGet, "/v1/blobs/"+id)); n != 1 {
			t.Errorf("%s: B downloaded %s %d times, want 1", what, id, n)
		}
	}

	res, err := p.b.ops.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	written("first sync of B", res, p.head)
	c0, n0 := cursor(), len(changes())
	if n0 == 0 {
		t.Fatal("the first sync of B did not read the changes feed")
	}

	head2 := newHead("progress of game A, second session on the PC")
	res, err = p.b.ops.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	written("sync of B", res, head2)
	c1, calls := cursor(), changes()
	if len(calls) <= n0 || calls[len(calls)-1].query != "since="+strconv.FormatInt(c0, 10) {
		t.Errorf("sync of B: changes requests %+v, want one more with since=%d", calls, c0)
	}
	if c1 <= c0 {
		t.Errorf("cursor of B %d after sync, want more than %d", c1, c0)
	}
	n1 := len(calls)

	head3 := newHead("progress of game A, third session on the PC")
	// The loop polls the feed every PollEvery of the monotonic clock of B,
	// counted from its last synchronisation, not before.
	p.b.clock.advance(daemon.DefaultPollEvery - time.Minute)
	if err := p.b.ops.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(changes()); n != n1 {
		t.Errorf("a tick before PollEvery read the changes feed (%d requests, want %d)", n, n1)
	}
	if id, _ := content(t, dirB); id != head2 {
		t.Errorf("folder of B holds %s before the poll, want %s", id, head2)
	}
	p.b.clock.advance(time.Minute)
	if err := p.b.ops.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	calls = changes()
	if len(calls) <= n1 || calls[len(calls)-1].query != "since="+strconv.FormatInt(c1, 10) {
		t.Errorf("tick of B: changes requests %+v, want one more with since=%d", calls, c1)
	}
	if c2 := cursor(); c2 <= c1 {
		t.Errorf("cursor of B %d after the poll, want more than %d", c2, c1)
	}
	if id, _ := content(t, dirB); id != head3 {
		t.Errorf("folder of B holds %s after the poll, want %s", id, head3)
	}
	if got, want := tree(t, dirB), tree(t, dirA); !maps.Equal(got, want) {
		t.Errorf("folder of B after the poll %v, want %v", got, want)
	}
	if n := len(p.svc.requests.of(p.b.token, http.MethodGet, "/v1/blobs/"+head3)); n != 1 {
		t.Errorf("B downloaded %s %d times, want 1", head3, n)
	}
	st, err := state.Load(p.b.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if b := bindingOf(t, st, "eden", synthtest.ProfileB, synthtest.TitleA); b.State != daemon.StateUpToDate || b.BaseVersionID == nil || *b.BaseVersionID != head3 {
		t.Errorf("Binding of B after the poll: %+v, want up_to_date on %s", b, head3)
	}
	if n := len(p.svc.requests.of(p.b.token, http.MethodGet, "/v1/saves")); n != 0 {
		t.Errorf("B listed the Saves %d times, want never", n)
	}
}
