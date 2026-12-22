package daemon_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/licence"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// wallClock is the simulated system time of a Daemon that checks the
// licence: it moves only when a test sets it. No test waits for real.
type wallClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *wallClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *wallClock) set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

// licensedDevice is a Daemon that checks the licence, its fake Service, the
// key that signs the licence tokens (generated in memory for the test) and
// the simulated system time.
type licensedDevice struct {
	*fixture
	svc  *servicetest.Service
	priv ed25519.PrivateKey
	wall *wallClock
}

// licensed is synced with a Daemon that trusts the public key of the
// licence tokens of its fake Service. The system time starts at the clock
// of the Service and the build date is well before: the bounded time is
// the clock of the Service until a test moves the system time. The first
// synchronisation receives a token of the trial, seated, and sends both
// saves.
func licensed(t *testing.T) *licensedDevice {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	svc := servicetest.New(t)
	svc.SetLicenceKey(priv)
	f := newFixture(t)
	wall := &wallClock{now: svc.Now()}
	f.licenceKeys = licence.NewKeySet(pub)
	f.wallClock = wall.Now
	f.buildTime = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	f.reopen()
	synthtest.EdenAndLichii(t, f.appdata)
	f.enroll(svc)
	f.scan()
	for k, it := range f.sync() {
		if it.State != daemon.StateUpToDate {
			t.Fatalf("first sync %s: %+v", k, it)
		}
	}
	return &licensedDevice{fixture: f, svc: svc, priv: priv, wall: wall}
}

// claims verifies the token held by the Daemon.
func (d *licensedDevice) claims() protocol.LicenceClaims {
	d.t.Helper()
	c, err := licence.Verify(d.state().LicenceToken, d.licenceKeys)
	if err != nil {
		d.t.Fatalf("token held: %v", err)
	}
	return c
}

// statusOf returns the status of a Binding.
func statusOf(t *testing.T, res daemon.StatusResult, key protocol.SaveKey, adapter string) daemon.StatusBinding {
	t.Helper()
	for _, s := range res.Saves {
		if s.Key != key {
			continue
		}
		for _, b := range s.Bindings {
			if b.Adapter == adapter {
				return b
			}
		}
	}
	t.Fatalf("no status for %s of %s", adapter, key.TitleID)
	return daemon.StatusBinding{}
}

// queuedIDs lists the Versions of the queue.
func queuedIDs(st *state.State) []string {
	var ids []string
	for _, e := range st.Queue {
		ids = append(ids, e.VersionID)
	}
	return ids
}

// tamper changes one character inside the signature of a token.
func tamper(token string) string {
	i := strings.LastIndex(token, ".") + 10
	c := byte('A')
	if token[i] == 'A' {
		c = 'B'
	}
	return token[:i] + string(c) + token[i+1:]
}

// Must not change: a Daemon that holds no trusted licence key synchronises
// as before this story and never asks for a licence token, even from a
// Service that signs them.
func TestUncheckedWithoutKeysNoLicenceCall(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	svc := servicetest.New(t)
	svc.SetLicenceKey(priv)
	f := newFixture(t)
	f.licenceKeys = licence.NewKeySet()
	f.reopen()
	synthtest.EdenAndLichii(t, f.appdata)
	f.enroll(svc)
	f.scan()
	f.sync()
	v := f.play("eden", synthtest.TitleA, "new progress")
	if it := f.sync()["eden/"+synthtest.TitleA]; !sent(it) || it.VersionID != v {
		t.Errorf("sync without a licence key: %+v", it)
	}
	if n := svc.LicenceCalls(); n != 0 {
		t.Errorf("%d calls to GET /v1/licence without a trusted key", n)
	}
	// Story 6.1: the last time of the Service is the Date of its answers now
	// (E06-REQ-26), with or without a licence: the clock of the Service.
	if st := f.state(); st.LicenceToken != "" || st.LastServiceTime != licence.FormatTime(svc.Now()) || st.LicenceRefusal != "" {
		t.Errorf("licence state written: %q %q %q", st.LicenceToken, st.LastServiceTime, st.LicenceRefusal)
	}
	if ls := f.status().Licence; ls.Checked || ls.UploadSuspended || ls.Cause != "" || ls.ExpiresAt != nil {
		t.Errorf("licence status %+v", ls)
	}
}

// The default configuration trusts the keys embedded in the binary: with at
// least one, the Daemon checks the licence and asks for a token; one signed
// by a key the binary does not trust is never held, and the Service then
// decides on the uploads. The test holds whatever keys.json lists.
func TestDefaultTrustsTheEmbeddedLicenceKeys(t *testing.T) {
	keys, err := licence.EmbeddedKeys()
	if err != nil {
		t.Fatal(err)
	}
	checks := keys.Len() > 0
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	svc := servicetest.New(t)
	svc.SetLicenceKey(priv)
	f := newFixture(t)
	synthtest.EdenAndLichii(t, f.appdata)
	f.enroll(svc)
	f.scan()
	f.sync()
	if ls := f.status().Licence; ls.Checked != checks || ls.UploadSuspended || ls.Cause != "" {
		t.Errorf("licence status with %d embedded keys: %+v", keys.Len(), ls)
	}
	if n := svc.LicenceCalls(); (n > 0) != checks {
		t.Errorf("%d calls to GET /v1/licence with %d embedded keys", n, keys.Len())
	}
	if st := f.state(); st.LicenceToken != "" {
		t.Error("the Daemon holds a token signed by a key it does not trust")
	}
	v := f.play("eden", synthtest.TitleA, "new progress")
	if it := f.sync()["eden/"+synthtest.TitleA]; !sent(it) || it.VersionID != v {
		t.Errorf("sync with the embedded keys: %+v", it)
	}
}

