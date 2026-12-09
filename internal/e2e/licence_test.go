package e2e

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/licence"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// wall is the system time of a Daemon of these tests: the real time,
// shifted by the test. The Service runs on the real time too.
type wall struct {
	mu    sync.Mutex
	shift time.Duration
}

func (w *wall) now() time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	return time.Now().Add(w.shift)
}

func (w *wall) move(d time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.shift += d
}

// licensedDaemon returns the Daemon of a Windows device that checks the
// licence with the public key of svc, enrolled with token and scanned.
func licensedDaemon(t *testing.T, svc *service, appdata, token string, w *wall) (*daemon.Ops, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "SyncSave")
	ops, err := daemon.New(daemon.Config{
		StateDir: dir, GOOS: "windows", Getenv: synthtest.Env(appdata), Clock: &fakeClock{},
		Processes:   func() (map[string]bool, error) { return map[string]bool{}, nil },
		LicenceKeys: licence.NewKeySet(svc.licencePub), WallClock: w.now,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := ops.Enroll(ctx, svc.url, token); err != nil {
		t.Fatal(err)
	}
	if _, err := ops.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	return ops, dir
}

// heldClaims verifies the licence token the Daemon of dir holds.
func heldClaims(t *testing.T, svc *service, dir string) protocol.LicenceClaims {
	t.Helper()
	st, err := state.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	c, err := licence.Verify(st.LicenceToken, licence.NewKeySet(svc.licencePub))
	if err != nil {
		t.Fatalf("token held: %v", err)
	}
	return c
}

// licenceOf asks GET /v1/licence with a device token and verifies the
// token received.
func licenceOf(t *testing.T, svc *service, token string) protocol.LicenceClaims {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, svc.url+"/v1/licence", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out protocol.LicenceResponse
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&out) != nil {
		t.Fatalf("GET /v1/licence: %d", resp.StatusCode)
	}
	c, err := licence.Verify(out.Token, licence.NewKeySet(svc.licencePub))
	if err != nil {
		t.Fatalf("token of GET /v1/licence: %v", err)
	}
	return c
}

// putRefused sends an archive for id with a device token and returns the
// status and the problem code of the answer.
func putRefused(t *testing.T, svc *service, token, id string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut, svc.url+"/v1/blobs/"+id, bytes.NewReader([]byte("archive")))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var p protocol.Problem
	_ = json.NewDecoder(resp.Body).Decode(&p)
	return resp.StatusCode, p.Code
}

// queued lists the Versions of the queue of the Daemon of dir.
func queued(t *testing.T, dir string) []string {
	t.Helper()
	st, err := state.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, e := range st.Queue {
		ids = append(ids, e.VersionID)
	}
	return ids
}

