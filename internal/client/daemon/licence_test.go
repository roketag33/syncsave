package daemon_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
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

// Must not change: a Daemon that holds no trusted licence key (the
// binaries until E04 embed none) synchronises as before this story and
// never asks for a licence token, even from a Service that signs them.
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
	if st := f.state(); st.LicenceToken != "" || st.LastServiceTime != "" || st.LicenceRefusal != "" {
		t.Errorf("licence state written: %q %q %q", st.LicenceToken, st.LastServiceTime, st.LicenceRefusal)
	}
	if ls := f.status().Licence; ls.Checked || ls.UploadSuspended || ls.Cause != "" || ls.ExpiresAt != nil {
		t.Errorf("licence status %+v", ls)
	}

	// The default configuration trusts the embedded keys: none today.
	if keys, err := licence.EmbeddedKeys(); err != nil || keys.Len() != 0 {
		t.Skipf("the binaries embed licence keys now (%v): the default checks the licence", err)
	}
	g := newFixture(t)
	synthtest.EdenAndLichii(t, g.appdata)
	g.enroll(svc)
	g.scan()
	g.sync()
	if n := svc.LicenceCalls(); n != 0 {
		t.Errorf("%d calls to GET /v1/licence with the default keys", n)
	}
	if g.status().Licence.Checked {
		t.Errorf("the default configuration checks the licence")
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
