package e2e

// Verify of story 7.1 with the real Service: device A creates the account
// with no question, device B joins it by the code it shows and A approves,
// then they synchronise as two Devices of one Player. Synthetic save
// folders only; simulated monotonic clocks.

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// account is one Player made by story 7.1: A ("PC", Eden and Lichii under
// ProfileA) created it and synchronised, B ("Deck", Eden under ProfileB
// with an empty folder for game A) joined it by a pairing code.
type account struct {
	svc        *service
	player     string
	a, b       *device
	idA, idB   string
	head, code string
	// pairingMS is the pairing duration B measured.
	pairingMS int64
}

// newAccount starts the Service, creates the account from A, synchronises
// A, then lets B join: B asks for a code, A approves it, B collects its
// token 30 seconds later by its monotonic clock.
func newAccount(t *testing.T) *account {
	t.Helper()
	ctx := context.Background()
	svc := startService(t)

	appA := t.TempDir()
	synthtest.EdenAndLichii(t, appA)
	opsA, dirA, clockA := newDaemonClock(t, appA)
	acc, err := opsA.CreateAccount(ctx, daemon.AccountRequest{ServerURL: svc.url, DeviceName: "PC"})
	if err != nil {
		t.Fatal(err)
	}
	stA, err := state.Load(dirA)
	if err != nil {
		t.Fatal(err)
	}
	a := &device{ops: opsA, appdata: appA, profile: synthtest.ProfileA, stateDir: dirA, clock: clockA, token: stA.DeviceToken}
	res, err := opsA.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	head := itemA(t, res, "eden").VersionID
	if !protocol.ValidVersionID(head) {
		t.Fatalf("first sync of A: no Version for game A: %+v", res)
	}

	appB := t.TempDir()
	synthtest.SwitchSave(t, appB, "eden", synthtest.ProfileB, synthtest.TitleA, nil)
	opsB, dirB, clockB := newDaemonClock(t, appB)
	waiting, err := opsB.StartJoin(ctx, daemon.AccountRequest{ServerURL: svc.url, DeviceName: "Deck", DeviceType: protocol.DeviceTypeSteamDeck})
	if err != nil {
		t.Fatal(err)
	}
	if waiting.State != daemon.JoinWaiting || len(waiting.PairingCode) != 9 || waiting.ExpiresInMS != (10*time.Minute).Milliseconds() {
		t.Fatalf("start of the join: %+v", waiting)
	}
	if st, err := opsB.JoinStatus(ctx); err != nil || st.State != daemon.JoinWaiting || st.PairingCode != waiting.PairingCode {
		t.Fatalf("pending join: %+v, %v", st, err)
	}
	pr, err := opsA.Pair(ctx, waiting.PairingCode)
	if err != nil || pr.DeviceName != "Deck" || pr.DeviceType != protocol.DeviceTypeSteamDeck {
		t.Fatalf("approval on A: %+v, %v", pr, err)
	}
	clockB.advance(30 * time.Second)
	linked, err := opsB.JoinStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if linked.State != daemon.JoinLinked || linked.PlayerID != acc.PlayerID || linked.PairingDurationMS == nil {
		t.Fatalf("link of B: %+v, want player %s", linked, acc.PlayerID)
	}
	stB, err := state.Load(dirB)
	if err != nil {
		t.Fatal(err)
	}
	b := &device{ops: opsB, appdata: appB, profile: synthtest.ProfileB, stateDir: dirB, clock: clockB, token: stB.DeviceToken}
	return &account{
		svc: svc, player: acc.PlayerID, a: a, b: b, idA: acc.DeviceID, idB: linked.DeviceID,
		head: head, code: waiting.PairingCode, pairingMS: *linked.PairingDurationMS,
	}
}