// E07-REQ-29: each synchronisation that reaches the Service renews the
// token; the token held is the last one, the last time of the Service
// seen is its issued_at and never moves back; a renewal that fails keeps
// the token held, and no log line holds a token.
func TestLicenceRenewedOnOnlineSync(t *testing.T) {
	d := licensed(t)
	var logs bytes.Buffer
	d.logger = slog.New(slog.NewTextHandler(&logs, nil))
	d.reopen()
	first := d.state().LicenceToken
	c := d.claims()
	if d.svc.LicenceCalls() != 1 || c.IssuedAt != licence.FormatTime(d.svc.Now()) || d.state().LastServiceTime != c.IssuedAt ||
		c.DeviceID != servicetest.DeviceID || c.PlayerID != servicetest.PlayerID || c.LicenceState != protocol.LicenceTrial {
		t.Fatalf("first token: %d calls, %+v, last time %q", d.svc.LicenceCalls(), c, d.state().LastServiceTime)
	}

	d.svc.Advance(24 * time.Hour)
	d.wall.set(d.svc.Now())
	d.sync()
	second := d.state().LicenceToken
	c2 := d.claims()
	if second == first || d.svc.LicenceCalls() != 2 || c2.IssuedAt != licence.FormatTime(d.svc.Now()) || d.state().LastServiceTime != c2.IssuedAt {
		t.Errorf("renewed token: %d calls, %+v, last time %q", d.svc.LicenceCalls(), c2, d.state().LastServiceTime)
	}

	// The Service cannot sign any more (503 licence_unavailable): the token
	// held stays.
	d.svc.SetLicenceKey(nil)
	d.sync()
	if st := d.state(); st.LicenceToken != second || st.LastServiceTime != c2.IssuedAt || d.svc.LicenceCalls() != 3 {
		t.Errorf("after a failed renewal: same token %v, last time %q, %d calls", st.LicenceToken == second, st.LastServiceTime, d.svc.LicenceCalls())
	}
	if !strings.Contains(logs.String(), protocol.CodeLicenceUnavailable) {
		t.Errorf("the failed renewal is not logged:\n%s", logs.String())
	}

	// The clock of the Service moved back: the last time seen does not.
	d.svc.SetLicenceKey(d.priv)
	d.svc.Advance(-48 * time.Hour)
	d.sync()
	if st := d.state(); st.LastServiceTime != c2.IssuedAt {
		t.Errorf("last time of the Service %q moved back from %q", st.LastServiceTime, c2.IssuedAt)
	}
	for _, secret := range []string{licence.TokenPrefix, servicetest.Token, first, second} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("a log line holds a token:\n%s", logs.String())
		}
	}
}

// E04-REQ-89, INV-16: a trial started 3 days ago on the clock of the
// Service (the token renewed then says so) has 11 days left, whatever the
// system clock says; after its end, no day left is shown, never a negative
// number.
func TestE04REQ89TrialDaysLeftOnTheServiceClock(t *testing.T) {
	d := licensed(t)
	if ls := d.status().Licence; ls.TrialDaysLeft == nil || *ls.TrialDaysLeft != 14 {
		t.Fatalf("days left at the start of the trial: %+v", ls.TrialDaysLeft)
	}
	d.svc.Advance(3 * 24 * time.Hour)
	// A system clock in 1970 changes nothing.
	d.wall.set(time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC))
	d.sync()
	ls := d.status().Licence
	if ls.LicenceState != protocol.LicenceTrial || ls.TrialDaysLeft == nil || *ls.TrialDaysLeft != 11 {
		t.Errorf("days left after 3 days: %+v (%v)", ls, ls.TrialDaysLeft)
	}
	// Nor does a system clock a year later, read by the status only.
	d.wall.set(d.svc.Now().AddDate(1, 0, 0))
	if ls := d.status().Licence; ls.TrialDaysLeft == nil || *ls.TrialDaysLeft != 11 {
		t.Errorf("days left with a clock a year later: %v", ls.TrialDaysLeft)
	}
	d.wall.set(time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC))

	// Half a day later on the Service: still 11 days, rounded up.
	d.svc.Advance(12 * time.Hour)
	d.sync()
	if ls := d.status().Licence; ls.TrialDaysLeft == nil || *ls.TrialDaysLeft != 11 {
		t.Errorf("days left after 3.5 days: %v", ls.TrialDaysLeft)
	}

	// Past the trial: the token says trial_ended, no day count.
	d.svc.Advance(20 * 24 * time.Hour)
	d.sync()
	if ls := d.status().Licence; ls.LicenceState != protocol.LicenceTrialEnded || ls.TrialDaysLeft != nil {
		t.Errorf("after the trial: %+v (%v)", ls, ls.TrialDaysLeft)
	}
}

// E04-REQ-89: without a verified token (no trusted key, or a token altered)
// the Daemon gives no day count.
func TestE04REQ89NoTrialDaysWithoutAVerifiedToken(t *testing.T) {
	d := licensed(t)
	st := d.state()
	st.LicenceToken = tamper(st.LicenceToken)
	if err := state.Save(d.stateDir, st); err != nil {
		t.Fatal(err)
	}
	if ls := d.status().Licence; ls.TrialDaysLeft != nil || ls.LicenceState != "" {
		t.Errorf("altered token: %+v (%v)", ls, ls.TrialDaysLeft)
	}

	f := newFixture(t)
	f.licenceKeys = licence.NewKeySet()
	f.reopen()
	f.enroll(servicetest.New(t))
	if ls := f.status().Licence; ls.Checked || ls.TrialDaysLeft != nil {
		t.Errorf("unchecked licence: %+v (%v)", ls, ls.TrialDaysLeft)
	}
}