// Verify of the ticket (E07-REQ-20, E07-REQ-30 to E07-REQ-35, INV-3,
// INV-15): the trial of the Player ends on the clock of the Service; the
// next synchronisation renews the token, which allows no upload: the new
// Version stays in its folder and in the queue (local_changes,
// licence_trial_ended), the Service refuses an archive by itself (403),
// and listing, history, prepare and export still work.
func TestE2ETrialEndedSuspendsUploadKeepsRecovery(t *testing.T) {
	svc := startService(t)
	ctx := context.Background()
	token, player := svc.enroll(t, "", "PC")
	app := t.TempDir()
	synthtest.EdenAndLichii(t, app)
	dev, dir := licensedDaemon(t, svc, app, token, &wall{})
	first, err := dev.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for k, it := range byKey(first) {
		if it.State != daemon.StateUpToDate {
			t.Fatalf("first sync %s: %+v", k, it)
		}
	}
	headA := itemA(t, first, "eden").VersionID
	if c := heldClaims(t, svc, dir); c.LicenceState != protocol.LicenceTrial || c.Rights.UploadUntil == nil || !c.Rights.DeviceSeat {
		t.Fatalf("token of the trial: %+v", c)
	}

	if _, err := svc.pool.Exec(ctx, `UPDATE players SET trial_started_at = now() - interval '15 days' WHERE id = $1`, player); err != nil {
		t.Fatal(err)
	}
	synthtest.SwitchSave(t, app, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "progress after the trial"})
	folder := saveFolder(app, "eden", synthtest.ProfileA, synthtest.TitleA)
	before := tree(t, folder)
	res, err := dev.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	eden := itemA(t, res, "eden")
	if eden.State != daemon.StateLocalChanges || eden.Cause != protocol.CodeLicenceTrialEnded {
		t.Errorf("after the trial: %+v", eden)
	}
	if svc.blobExists(t, player, eden.VersionID) {
		t.Error("the archive reached the Service after the trial")
	}
	if after := tree(t, folder); !maps.Equal(before, after) {
		t.Errorf("the save folder changed: %v, want %v", after, before)
	}
	if got := queued(t, dir); !slices.Contains(got, eden.VersionID) {
		t.Errorf("queue %v lost %s", got, eden.VersionID)
	}
	if c := heldClaims(t, svc, dir); c.LicenceState != protocol.LicenceTrialEnded || c.Rights.UploadUntil != nil {
		t.Errorf("token after the trial: %+v", c)
	}
	status, err := dev.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if ls := status.Licence; !ls.Checked || !ls.UploadSuspended || ls.Cause != protocol.CodeLicenceTrialEnded || ls.LicenceState != protocol.LicenceTrialEnded {
		t.Errorf("licence status: %+v", ls)
	}
	if code, p := putRefused(t, svc, token, eden.VersionID); code != http.StatusForbidden || p != protocol.CodeLicenceTrialEnded {
		t.Errorf("PUT after the trial: %d %s", code, p)
	}

	saves, err := dev.Saves(ctx)
	if err != nil || len(saves.Saves) != 2 {
		t.Fatalf("saves after the trial: %+v, %v", saves, err)
	}
	for _, s := range saves.Saves {
		if s.Key.TitleID == synthtest.TitleA && (s.Head == nil || *s.Head != headA) {
			t.Errorf("Head of A %v, want %s", s.Head, headA)
		}
	}
	if h, err := dev.History(ctx, "eden", synthtest.TitleA); err != nil || len(h.Versions) != 1 {
		t.Errorf("history after the trial: %+v, %v", h, err)
	}
	prep, err := dev.Prepare(ctx, "eden")
	if err != nil {
		t.Fatal(err)
	}
	for k, it := range byKey(prep) {
		if it.State == daemon.StateFailed || it.State == daemon.StateUnverified {
			t.Errorf("prepare after the trial %s: %+v", k, it)
		}
	}
	out := filepath.Join(t.TempDir(), "export")
	exp, err := dev.Export(ctx, out)
	if err != nil || len(exp.Saves) != 2 {
		t.Fatalf("export after the trial: %+v, %v", exp, err)
	}
	if id, _ := content(t, filepath.Join(out, "switch", "switch-save-fs", synthtest.TitleA+"--account")); id != headA {
		t.Errorf("exported %s, want the Head %s", id, headA)
	}
}

// Verify of the ticket (E07-REQ-26, E07-REQ-30, INV-3): the Service is
// down and the system clock is 31 days past the token held: the Daemon
// suspends the upload by itself (local_changes, licence_expired) and keeps
// the Version in its folder and in the queue. The Service is back: its new
// token, issued on its own clock, opens the upload again.
func TestE2EOfflineThirtyOneDaysSuspends(t *testing.T) {
	svc := startService(t)
	ctx := context.Background()
	token, player := svc.enroll(t, "", "PC")
	app := t.TempDir()
	synthtest.EdenAndLichii(t, app)
	w := &wall{}
	dev, dir := licensedDaemon(t, svc, app, token, w)
	if _, err := dev.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	// The first synchronisation stored a token valid 30 days.
	heldClaims(t, svc, dir)

	svc.stop()
	w.move(31 * 24 * time.Hour)
	synthtest.SwitchSave(t, app, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "progress 31 days later"})
	folder := saveFolder(app, "eden", synthtest.ProfileA, synthtest.TitleA)
	before := tree(t, folder)
	res, err := dev.Finish(ctx, "eden")
	if err != nil {
		t.Fatal(err)
	}
	eden := itemA(t, res, "eden")
	if eden.State != daemon.StateLocalChanges || eden.Cause != protocol.CodeLicenceExpired {
		t.Errorf("31 days later: %+v", eden)
	}
	if after := tree(t, folder); !maps.Equal(before, after) {
		t.Errorf("the save folder changed: %v, want %v", after, before)
	}
	if got := queued(t, dir); !slices.Contains(got, eden.VersionID) {
		t.Errorf("queue %v lost %s", got, eden.VersionID)
	}
	status, err := dev.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if ls := status.Licence; !ls.UploadSuspended || ls.Cause != protocol.CodeLicenceExpired {
		t.Errorf("licence status: %+v", ls)
	}

	svc.restart(t)
	w.move(-31 * 24 * time.Hour)
	res, err = dev.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if it := itemA(t, res, "eden"); it.State != daemon.StateUpToDate || it.Head != eden.VersionID {
		t.Errorf("back online: %+v", it)
	}
	if !svc.blobExists(t, player, eden.VersionID) {
		t.Error("the queue was not sent with a new token")
	}
}