// TestE2EAccountStartJoinPairAndPrepare (Verify of the ticket, E07-REQ-01
// to E07-REQ-08, E07-REQ-13, INV-16, INV-20): A creates the account
// without any question, B joins it by a code that A approves; A changes a
// save and synchronises; B gets it by Prepare. The Service keeps only
// digests of the tokens and of the code, and no secret travels in a path
// or a query.
func TestE2EAccountStartJoinPairAndPrepare(t *testing.T) {
	ctx := context.Background()
	p := newAccount(t)

	// The Service clock dates the trial; no column could hold a password
	// or an email address.
	var started *time.Time
	if err := p.svc.pool.QueryRow(ctx, `SELECT trial_started_at FROM players WHERE id::text = $1`, p.player).Scan(&started); err != nil || started == nil {
		t.Errorf("trial of the new Player: %v (%v)", started, err)
	}
	var secretColumns int
	if err := p.svc.pool.QueryRow(ctx, `
		SELECT count(*) FROM information_schema.columns
		WHERE table_name IN ('players', 'devices', 'pairing_codes')
		  AND (column_name LIKE '%pass%' OR column_name LIKE '%mail%')`).Scan(&secretColumns); err != nil || secretColumns != 0 {
		t.Errorf("%d columns for a password or an email (%v)", secretColumns, err)
	}

	// B is a Device of the same Player, with a token of its own, whose
	// digest only the Service keeps.
	var player, typ string
	var digest []byte
	if err := p.svc.pool.QueryRow(ctx, `SELECT player_id::text, type, token_sha256 FROM devices WHERE id::text = $1`, p.idB).
		Scan(&player, &typ, &digest); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(p.b.token))
	if player != p.player || typ != protocol.DeviceTypeSteamDeck || string(digest) != string(sum[:]) || p.b.token == p.a.token {
		t.Errorf("Device of B: player %s, type %s", player, typ)
	}
	if p.pairingMS != 30000 {
		t.Errorf("pairing duration %d ms, want 30000 by the monotonic clock of B", p.pairingMS)
	}
	normal, _ := protocol.NormalizePairingCode(p.code)
	codeSum := sha256.Sum256([]byte(normal))
	var pairings, delivered int
	if err := p.svc.pool.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE delivered_at IS NOT NULL AND device_id::text = $2)
		FROM pairing_codes WHERE code_sha256 = $1`, codeSum[:], p.idB).Scan(&pairings, &delivered); err != nil || pairings != 1 || delivered != 1 {
		t.Errorf("pairing row by the digest of the code: %d rows, %d delivered to B (%v)", pairings, delivered, err)
	}
	p.svc.requests.mu.Lock()
	for _, r := range p.svc.requests.list {
		for _, s := range []string{p.a.token, p.b.token, p.code, normal, "ssw_", "ssd_"} {
			if strings.Contains(r.path, s) || strings.Contains(r.query, s) {
				t.Errorf("%s %s?%s holds a secret", r.method, r.path, r.query)
			}
		}
		if (r.path == "/v1/accounts" || strings.HasPrefix(r.path, "/v1/pairings")) && r.path != "/v1/pairings/approval" && r.token != "" {
			t.Errorf("%s %s carried a device token", r.method, r.path)
		}
	}
	p.svc.requests.mu.Unlock()

	// A plays and synchronises; B prepares a game and gets that Version.
	synthtest.SwitchSave(t, p.a.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "progress of game A on the PC, after the pairing"})
	resA, err := p.a.ops.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	versionA, _ := content(t, p.a.folderA("eden"))
	if it := itemA(t, resA, "eden"); it.State != daemon.StateUpToDate || it.Head != versionA || versionA == p.head {
		t.Fatalf("sync of A: %+v, want Head %s", it, versionA)
	}
	res, err := p.b.ops.Prepare(ctx, "eden")
	if err != nil {
		t.Fatal(err)
	}
	it := itemA(t, res, "eden")
	if it.State != daemon.StateUpToDate || !it.Written || it.VersionID != versionA || it.ProfileID != synthtest.ProfileB {
		t.Errorf("prepare of B: %+v, want %s written under the profile of B", it, versionA)
	}
	if id, _ := content(t, p.b.folderA("eden")); id != versionA {
		t.Errorf("folder of game A on B holds %s, want %s", id, versionA)
	}
	if n := len(p.svc.requests.of(p.b.token, http.MethodGet, "/v1/blobs/"+versionA)); n != 1 {
		t.Errorf("B downloaded the Version of A %d times, want 1", n)
	}

	// Both Devices see each other, each marked on its own side.
	list, err := p.b.ops.Devices(ctx)
	if err != nil || len(list.Devices) != 2 {
		t.Fatalf("devices seen by B: %+v, %v", list, err)
	}
	if d := list.Devices[0]; d.DeviceID != p.idA || d.Name != "PC" || d.Current || d.LastSeenAt == nil || d.State != protocol.DeviceStateActive {
		t.Errorf("A seen by B: %+v", d)
	}
	if d := list.Devices[1]; d.DeviceID != p.idB || d.Name != "Deck" || d.Type != protocol.DeviceTypeSteamDeck || !d.Current {
		t.Errorf("B seen by B: %+v", d)
	}
	// Linked, neither Device creates nor joins another account.
	if _, err := p.a.ops.CreateAccount(ctx, daemon.AccountRequest{ServerURL: p.svc.url}); codeOf(err) != daemon.CodeAlreadyLinked {
		t.Errorf("second account from A: %v", err)
	}
	if _, err := p.b.ops.StartJoin(ctx, daemon.AccountRequest{ServerURL: p.svc.url}); codeOf(err) != daemon.CodeAlreadyLinked {
		t.Errorf("second join from B: %v", err)
	}
	// The code served once: approving it again is refused.
	if _, err := p.a.ops.Pair(ctx, p.code); codeOf(err) != daemon.CodePairingCodeUsed {
		t.Errorf("second approval: %v", err)
	}
}

// TestE2ERenamedDeviceIsTheOriginInConflicts (E07-REQ-16): A and B change
// game A from the same base: a Conflict. A renames B, then itself: both
// Devices show the new names as the origins of the Versions, in the
// Conflict and in the history.
func TestE2ERenamedDeviceIsTheOriginInConflicts(t *testing.T) {
	ctx := context.Background()
	p := newAccount(t)
	if res, err := p.b.ops.Sync(ctx); err != nil {
		t.Fatal(err)
	} else if it := itemA(t, res, "eden"); it.State != daemon.StateUpToDate || !it.Written || it.VersionID != p.head {
		t.Fatalf("first sync of B: %+v", it)
	}
	synthtest.SwitchSave(t, p.a.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "progress of game A on the PC"})
	if _, err := p.a.ops.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	versionA, _ := content(t, p.a.folderA("eden"))
	synthtest.SwitchSave(t, p.b.appdata, "eden", synthtest.ProfileB, synthtest.TitleA, map[string]string{"save.bin": "progress of game A on the Deck"})
	resB, err := p.b.ops.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	versionB, _ := content(t, p.b.folderA("eden"))
	if it := itemA(t, resB, "eden"); it.State != daemon.StateConflict || it.VersionID != versionB {
		t.Fatalf("sync of B: %+v, want a conflict", it)
	}

	renamed, err := p.a.ops.RenameDevice(ctx, p.idB, "Deck du salon")
	if err != nil || renamed.Device.DeviceID != p.idB || renamed.Device.Name != "Deck du salon" {
		t.Fatalf("rename of B from A: %+v, %v", renamed, err)
	}
	if _, err := p.a.ops.RenameDevice(ctx, strings.ToUpper(p.idA), "PC du bureau"); err != nil {
		t.Fatal(err)
	}
	var name string
	if err := p.svc.pool.QueryRow(ctx, `SELECT name FROM devices WHERE id::text = $1`, p.idB).Scan(&name); err != nil || name != "Deck du salon" {
		t.Errorf("name of B at the Service %q (%v)", name, err)
	}

	for side, d := range map[string]*device{"A": p.a, "B": p.b} {
		cs, err := d.ops.Conflicts(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(cs.Conflicts) != 1 || len(cs.Conflicts[0].Versions) != 2 {
			t.Fatalf("conflicts on %s: %+v", side, cs)
		}
		origins := map[string]string{}
		for _, v := range cs.Conflicts[0].Versions {
			origins[v.VersionID] = v.DeviceName
		}
		if origins[versionA] != "PC du bureau" || origins[versionB] != "Deck du salon" {
			t.Errorf("origins in the conflict on %s: %v", side, origins)
		}
		checkUnmarked(t, cs.Conflicts[0].Versions)
	}
	h, err := p.a.ops.History(ctx, "eden", synthtest.TitleA)
	if err != nil {
		t.Fatal(err)
	}
	origins := map[string]string{}
	for _, v := range h.Versions {
		origins[v.VersionID] = v.DeviceName
	}
	if origins[versionA] != "PC du bureau" || origins[versionB] != "Deck du salon" || origins[p.head] != "PC du bureau" {
		t.Errorf("origins in the history: %v", origins)
	}
}

// TestE2ERemovedDeviceIsRefusedVersionsKept (E07-REQ-17, E07-REQ-18): A
// removes B, whose Version is the Head of game A: the token of B is
// refused at once, its Version stays in the history with its origin and
// the archive stays; A cannot remove itself; the removed B may create an
// account of its own.
func TestE2ERemovedDeviceIsRefusedVersionsKept(t *testing.T) {
	ctx := context.Background()
	p := newAccount(t)
	if _, err := p.b.ops.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	synthtest.SwitchSave(t, p.b.appdata, "eden", synthtest.ProfileB, synthtest.TitleA, map[string]string{"save.bin": "progress of game A on the Deck"})
	resB, err := p.b.ops.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	versionB, _ := content(t, p.b.folderA("eden"))
	if it := itemA(t, resB, "eden"); it.State != daemon.StateUpToDate || it.Head != versionB {
		t.Fatalf("sync of B: %+v, want Head %s", it, versionB)
	}

	if _, err := p.a.ops.RemoveDevice(ctx, p.idA); codeOf(err) != daemon.CodeCurrentDevice {
		t.Errorf("A removing itself: %v", err)
	}
	// B by the shortest prefix of 8 characters or more that A does not share.
	n := 8
	for strings.HasPrefix(p.idA, p.idB[:n]) {
		n++
	}
	removed, err := p.a.ops.RemoveDevice(ctx, p.idB[:n])
	if err != nil || removed.Device.DeviceID != p.idB || removed.Device.State != protocol.DeviceStateRemoved || removed.Device.Name != "Deck" {
		t.Fatalf("removal of B: %+v, %v", removed, err)
	}
	if _, err := p.b.ops.Saves(ctx); codeOf(err) != daemon.CodeInvalidDeviceToken {
		t.Errorf("B lists the Saves after its removal: %v", err)
	}
	if _, err := p.b.ops.Devices(ctx); codeOf(err) != daemon.CodeInvalidDeviceToken {
		t.Errorf("B lists the Devices after its removal: %v", err)
	}
	var removedAt *time.Time
	var digest []byte
	if err := p.svc.pool.QueryRow(ctx, `SELECT removed_at, token_sha256 FROM devices WHERE id::text = $1`, p.idB).Scan(&removedAt, &digest); err != nil ||
		removedAt == nil || len(digest) != 32 {
		t.Errorf("row of B at the Service: removed %v, digest of %d bytes (%v)", removedAt, len(digest), err)
	}

	h, err := p.a.ops.History(ctx, "eden", synthtest.TitleA)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, v := range h.Versions {
		if v.VersionID == versionB {
			found = true
			if v.DeviceName != "Deck" || !v.Head {
				t.Errorf("Version of the removed B: %+v, want the Head from Deck", v)
			}
		}
	}
	if !found {
		t.Errorf("the Version of the removed B left the history: %+v", h.Versions)
	}
	if !p.svc.blobExists(t, p.player, versionB) {
		t.Errorf("the archive of the Version of the removed B is gone")
	}
	// A still prepares that Version.
	res, err := p.a.ops.Prepare(ctx, "eden")
	if err != nil {
		t.Fatal(err)
	}
	if it := itemA(t, res, "eden"); it.State != daemon.StateUpToDate || it.VersionID != versionB {
		t.Errorf("prepare of A after the removal: %+v, want %s", it, versionB)
	}
	list, err := p.a.ops.Devices(ctx)
	if err != nil || len(list.Devices) != 2 || list.Devices[1].State != protocol.DeviceStateRemoved {
		t.Errorf("devices after the removal: %+v, %v", list, err)
	}

	// Removed, B is no longer linked: it may create an account of its own.
	acc, err := p.b.ops.CreateAccount(ctx, daemon.AccountRequest{ServerURL: p.svc.url})
	if err != nil {
		t.Fatal(err)
	}
	if acc.PlayerID == p.player {
		t.Errorf("the new account of B is the former one")
	}
	if _, err := p.b.ops.Saves(ctx); err != nil {
		t.Errorf("B lists the Saves of its new account: %v", err)
	}
}

// codeOf is the code of an operation error, "" for another error.
func codeOf(err error) string {
	var oe *daemon.OpError
	if errors.As(err, &oe) {
		return oe.Code
	}
	return ""
}