// E07-REQ-26: offline, a valid token held lets the Versions wait as
// upload_pending and go once the Service is back; a token whose signature
// was altered suspends the upload (local_changes, licence_invalid), found
// without any call to the Service.
func TestOfflineValidTokenAllowsUpload(t *testing.T) {
	d := licensed(t)
	calls := d.svc.LicenceCalls()
	d.svc.Down()
	v := d.play("eden", synthtest.TitleA, "offline progress")
	if it := d.sync()["eden/"+synthtest.TitleA]; it.State != daemon.StateUploadPending || it.Cause != "" {
		t.Errorf("offline with a valid token: %+v", it)
	}
	ls := d.status().Licence
	if !ls.Checked || ls.UploadSuspended || ls.Cause != "" || ls.LicenceState != protocol.LicenceTrial || ls.ExpiresAt == nil || ls.UploadUntil == nil {
		t.Errorf("licence status offline: %+v", ls)
	}
	if n := d.svc.LicenceCalls(); n != calls {
		t.Errorf("GET /v1/licence called offline: %d, want %d", n, calls)
	}
	d.svc.Up()
	if it := d.sync()["eden/"+synthtest.TitleA]; !sent(it) || it.VersionID != v {
		t.Errorf("back online: %+v", it)
	}

	st := d.state()
	st.LicenceToken = tamper(st.LicenceToken)
	if err := state.Save(d.stateDir, st); err != nil {
		t.Fatal(err)
	}
	d.svc.Down()
	calls = d.svc.LicenceCalls()
	v2 := d.play("eden", synthtest.TitleA, "progress with an altered token")
	if it := d.sync()["eden/"+synthtest.TitleA]; it.State != daemon.StateLocalChanges || it.Cause != protocol.CodeLicenceInvalid || it.VersionID != v2 {
		t.Errorf("altered token: %+v", it)
	}
	if ls := d.status().Licence; !ls.UploadSuspended || ls.Cause != protocol.CodeLicenceInvalid || ls.LicenceState != "" || ls.ExpiresAt != nil {
		t.Errorf("licence status with an altered token: %+v", ls)
	}
	if n := d.svc.LicenceCalls(); n != calls {
		t.Errorf("the check of the token called the Service: %d, want %d", n, calls)
	}
	if !slices.Contains(queuedIDs(d.state()), v2) {
		t.Errorf("queue %v lost %s", queuedIDs(d.state()), v2)
	}
	// Back online, the Service signs a new token: the queue goes.
	d.svc.Up()
	if it := d.sync()["eden/"+synthtest.TitleA]; !sent(it) || it.VersionID != v2 {
		t.Errorf("after a new token: %+v", it)
	}
}

// E07-REQ-27, E07-REQ-28: a system clock in 1970 neither refuses a token
// issued by the Service nor keeps one open: the bounded time is the last
// time of the Service seen. The upload goes while the trial runs, the
// decisions are those of a right clock (Lichii gets the Version), and the
// upload stops once the Service is past the end of the trial.
func TestBoundedNowUsesLastServiceTime(t *testing.T) {
	d := licensed(t)
	d.wall.set(time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC))
	v := d.play("eden", synthtest.TitleA, "progress at 1970")
	items := d.sync()
	if it := items["eden/"+synthtest.TitleA]; !sent(it) || it.VersionID != v {
		t.Errorf("upload at 1970: %+v", it)
	}
	if got := d.idOf("lichii", synthtest.TitleA); got != v {
		t.Errorf("Lichii holds %s, want %s", got, v)
	}
	if st := d.state(); st.LastServiceTime != licence.FormatTime(d.svc.Now()) {
		t.Errorf("last time of the Service %q, want %s", st.LastServiceTime, licence.FormatTime(d.svc.Now()))
	}

	// 20 days later on the clock of the Service, the trial (14 days) is
	// over; the system clock still says 1970.
	d.svc.Advance(20 * 24 * time.Hour)
	v2 := d.play("eden", synthtest.TitleA, "progress after the trial")
	puts := d.svc.Puts()
	if it := d.sync()["eden/"+synthtest.TitleA]; it.State != daemon.StateLocalChanges || it.Cause != protocol.CodeLicenceTrialEnded || it.VersionID != v2 {
		t.Errorf("after the trial at 1970: %+v", it)
	}
	if d.svc.Puts() != puts || d.svc.Calls(http.MethodPut, "/v1/blobs/"+v2) != 0 {
		t.Errorf("an archive was sent after the trial")
	}
	if st := d.state(); st.LastServiceTime != licence.FormatTime(d.svc.Now()) {
		t.Errorf("last time of the Service %q, want %s", st.LastServiceTime, licence.FormatTime(d.svc.Now()))
	}
}