// Verify of the ticket (E07-REQ-37, E07-REQ-38): four active Devices and a
// web session created before them: the three oldest Devices hold the
// seats, the web session does not count. The fourth gets a token without
// a seat: its saves wait (local_changes, licence_device_limit), the
// Service refuses its archives (403) and it can still list and export.
// Once one of the three is removed, its next token holds a seat and the
// queue goes.
func TestE2EFourthDeviceWithoutSeat(t *testing.T) {
	svc := startService(t)
	ctx := context.Background()
	pcToken, player := svc.enroll(t, "", "PC")
	tokens := map[string]string{"PC": pcToken}
	names := []string{"PC", "Deck", "Handheld", "Laptop"}
	for _, name := range names[1:] {
		tokens[name], _ = svc.enroll(t, player, name)
	}
	base := time.Now().Add(-time.Hour)
	for i, name := range names {
		if _, err := svc.pool.Exec(ctx, `UPDATE devices SET created_at = $2 WHERE player_id = $1 AND name = $3`,
			player, base.Add(time.Duration(i)*time.Minute), name); err != nil {
			t.Fatal(err)
		}
	}
	digest := sha256.Sum256([]byte("ssd_web_session_of_the_test"))
	if _, err := svc.pool.Exec(ctx, `
		INSERT INTO devices (id, player_id, name, token_sha256, created_at, type)
		VALUES ($1, $2, 'Browser', $3, $4, 'web')`,
		uuid.Must(uuid.NewV7()).String(), player, digest[:], base.Add(-time.Hour)); err != nil {
		t.Fatalf("insert a web session: %v", err)
	}
	for _, name := range names[:3] {
		if c := licenceOf(t, svc, tokens[name]); !c.Rights.DeviceSeat || c.Rights.UploadUntil == nil {
			t.Errorf("%s: %+v, want a seat", name, c.Rights)
		}
	}

	app := t.TempDir()
	synthtest.EdenAndLichii(t, app)
	dev, dir := licensedDaemon(t, svc, app, tokens["Laptop"], &wall{})
	res, err := dev.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for k, it := range byKey(res) {
		if it.State != daemon.StateLocalChanges || it.Cause != protocol.CodeLicenceDeviceLimit {
			t.Errorf("fourth Device %s: %+v", k, it)
		}
	}
	eden := itemA(t, res, "eden")
	if svc.blobExists(t, player, eden.VersionID) {
		t.Error("the archive of the fourth Device reached the Service")
	}
	if c := heldClaims(t, svc, dir); c.Rights.DeviceSeat || c.Rights.UploadUntil != nil {
		t.Errorf("token of the fourth Device: %+v", c.Rights)
	}
	if code, p := putRefused(t, svc, tokens["Laptop"], eden.VersionID); code != http.StatusForbidden || p != protocol.CodeLicenceDeviceLimit {
		t.Errorf("PUT of the fourth Device: %d %s", code, p)
	}
	if _, err := dev.Saves(ctx); err != nil {
		t.Errorf("the fourth Device lists the Saves: %v", err)
	}
	if exp, err := dev.Export(ctx, filepath.Join(t.TempDir(), "export")); err != nil || len(exp.Saves) != 0 {
		t.Errorf("export of the fourth Device: %+v, %v", exp, err)
	}

	var pc string
	if err := svc.pool.QueryRow(ctx, `SELECT id::text FROM devices WHERE player_id = $1 AND name = 'PC'`, player).Scan(&pc); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.st.RemoveDevice(ctx, player, pc, ""); err != nil {
		t.Fatal(err)
	}
	res, err = dev.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if c := heldClaims(t, svc, dir); !c.Rights.DeviceSeat {
		t.Errorf("token after a seat was freed: %+v", c.Rights)
	}
	for k, it := range byKey(res) {
		if it.State != daemon.StateUpToDate || !protocol.ValidVersionID(it.Head) {
			t.Errorf("after a seat was freed %s: %+v", k, it)
		}
	}
	if !svc.blobExists(t, player, eden.VersionID) {
		t.Error("the queue was not sent once the Device held a seat")
	}
}