// E07-REQ-30 to E07-REQ-34, INV-3: 31 days after its token, offline, the
// Daemon keeps the new Version in its folder and in the queue; the Save is
// local_changes with the cause licence_expired, in the result and the
// status. Back online with an active licence, the queue goes.
func TestExpiredTokenSuspendsUploadKeepsLocal(t *testing.T) {
	d := licensed(t)
	d.svc.SetLicence(protocol.LicenceActive, true, "")
	d.sync()
	if c := d.claims(); c.LicenceState != protocol.LicenceActive || c.Rights.UploadUntil == nil || *c.Rights.UploadUntil != c.ExpiresAt {
		t.Fatalf("token of the active licence: %+v", c)
	}
	d.svc.Down()
	d.wall.set(d.svc.Now().Add(31 * 24 * time.Hour))
	v := d.play("eden", synthtest.TitleA, "progress 31 days later")
	before := snapshot(t, d.dir("eden", synthtest.TitleA))
	it := d.sync()["eden/"+synthtest.TitleA]
	if it.State != daemon.StateLocalChanges || it.Cause != protocol.CodeLicenceExpired || it.VersionID != v {
		t.Errorf("expired token: %+v", it)
	}
	sameTree(t, before, snapshot(t, d.dir("eden", synthtest.TitleA)))
	if got := queuedIDs(d.state()); !slices.Contains(got, v) {
		t.Errorf("queue %v lost %s", got, v)
	}
	res := d.status()
	if ls := res.Licence; !ls.Checked || !ls.UploadSuspended || ls.Cause != protocol.CodeLicenceExpired || ls.LicenceState != protocol.LicenceActive {
		t.Errorf("licence status: %+v", ls)
	}
	if b := statusOf(t, res, keyA(), "eden"); b.State != daemon.StateLocalChanges || b.Cause != protocol.CodeLicenceExpired {
		t.Errorf("status of Eden: %+v", b)
	}
	if res.QueueLength == 0 {
		t.Errorf("status: empty queue")
	}

	d.svc.Up()
	d.svc.Advance(31 * 24 * time.Hour)
	if it := d.sync()["eden/"+synthtest.TitleA]; !sent(it) || it.VersionID != v {
		t.Errorf("back online with an active licence: %+v", it)
	}
	if st := d.state(); len(st.Queue) != 0 {
		t.Errorf("queue %v after the upload", queuedIDs(st))
	}
	if ls := d.status().Licence; ls.UploadSuspended || ls.Cause != "" {
		t.Errorf("licence status after the upload: %+v", ls)
	}
}

// INV-15: while the token held suspends the upload, restore, prepare and
// export work as without it; a Version that waits is never written over.
func TestSuspendedPrepareRestoreStillWork(t *testing.T) {
	d := licensed(t)
	head, _ := d.svc.Head(keyA())
	versions := []string{head}
	for i := 1; i <= 3; i++ {
		v := d.play("eden", synthtest.TitleA, fmt.Sprintf("progress %d", i))
		if it := d.sync()["eden/"+synthtest.TitleA]; !sent(it) {
			t.Fatalf("Version %d: %+v", i, it)
		}
		versions = append(versions, v)
	}
	// The Service no longer signs and the token held is 31 days old.
	d.svc.SetLicenceKey(nil)
	d.wall.set(d.svc.Now().Add(31 * 24 * time.Hour))
	if ls := d.status().Licence; !ls.UploadSuspended || ls.Cause != protocol.CodeLicenceExpired {
		t.Fatalf("test setup: licence status %+v", ls)
	}

	res := d.restore("eden", synthtest.TitleA, versions[1])
	if res.Head != versions[1] {
		t.Errorf("restore while suspended: %+v", res)
	}
	if got, _ := d.svc.Head(keyA()); got != versions[1] {
		t.Errorf("Head %s, want %s", got, versions[1])
	}
	for _, emu := range []string{"eden", "lichii"} {
		if got := d.idOf(emu, synthtest.TitleA); got != versions[1] {
			t.Errorf("%s holds %s, want the restored Version", emu, got)
		}
	}
	for k, it := range d.prepare("eden") {
		if it.State != daemon.StateUpToDate {
			t.Errorf("prepare while suspended %s: %+v", k, it)
		}
	}

	v := d.play("eden", synthtest.TitleA, "progress while suspended")
	before := snapshot(t, d.dir("eden", synthtest.TitleA))
	if it := d.sync()["eden/"+synthtest.TitleA]; it.State != daemon.StateLocalChanges || it.Cause != protocol.CodeLicenceExpired {
		t.Errorf("sync while suspended: %+v", it)
	}
	if it := d.prepare("eden")["eden/"+synthtest.TitleA]; it.State != daemon.StateLocalChanges || it.Cause != protocol.CodeLicenceExpired || it.VersionID != v {
		t.Errorf("prepare with a Version that waits: %+v", it)
	}
	sameTree(t, before, snapshot(t, d.dir("eden", synthtest.TitleA)))

	out := filepath.Join(t.TempDir(), "export")
	exp, err := d.ops.Export(context.Background(), out)
	if err != nil || len(exp.Saves) != 2 {
		t.Fatalf("export while suspended: %+v, %v", exp, err)
	}
	if got := idOfFolder(t, filepath.Join(out, "switch", "switch-save-fs", synthtest.TitleA+"--account")); got != versions[1] {
		t.Errorf("exported %s, want the Head %s", got, versions[1])
	}
}

// INV-15: while the Service refuses the uploads of the Player (refunded),
// choosing a Version of a Conflict still works.
func TestSuspendedResolveStillWorks(t *testing.T) {
	_, b, svc, vA, _, id := twoDeviceConflict(t)
	svc.SetLicence(protocol.LicenceRefunded, true, protocol.CodeLicenceRefunded)
	res := b.resolve(vA)
	if res.Head != vA || res.ConflictID != id {
		t.Errorf("resolve while refused: %+v", res)
	}
	if head, _ := svc.Head(keyA()); head != vA || !svc.Resolved(id) {
		t.Errorf("Head %s, resolved %v", head, svc.Resolved(id))
	}
	if got := b.idOf("eden", synthtest.TitleA); got != vA {
		t.Errorf("the VM holds %s, want %s", got, vA)
	}
}