// Follow-up review of 7.2 (PARC-10, INV-3, INV-15): a fourth Device without
// a seat that has a save of its own, different from the Head of the
// account, meets a Conflict found on this device that it cannot send. Its
// version stays in its folder and in the queue; restore and resolve name
// the licence cause and send the player to syncsave export, which writes
// the Heads of the account outside the emulator folders.
func TestE2EFourthDeviceWithOwnSaveGetsTheHeadsByExport(t *testing.T) {
	svc := startService(t)
	ctx := context.Background()
	pcToken, player := svc.enroll(t, "", "PC")
	tokens := map[string]string{"PC": pcToken}
	names := []string{"PC", "Deck", "Handheld", "Laptop"}
	for _, name := range names[1:] {
		tokens[name], _ = svc.enroll(t, player, name)
	}
	base := time.Now().Add(-time.Hour)
	for i, name := range names {
		if _, err := svc.pool.Exec(ctx, `UPDATE devices SET created_at = $2 WHERE player_id = $1 AND name = $3`,
			player, base.Add(time.Duration(i)*time.Minute), name); err != nil {
			t.Fatal(err)
		}
	}

	// The PC holds a seat and sends its saves: the Heads of the account.
	appPC := t.TempDir()
	synthtest.EdenAndLichii(t, appPC)
	pc, _ := newDaemon(t, appPC)
	if _, err := pc.Enroll(ctx, svc.url, tokens["PC"]); err != nil {
		t.Fatal(err)
	}
	if _, err := pc.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	resPC, err := pc.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	headA := itemA(t, resPC, "eden").VersionID
	if !svc.blobExists(t, player, headA) {
		t.Fatalf("test setup: the PC did not send %s", headA)
	}

	// The fourth Device played game A on its own.
	app := t.TempDir()
	synthtest.EdenAndLichii(t, app)
	synthtest.SwitchSave(t, app, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "progress of the fourth Device"})
	folder := saveFolder(app, "eden", synthtest.ProfileA, synthtest.TitleA)
	before := tree(t, folder)
	dev, dir := licensedDaemon(t, svc, app, tokens["Laptop"], &wall{})
	res, err := dev.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	eden := itemA(t, res, "eden")
	if eden.State != daemon.StateConflict || eden.VersionID == headA || !protocol.ValidVersionID(eden.VersionID) {
		t.Fatalf("fourth Device with its own save: %+v", eden)
	}
	local := eden.VersionID
	if after := tree(t, folder); !maps.Equal(before, after) {
		t.Errorf("the save folder changed: %v, want %v", after, before)
	}
	if got := queued(t, dir); !slices.Contains(got, local) {
		t.Errorf("queue %v lost %s", got, local)
	}
	if svc.blobExists(t, player, local) {
		t.Error("the archive of the fourth Device reached the Service")
	}
	status, err := dev.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if ls := status.Licence; !ls.UploadSuspended || ls.Cause != protocol.CodeLicenceDeviceLimit {
		t.Errorf("licence status: %+v", ls)
	}

	// Restore and resolve cannot write the Head over the version that
	// waits: they say why and point to the export.
	var oe *daemon.OpError
	if _, err := dev.Restore(ctx, "eden", synthtest.TitleA, headA); !errors.As(err, &oe) || oe.Code != daemon.CodeConflictOpen ||
		!strings.Contains(oe.Message, protocol.CodeLicenceDeviceLimit) || !strings.Contains(oe.Message, "syncsave export") {
		t.Errorf("restore of the Head: %v", err)
	}
	oe = nil
	if _, err := dev.Resolve(ctx, local); !errors.As(err, &oe) || oe.Code != daemon.CodeUnsentVersion ||
		!strings.Contains(oe.Message, protocol.CodeLicenceDeviceLimit) || !strings.Contains(oe.Message, "syncsave export") ||
		strings.Contains(oe.Message, "run syncsave sync") {
		t.Errorf("resolve with the version of this device: %v", err)
	}
	if after := tree(t, folder); !maps.Equal(before, after) {
		t.Errorf("the save folder changed after restore and resolve: %v, want %v", after, before)
	}

	// The export writes the Heads of the account; the version of the fourth
	// Device stays in its folder and in the queue.
	out := filepath.Join(t.TempDir(), "export")
	exp, err := dev.Export(ctx, out)
	if err != nil || len(exp.Saves) != 2 {
		t.Fatalf("export of the fourth Device: %+v, %v", exp, err)
	}
	for _, s := range exp.Saves {
		if s.Key.TitleID == synthtest.TitleA && s.VersionID != headA {
			t.Errorf("exported %s for game A, want the Head %s", s.VersionID, headA)
		}
	}
	if after := tree(t, folder); !maps.Equal(before, after) {
		t.Errorf("the save folder changed after the export: %v, want %v", after, before)
	}
	if got := queued(t, dir); !slices.Contains(got, local) {
		t.Errorf("queue %v lost %s after the export", got, local)
	}
}