// E07-REQ-35, E07-REQ-36, INV-3, INV-15: a Daemon that does not check the
// licence meets the refusal of the Service (403 licence_refunded): the
// restoration of a kept Version still works; new Versions stay in their
// folders and in the queue, local_changes with the cause licence_refunded,
// nothing fails, and the run stops at the first refusal. Once the licence
// is active again, the queue goes and the cause is gone.
func TestServiceLicenceRefusalKeepsEntry(t *testing.T) {
	f, svc := synced(t)
	// No trusted key, whatever the binary embeds.
	f.licenceKeys = licence.NewKeySet()
	f.reopen()
	h0, _ := svc.Head(keyA())
	if it := f.sync()["eden/"+synthtest.TitleA]; it.State != daemon.StateUpToDate {
		t.Fatalf("test setup: %+v", it)
	}
	v1 := f.play("eden", synthtest.TitleA, "progress 1")
	if it := f.sync()["eden/"+synthtest.TitleA]; !sent(it) || it.VersionID != v1 {
		t.Fatalf("test setup: %+v", it)
	}
	svc.SetLicence(protocol.LicenceRefunded, true, protocol.CodeLicenceRefunded)

	if res := f.restore("eden", synthtest.TitleA, h0); res.Head != h0 {
		t.Errorf("restore while refused: %+v", res)
	}
	if got := f.idOf("eden", synthtest.TitleA); got != h0 {
		t.Errorf("Eden holds %s, want the restored %s", got, h0)
	}

	vA := f.play("eden", synthtest.TitleA, "progress of A after the refund")
	vB := f.play("eden", synthtest.TitleB, "progress of B after the refund")
	before := snapshot(t, f.dir("eden", synthtest.TitleA))
	items := f.sync()
	for _, k := range []string{"eden/" + synthtest.TitleA, "eden/" + synthtest.TitleB} {
		if it := items[k]; it.State != daemon.StateLocalChanges || it.Cause != protocol.CodeLicenceRefunded {
			t.Errorf("%s refused: %+v", k, it)
		}
	}
	sameTree(t, before, snapshot(t, f.dir("eden", synthtest.TitleA)))
	st := f.state()
	if got := queuedIDs(st); !slices.Contains(got, vA) || !slices.Contains(got, vB) {
		t.Errorf("queue %v, want %s and %s", got, vA, vB)
	}
	if st.LicenceRefusal != protocol.CodeLicenceRefunded {
		t.Errorf("licence refusal %q", st.LicenceRefusal)
	}
	if n := svc.Calls(http.MethodPut, "/v1/blobs/"+vA) + svc.Calls(http.MethodPut, "/v1/blobs/"+vB); n != 1 {
		t.Errorf("%d archives tried, want 1: the run stops at the first refusal", n)
	}
	res := f.status()
	if ls := res.Licence; ls.Checked || !ls.UploadSuspended || ls.Cause != protocol.CodeLicenceRefunded {
		t.Errorf("licence status: %+v", ls)
	}
	if b := statusOf(t, res, keyA(), "eden"); b.State != daemon.StateLocalChanges || b.Cause != protocol.CodeLicenceRefunded {
		t.Errorf("status of Eden: %+v", b)
	}

	svc.SetLicence(protocol.LicenceActive, true, "")
	items = f.sync()
	for _, k := range []string{"eden/" + synthtest.TitleA, "eden/" + synthtest.TitleB} {
		if it := items[k]; !sent(it) {
			t.Errorf("%s after the licence came back: %+v", k, it)
		}
	}
	if st := f.state(); st.LicenceRefusal != "" || len(st.Queue) != 0 {
		t.Errorf("after the upload: refusal %q, queue %v", st.LicenceRefusal, queuedIDs(st))
	}
	if ls := f.status().Licence; ls.UploadSuspended || ls.Cause != "" {
		t.Errorf("licence status after the upload: %+v", ls)
	}
}

// A licence token names one Device of one Player: enrolling as another
// Device forgets the token and the refusal of the Service, keeps the last
// time of the Service seen, and the next synchronisation receives a token
// for the new Device. Enrolling again as the same Device keeps them.
func TestAdoptClearsLicenceToken(t *testing.T) {
	d := licensed(t)
	st := d.state()
	last := st.LastServiceTime
	if st.LicenceToken == "" || last == "" {
		t.Fatalf("test setup: no token")
	}
	st.LicenceRefusal = protocol.CodeLicenceRefunded
	if err := state.Save(d.stateDir, st); err != nil {
		t.Fatal(err)
	}
	d.enroll(d.svc)
	if st := d.state(); st.LicenceToken == "" || st.LicenceRefusal != protocol.CodeLicenceRefunded {
		t.Errorf("enrolling again as the same Device: token %v, refusal %q", st.LicenceToken != "", st.LicenceRefusal)
	}
	d.enrollToken(d.svc, servicetest.Token2)
	st = d.state()
	if st.LicenceToken != "" || st.LicenceRefusal != "" || st.LastServiceTime != last || st.DeviceID != servicetest.DeviceID2 {
		t.Errorf("as another Device: token %v, refusal %q, last time %q, device %s", st.LicenceToken != "", st.LicenceRefusal, st.LastServiceTime, st.DeviceID)
	}
	d.sync()
	if c := d.claims(); c.DeviceID != servicetest.DeviceID2 {
		t.Errorf("token of %s, want %s", c.DeviceID, servicetest.DeviceID2)
	}
}

// totalCalls counts every request the fake Service received.
func totalCalls(svc *servicetest.Service) int {
	n := 0
	for _, c := range svc.AllCalls() {
		n += c
	}
	return n
}

// quietUntilPoll ticks every retryEvery for 14 minutes after a
// synchronisation: no tick may call the Service.
func quietUntilPoll(t *testing.T, f *fixture, svc *servicetest.Service) {
	t.Helper()
	calls := totalCalls(svc)
	for i := 0; i < 28; i++ {
		f.clock.advance(30 * time.Second)
		f.tick()
		if n := totalCalls(svc); n != calls {
			t.Fatalf("tick %d (%v after the sync) called the Service: %v", i+1, time.Duration(i+1)*30*time.Second, svc.AllCalls())
		}
	}
}

// Follow-up review of 7.2: while the token held suspends the upload, the
// loop does not try the queue every retryEvery (no GET /v1/changes, no GET
// /v1/licence, no archive): it waits for the PollEvery synchronisation,
// which renews the token and tries the queue again once it allows the
// upload.
func TestSuspendedTickWaitsForPoll(t *testing.T) {
	d := licensed(t)
	d.svc.SetLicenceKey(nil)
	d.wall.set(d.svc.Now().Add(31 * 24 * time.Hour))
	v := d.play("eden", synthtest.TitleA, "progress while the token is expired")
	if it := d.sync()["eden/"+synthtest.TitleA]; it.State != daemon.StateLocalChanges || it.Cause != protocol.CodeLicenceExpired {
		t.Fatalf("test setup: %+v", it)
	}
	quietUntilPoll(t, d.fixture, d.svc)
	if d.svc.Calls(http.MethodPut, "/v1/blobs/"+v) != 0 {
		t.Fatalf("an archive was sent while suspended")
	}

	// PollEvery after the sync: the changes feed is read and the token
	// asked again (the Service still cannot sign: suspended still).
	calls, licences := totalCalls(d.svc), d.svc.LicenceCalls()
	d.clock.advance(time.Minute)
	d.tick()
	if totalCalls(d.svc) <= calls+1 || d.svc.LicenceCalls() != licences+1 {
		t.Errorf("no poll after PollEvery: %v", d.svc.AllCalls())
	}
	if d.svc.Calls(http.MethodPut, "/v1/blobs/"+v) != 0 {
		t.Errorf("an archive was sent while suspended")
	}
	quietUntilPoll(t, d.fixture, d.svc)

	// The Service signs again, 31 days later, for an active licence (the
	// trial is over by then): the next poll renews the token and sends the
	// queue.
	d.svc.SetLicence(protocol.LicenceActive, true, "")
	d.svc.SetLicenceKey(d.priv)
	d.svc.Advance(31 * 24 * time.Hour)
	d.clock.advance(time.Minute)
	d.tick()
	if head, _ := d.svc.Head(keyA()); head != v {
		t.Errorf("Head %s after the poll, want %s", head, v)
	}
	if st := d.state(); len(st.Queue) != 0 {
		t.Errorf("queue %v after the poll", queuedIDs(st))
	}
}

// Follow-up review of 7.2: a Daemon that does not check the licence and met
// the refusal of the Service waits for the PollEvery synchronisation too,
// instead of a refused archive every retryEvery; the poll tries the queue
// again and sends it once the licence is back.
func TestServiceRefusalTickWaitsForPoll(t *testing.T) {
	f, svc := synced(t)
	svc.SetLicence(protocol.LicenceRefunded, true, protocol.CodeLicenceRefunded)
	v := f.play("eden", synthtest.TitleA, "progress after the refund")
	if it := f.sync()["eden/"+synthtest.TitleA]; it.State != daemon.StateLocalChanges || it.Cause != protocol.CodeLicenceRefunded {
		t.Fatalf("test setup: %+v", it)
	}
	if n := svc.Calls(http.MethodPut, "/v1/blobs/"+v); n != 1 {
		t.Fatalf("test setup: %d archives tried", n)
	}
	quietUntilPoll(t, f, svc)
	f.clock.advance(time.Minute)
	f.tick()
	if n := svc.Calls(http.MethodPut, "/v1/blobs/"+v); n != 2 {
		t.Errorf("%d archives tried after PollEvery, want 2", n)
	}
	if st := f.state(); st.LicenceRefusal != protocol.CodeLicenceRefunded || !slices.Contains(queuedIDs(st), v) {
		t.Errorf("after the poll: refusal %q, queue %v", st.LicenceRefusal, queuedIDs(st))
	}

	svc.SetLicence(protocol.LicenceActive, true, "")
	quietUntilPoll(t, f, svc)
	f.clock.advance(time.Minute)
	f.tick()
	if head, _ := svc.Head(keyA()); head != v {
		t.Errorf("Head %s once the licence is back, want %s", head, v)
	}
	if st := f.state(); st.LicenceRefusal != "" || len(st.Queue) != 0 {
		t.Errorf("once the licence is back: refusal %q, queue %v", st.LicenceRefusal, queuedIDs(st))
	}
}

// Follow-up review of 7.2, INV-15: a Version the Backup already keeps (sent
// earlier, then another one restored) does not stay stuck in the queue
// when the Service refuses its archive for the licence: the commit is
// tried and the Service validates it. A new Version behind it stays
// queued, local_changes with the licence cause.
func TestKeptVersionCommittedDespiteRefusedArchive(t *testing.T) {
	f, svc := synced(t)
	h0, _ := svc.Head(keyA())
	v1 := f.play("eden", synthtest.TitleA, "progress kept by the Backup")
	if it := f.sync()["eden/"+synthtest.TitleA]; !sent(it) || it.VersionID != v1 {
		t.Fatalf("test setup: %+v", it)
	}
	if res := f.restore("eden", synthtest.TitleA, h0); res.Head != h0 {
		t.Fatalf("test setup: restore %+v", res)
	}
	svc.SetLicence(protocol.LicenceRefunded, true, protocol.CodeLicenceRefunded)

	// The player plays back to the very content of v1 (same Version id).
	if again := f.play("eden", synthtest.TitleA, "progress kept by the Backup"); again != v1 {
		t.Fatalf("test setup: the same content gives %s, want %s", again, v1)
	}
	commits := svc.Commits()
	if it := f.sync()["eden/"+synthtest.TitleA]; !sent(it) || it.VersionID != v1 {
		t.Errorf("kept Version with a refused archive: %+v", it)
	}
	if head, _ := svc.Head(keyA()); head != v1 {
		t.Errorf("Head %s, want the kept %s", head, v1)
	}
	if n := svc.Calls(http.MethodPut, "/v1/blobs/"+v1); n != 2 {
		t.Errorf("%d archives of %s, want 2 (the first accepted, the second refused)", n, v1)
	}
	if svc.Commits() != commits+1 {
		t.Errorf("%d commits, want 1", svc.Commits()-commits)
	}
	if st := f.state(); slices.Contains(queuedIDs(st), v1) {
		t.Errorf("the kept Version stays queued: %v", queuedIDs(st))
	}

	// A new Version: its archive and its commit are refused, it waits.
	v2 := f.play("eden", synthtest.TitleA, "new progress after the refund")
	before := snapshot(t, f.dir("eden", synthtest.TitleA))
	if it := f.sync()["eden/"+synthtest.TitleA]; it.State != daemon.StateLocalChanges || it.Cause != protocol.CodeLicenceRefunded || it.VersionID != v2 {
		t.Errorf("new Version with a refused archive: %+v", it)
	}
	sameTree(t, before, snapshot(t, f.dir("eden", synthtest.TitleA)))
	if st := f.state(); !slices.Contains(queuedIDs(st), v2) || st.LicenceRefusal != protocol.CodeLicenceRefunded {
		t.Errorf("queue %v, refusal %q", queuedIDs(st), st.LicenceRefusal)
	}
	if head, _ := svc.Head(keyA()); head != v1 {
		t.Errorf("Head %s, want %s", head, v1)
	}
}

// Follow-up review of 7.2: the Service accepts the archive, then refuses
// the commit for the licence (403, the licence changed between the two
// calls): the entry stays queued, the Save is local_changes with the
// licence cause, nothing fails; the next synchronisation sends it once the
// licence allows it.
func TestLicenceRefusalAtCommitAfterAcceptedPut(t *testing.T) {
	f, svc := synced(t)
	v := f.play("eden", synthtest.TitleA, "progress refused at the commit")
	before := snapshot(t, f.dir("eden", synthtest.TitleA))
	svc.FailNextCommit(http.StatusForbidden, protocol.CodeLicenceDeviceLimit)
	puts := svc.Puts()
	it := f.sync()["eden/"+synthtest.TitleA]
	if it.State != daemon.StateLocalChanges || it.Cause != protocol.CodeLicenceDeviceLimit || it.VersionID != v {
		t.Errorf("refused at the commit: %+v", it)
	}
	if svc.Puts() != puts+1 {
		t.Errorf("%d archives accepted, want 1", svc.Puts()-puts)
	}
	sameTree(t, before, snapshot(t, f.dir("eden", synthtest.TitleA)))
	st := f.state()
	if !slices.Contains(queuedIDs(st), v) || st.LicenceRefusal != protocol.CodeLicenceDeviceLimit {
		t.Errorf("queue %v, refusal %q", queuedIDs(st), st.LicenceRefusal)
	}
	if ls := f.status().Licence; !ls.UploadSuspended || ls.Cause != protocol.CodeLicenceDeviceLimit {
		t.Errorf("licence status: %+v", ls)
	}
	if it := f.sync()["eden/"+synthtest.TitleA]; !sent(it) || it.VersionID != v {
		t.Errorf("next sync: %+v", it)
	}
	if st := f.state(); st.LicenceRefusal != "" || len(st.Queue) != 0 {
		t.Errorf("after the upload: refusal %q, queue %v", st.LicenceRefusal, queuedIDs(st))
	}
}

// Follow-up review of 7.2: while the licence suspends the upload, a choice
// refused because a Version of this device waits in the queue names the
// licence cause and the export, not syncsave sync, which cannot send it.
func TestSuspendedResolveNamesLicenceAndExport(t *testing.T) {
	_, b, svc, vA, _, id := twoDeviceConflict(t)
	b.later("")
	svc.SetLicence(protocol.LicenceRefunded, true, protocol.CodeLicenceRefunded)
	vB2 := b.play("eden", synthtest.TitleA, "the VM plays on, the conflict postponed")
	if it := b.sync()["eden/"+synthtest.TitleA]; it.Written || !slices.Contains(queuedIDs(b.state()), vB2) {
		t.Fatalf("test setup: %+v, queue %v", it, queuedIDs(b.state()))
	}
	if b.state().LicenceRefusal != protocol.CodeLicenceRefunded {
		t.Fatalf("test setup: refusal %q", b.state().LicenceRefusal)
	}
	before := snapshot(t, b.dir("eden", synthtest.TitleA))
	_, err := b.ops.Resolve(context.Background(), vA)
	var oe *daemon.OpError
	if !errors.As(err, &oe) || oe.Code != daemon.CodeUnsentVersion || !strings.Contains(oe.Message, protocol.CodeLicenceRefunded) ||
		!strings.Contains(oe.Message, "syncsave export") || strings.Contains(oe.Message, "run syncsave sync") {
		t.Errorf("resolve with a queued Version while refused: %v", err)
	}
	sameTree(t, before, snapshot(t, b.dir("eden", synthtest.TitleA)))
	if svc.Resolved(id) {
		t.Errorf("conflict %s resolved", id)
	}
	// Restore meets the open Conflict: it names the licence and the export
	// too.
	_, err = b.ops.Restore(context.Background(), "eden", synthtest.TitleA, vA)
	oe = nil
	if !errors.As(err, &oe) || oe.Code != daemon.CodeConflictOpen || !strings.Contains(oe.Message, protocol.CodeLicenceRefunded) ||
		!strings.Contains(oe.Message, "syncsave export") {
		t.Errorf("restore while a Version waits and the upload is refused: %v", err)
	}
}

// E05-REQ-68, INV-16: the days of trial left are counted on the latest time
// of the Service seen. A trial started 10 days ago on the clock of the
// Service leaves 4 days, whether the system clock is a year ahead or in
// 1970; outside a trial the field is null.
func TestE05REQ68TrialDaysByServiceClock(t *testing.T) {
	d := licensed(t)
	d.svc.Advance(10 * 24 * time.Hour)
	d.wall.set(d.svc.Now())
	d.sync()
	for _, wall := range []time.Time{d.svc.Now().AddDate(1, 0, 0), time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)} {
		d.wall.set(wall)
		ls := d.status().Licence
		if ls.LicenceState != protocol.LicenceTrial || ls.TrialDaysLeft == nil || *ls.TrialDaysLeft != 4 {
			t.Errorf("system time %s: licence %+v, days %v", wall, ls, ls.TrialDaysLeft)
		}
	}

	// Half a day later on the clock of the Service: rounded up, still 4.
	d.svc.Advance(12 * time.Hour)
	d.wall.set(d.svc.Now())
	d.sync()
	if ls := d.status().Licence; ls.TrialDaysLeft == nil || *ls.TrialDaysLeft != 4 {
		t.Errorf("half a day later: %v", ls.TrialDaysLeft)
	}

	d.svc.SetLicence(protocol.LicenceActive, true, "")
	d.sync()
	if ls := d.status().Licence; ls.TrialDaysLeft != nil {
		t.Errorf("active licence: days %d, want null", *ls.TrialDaysLeft)
	}
}

// INV-16: the end of the hosted option and the date the saves are kept
// until come from the latest time of the Service seen: an option that ended
// a day before the Service time has ended even with a system clock in 1970,
// and one that ends tomorrow has not, even with a system clock a year
// ahead.
func TestHostingEndedByServiceClock(t *testing.T) {
	d := licensed(t)
	hold := func(hostingUntil time.Time) {
		t.Helper()
		c := d.claims()
		until := licence.FormatTime(hostingUntil)
		c.Rights.HostingUntil = &until
		token, _, err := licence.Sign(c, d.priv)
		if err != nil {
			t.Fatal(err)
		}
		st := d.state()
		st.LicenceToken = token
		if err := state.Save(d.stateDir, st); err != nil {
			t.Fatal(err)
		}
	}
	ended := d.svc.Now().Add(-24 * time.Hour)
	hold(ended)
	d.wall.set(time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC))
	ls := d.status().Licence
	want := licence.FormatTime(ended.Add(90 * 24 * time.Hour))
	if !ls.HostingEnded || ls.HostingKeptUntil == nil || *ls.HostingKeptUntil != want {
		t.Errorf("ended option, system time in 1970: %+v, kept until %v, want %s", ls, ls.HostingKeptUntil, want)
	}

	hold(d.svc.Now().Add(24 * time.Hour))
	d.wall.set(d.svc.Now().AddDate(1, 0, 0))
	if ls := d.status().Licence; ls.HostingEnded || ls.HostingKeptUntil != nil {
		t.Errorf("running option, system time a year ahead: %+v", ls)
	}
}

// E06-REQ-66, INV-16: during the trial, the status counts the days left
// until upload_until from the time of the Service, rounded up (8 days and
// 3 hours give 9), whatever the system clock says (1970 here); an active
// licence has no trial days.
func TestTrialDaysLeftFromServiceTime(t *testing.T) {
	d := licensed(t)
	c := d.claims()
	if c.LicenceState != protocol.LicenceTrial || c.Rights.UploadUntil == nil {
		t.Fatalf("first token: %+v", c)
	}
	until, err := licence.ParseTime(*c.Rights.UploadUntil)
	if err != nil {
		t.Fatal(err)
	}
	d.svc.Advance(until.Add(-(8*24 + 3) * time.Hour).Sub(d.svc.Now()))
	d.sync()
	d.wall.set(time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC))
	d.reopen()
	ls := d.status().Licence
	if ls.TrialDaysLeft == nil || *ls.TrialDaysLeft != 9 || ls.Cause != "" {
		t.Errorf("licence status during the trial: %+v, want 9 trial days left", ls)
	}

	d.svc.SetLicence(protocol.LicenceActive, true, "")
	d.sync()
	if ls := d.status().Licence; ls.TrialDaysLeft != nil {
		t.Errorf("an active licence has %d trial days left", *ls.TrialDaysLeft)
	}

	// A trial token without upload_until (no seat) counts no day.
	d.svc.SetLicence(protocol.LicenceTrial, false, "")
	d.sync()
	if c := d.claims(); c.LicenceState != protocol.LicenceTrial || c.Rights.UploadUntil != nil {
		t.Fatalf("token without upload_until: %+v", c)
	}
	if ls := d.status().Licence; ls.TrialDaysLeft != nil {
		t.Errorf("a trial token without upload_until has %d trial days left", *ls.TrialDaysLeft)
	}
}
