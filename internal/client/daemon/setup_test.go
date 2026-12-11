package daemon_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/synthtest"
)

const telemetryPath = "/v1/telemetry"

// setupFixture is a Device without an account whose Daemon knows the
// address of svc by default, with a boot clock the test moves (story 4.5).
func setupFixture(t *testing.T, svc *servicetest.Service, boot *fakeBoot) *fixture {
	t.Helper()
	f := newFixture(t)
	f.defaultServer = svc.URL
	f.bootTime, f.bootID = boot.time, boot.bootID
	f.reopen()
	return f
}

func (f *fixture) setup() daemon.SetupState {
	f.t.Helper()
	st, err := f.ops.Setup(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	return st
}

// E04-REQ-54, E04-REQ-56, E04-REQ-61, E04-REQ-64, E04-REQ-74, OKR-5,
// INV-16: a new Device records the first launch, creates its account on the
// Service by default without any input, chooses the Service as storage,
// and its first synchronisation 4 minutes later on the monotonic clock is
// measured as 240 000 ms. Without the agreement, nothing goes to the relay.
func TestSetupMeasuresTheFirstSync(t *testing.T) {
	svc := servicetest.New(t)
	svc.AcceptTelemetry()
	boot := &fakeBoot{since: 10 * time.Second, id: "boot-1"}
	f := setupFixture(t, svc, boot)
	ctx := context.Background()

	st := f.setup()
	if st.Enrolled || st.SetupPending || st.ReportsConsent || st.StorageNeeded || st.FirstSyncDone || st.FirstLaunchRecorded {
		t.Fatalf("new device: %+v", st)
	}
	if !slices.Equal(st.StorageKinds, []string{daemon.StorageService}) {
		t.Errorf("storages offered %v, want the Service only", st.StorageKinds)
	}
	st, err := f.ops.RecordFirstLaunch(ctx)
	if err != nil || !st.FirstLaunchRecorded {
		t.Fatalf("first launch: %+v, %v", st, err)
	}

	// account.start sends no address: the Daemon takes its own.
	acc, err := f.ops.CreateAccount(ctx, daemon.AccountRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if acc.ServerURL != svc.URL {
		t.Errorf("account on %q, want the Service by default %q", acc.ServerURL, svc.URL)
	}
	st = f.setup()
	if !st.Enrolled || !st.SetupPending || st.StorageChosen || !st.StorageNeeded {
		t.Fatalf("after the account: %+v", st)
	}

	// A kind the Daemon does not offer is refused, nothing kept.
	if _, err := f.ops.ChooseStorage(ctx, "webdav"); codeOf(err) != daemon.CodeStorageNotOffered {
		t.Errorf("webdav: %v, want storage_not_offered", err)
	}
	if f.state().StorageChosen {
		t.Error("a storage not offered was kept")
	}
	st, err = f.ops.ChooseStorage(ctx, daemon.StorageService)
	if err != nil || !st.StorageChosen || st.StorageNeeded {
		t.Fatalf("service: %+v, %v", st, err)
	}

	boot.since += 4 * time.Minute
	f.sync()
	st = f.setup()
	if st.FirstSyncDurationMS == nil || *st.FirstSyncDurationMS != 240000 || st.FirstSyncInterrupted || !st.FirstSyncDone {
		t.Fatalf("after the first sync: %+v", st)
	}
	if got := f.state().FirstSyncDurationMS; got == nil || *got != 240000 {
		t.Errorf("state.json holds %v, want 240000", got)
	}
	// INV-19: no agreement, no request to the relay.
	if n := svc.Calls("POST", telemetryPath); n != 0 {
		t.Errorf("%d requests to the relay without the agreement", n)
	}

	// The end of the setup is kept; the Device goes to its games.
	st, err = f.ops.FinishSetup(ctx)
	if err != nil || st.SetupPending {
		t.Errorf("done: %+v, %v", st, err)
	}
	if f.state().SetupPending {
		t.Error("the end of the setup was not kept")
	}
}

// E05-REQ-61, OKR-5, INV-16, INV-19: the Decky plugin records its first
// opening on a Deck without an account (POST /v1/setup/launch), the player
// starts on the Deck (POST /v1/account, device_type steam_deck, no input),
// and the first synchronisation 90 seconds later on the monotonic clock is
// measured as 90 000 ms. Without the agreement, nothing goes to the relay.
func TestE05REQ61FirstSyncNinetySecondsAfterThePlugin(t *testing.T) {
	svc := servicetest.New(t)
	svc.AcceptTelemetry()
	boot := &fakeBoot{since: 2 * time.Minute, id: "boot-deck"}
	f := setupFixture(t, svc, boot)
	ctx := context.Background()

	st, err := f.ops.RecordFirstLaunch(ctx)
	if err != nil || !st.FirstLaunchRecorded {
		t.Fatalf("first opening of the plugin: %+v, %v", st, err)
	}
	// A second opening of the plugin changes nothing.
	boot.since += 30 * time.Second
	if _, err := f.ops.RecordFirstLaunch(ctx); err != nil {
		t.Fatal(err)
	}
	boot.since -= 30 * time.Second

	acc, err := f.ops.CreateAccount(ctx, daemon.AccountRequest{DeviceType: "steam_deck"})
	if err != nil {
		t.Fatal(err)
	}
	if acc.DeviceType != "steam_deck" {
		t.Errorf("device type %q, want steam_deck", acc.DeviceType)
	}

	boot.since += 90 * time.Second
	f.sync()
	st = f.setup()
	if st.FirstSyncDurationMS == nil || *st.FirstSyncDurationMS != 90000 || st.FirstSyncInterrupted || !st.FirstSyncDone {
		t.Fatalf("after the first sync: %+v, want 90 000 ms", st)
	}
	if got := f.state().FirstSyncDurationMS; got == nil || *got != 90000 {
		t.Errorf("state.json holds %v, want 90000", got)
	}
	if n := svc.Calls("POST", telemetryPath); n != 0 {
		t.Errorf("%d requests to the relay without the agreement", n)
	}
}

// E04-REQ-75: a restart of the device between the first launch and the
// first synchronisation marks the measure interrupted, never completed.
func TestSetupMeasureInterruptedByARestart(t *testing.T) {
	svc := servicetest.New(t)
	boot := &fakeBoot{since: 10 * time.Minute, id: "boot-1"}
	f := setupFixture(t, svc, boot)
	ctx := context.Background()
	if _, err := f.ops.RecordFirstLaunch(ctx); err != nil {
		t.Fatal(err)
	}
	boot.since, boot.id = 30*time.Second, "boot-2"
	f.reopen()
	if _, err := f.ops.CreateAccount(ctx, daemon.AccountRequest{}); err != nil {
		t.Fatal(err)
	}
	f.sync()
	st := f.setup()
	if st.FirstSyncDurationMS != nil || !st.FirstSyncInterrupted || !st.FirstSyncDone {
		t.Errorf("after a restart: %+v, want interrupted", st)
	}
}

// compileEvents compiles contracts/telemetry/events.schema.json.
func compileEvents(t *testing.T) *jsonschema.Schema {
	t.Helper()
	raw, err := os.ReadFile(filepath.FromSlash("../../../contracts/telemetry/events.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("events.schema.json", doc); err != nil {
		t.Fatal(err)
	}
	sch, err := c.Compile("events.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	return sch
}

func validEvent(t *testing.T, sch *jsonschema.Schema, body []byte) error {
	t.Helper()
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return sch.Validate(inst)
}

// E04-REQ-76, INV-19, AD-21: with the agreement, the measure goes once to
// the relay, without the device token, as an event of the contract; it is
// never sent again, by this process nor by the next one.
func TestFirstSyncReportedOnceWithTheAgreement(t *testing.T) {
	svc := servicetest.New(t)
	svc.AcceptTelemetry()
	boot := &fakeBoot{since: time.Second, id: "boot-1"}
	f := setupFixture(t, svc, boot)
	ctx := context.Background()
	if _, err := f.ops.RecordFirstLaunch(ctx); err != nil {
		t.Fatal(err)
	}
	st, err := f.ops.SetReportsConsent(ctx, true)
	if err != nil || !st.ReportsConsent || !f.state().ReportsConsent {
		t.Fatalf("consent: %+v, %v", st, err)
	}
	if _, err := f.ops.CreateAccount(ctx, daemon.AccountRequest{}); err != nil {
		t.Fatal(err)
	}
	boot.since += 4 * time.Minute
	f.sync()

	events := svc.TelemetryEvents()
	if len(events) != 1 {
		t.Fatalf("%d events, want 1", len(events))
	}
	if events[0].Authorization {
		t.Error("the event carried an Authorization header")
	}
	// Neither the version nor the system of the device goes with it.
	if events[0].Client != service.TelemetryClientHeader {
		t.Errorf("SyncSave-Client %q, want %q", events[0].Client, service.TelemetryClientHeader)
	}
	var got map[string]any
	if err := json.Unmarshal(events[0].Body, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"schema": 1.0, "event": "first_sync", "outcome": "measured", "duration_ms": 240000.0, "client": "daemon"}
	if len(got) != len(want) {
		t.Errorf("event %s, want exactly %v", events[0].Body, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("event %s: %s = %v, want %v", events[0].Body, k, got[k], v)
		}
	}
	sch := compileEvents(t)
	if err := validEvent(t, sch, events[0].Body); err != nil {
		t.Errorf("the event of the Daemon does not match the contract: %v", err)
	}
	// The schema is not a rubber stamp: a path or a date is refused.
	for _, bad := range []string{
		`{"schema":1,"event":"first_sync","outcome":"measured","client":"daemon"}`,
		`{"schema":1,"event":"first_sync","outcome":"measured","duration_ms":1,"client":"daemon","path":"C:/Users"}`,
		`{"schema":1,"event":"first_sync","outcome":"interrupted","duration_ms":1,"client":"daemon"}`,
		`{"schema":1,"event":"first_sync","outcome":"measured","duration_ms":1.5,"client":"daemon"}`,
	} {
		if validEvent(t, sch, []byte(bad)) == nil {
			t.Errorf("the contract accepts %s", bad)
		}
	}
	if !f.setup().FirstSyncReported || !f.state().FirstSyncReported {
		t.Error("the event was not marked sent")
	}

	f.sync()
	f.reopen()
	f.sync()
	if n := svc.Calls("POST", telemetryPath); n != 1 {
		t.Errorf("%d requests to the relay, want 1", n)
	}
}

// E04-REQ-76: a relay that does not exist yet (404, before story 2.4)
// keeps the measure unsent, without a failure; this process does not try
// again, the next one does.
func TestFirstSyncReportKeptWhenTheRelayRefuses(t *testing.T) {
	svc := servicetest.New(t)
	boot := &fakeBoot{since: time.Second, id: "boot-1"}
	f := setupFixture(t, svc, boot)
	ctx := context.Background()
	if _, err := f.ops.RecordFirstLaunch(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := f.ops.SetReportsConsent(ctx, true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.ops.CreateAccount(ctx, daemon.AccountRequest{}); err != nil {
		t.Fatal(err)
	}
	boot.since += time.Minute
	for _, it := range f.sync() {
		if it.State == daemon.StateFailed {
			t.Errorf("a refused report failed a save: %+v", it)
		}
	}
	if n := svc.Calls("POST", telemetryPath); n != 1 {
		t.Fatalf("%d requests to the relay, want 1", n)
	}
	st := f.setup()
	if st.FirstSyncReported || st.FirstSyncDurationMS == nil || *st.FirstSyncDurationMS != 60000 {
		t.Errorf("after a 404: %+v, want the measure kept, not sent", st)
	}
	f.sync()
	if n := svc.Calls("POST", telemetryPath); n != 1 {
		t.Errorf("the same process tried again: %d requests", n)
	}
	status, err := f.ops.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if status.UpdateFailure != nil {
		t.Errorf("a refused report shows as a failure: %+v", status.UpdateFailure)
	}

	svc.AcceptTelemetry()
	f.reopen()
	f.sync()
	if n := svc.Calls("POST", telemetryPath); n != 2 {
		t.Errorf("%d requests to the relay, want 2 (one per process)", n)
	}
	if !f.setup().FirstSyncReported || len(svc.TelemetryEvents()) != 1 {
		t.Error("the next process did not report the first synchronisation")
	}
}

// INV-19, E04-REQ-62: without the agreement, or once it is withdrawn, no
// request goes to the relay, whatever the measure.
func TestNoReportWithoutTheAgreement(t *testing.T) {
	svc := servicetest.New(t)
	svc.AcceptTelemetry()
	boot := &fakeBoot{since: time.Second, id: "boot-1"}
	f := setupFixture(t, svc, boot)
	ctx := context.Background()
	if _, err := f.ops.RecordFirstLaunch(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := f.ops.SetReportsConsent(ctx, true); err != nil {
		t.Fatal(err)
	}
	if st, err := f.ops.SetReportsConsent(ctx, false); err != nil || st.ReportsConsent {
		t.Fatalf("withdrawal: %+v, %v", st, err)
	}
	if _, err := f.ops.CreateAccount(ctx, daemon.AccountRequest{}); err != nil {
		t.Fatal(err)
	}
	boot.since += time.Minute
	f.sync()
	f.reopen()
	f.sync()
	if n := svc.Calls("POST", telemetryPath); n != 0 {
		t.Errorf("%d requests to the relay without the agreement", n)
	}
	if f.setup().FirstSyncDurationMS == nil {
		t.Error("the measure is kept even without the agreement")
	}
}

// E04-REQ-88, INV-19: the player agreed, the relay refused the first
// report (the measure stays unsent), then the player unticks the reports:
// neither a new synchronisation nor a new process sends anything, even
// once the relay accepts the reports.
func TestE04REQ88WithdrawnAgreementStopsTheReport(t *testing.T) {
	svc := servicetest.New(t)
	boot := &fakeBoot{since: time.Second, id: "boot-1"}
	f := setupFixture(t, svc, boot)
	ctx := context.Background()
	if _, err := f.ops.RecordFirstLaunch(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := f.ops.SetReportsConsent(ctx, true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.ops.CreateAccount(ctx, daemon.AccountRequest{}); err != nil {
		t.Fatal(err)
	}
	boot.since += time.Minute
	f.sync()
	if n := svc.Calls("POST", telemetryPath); n != 1 {
		t.Fatalf("%d requests to the relay, want 1", n)
	}
	if st := f.setup(); st.FirstSyncReported || st.FirstSyncDurationMS == nil {
		t.Fatalf("after a refused report: %+v, want the measure kept", st)
	}

	if st, err := f.ops.SetReportsConsent(ctx, false); err != nil || st.ReportsConsent {
		t.Fatalf("withdrawal: %+v, %v", st, err)
	}
	svc.AcceptTelemetry()
	f.sync()
	f.reopen()
	f.sync()
	f.reopen()
	f.sync()
	if n := svc.Calls("POST", telemetryPath); n != 1 {
		t.Errorf("%d requests to the relay after the withdrawal, want still 1", n)
	}
	if len(svc.TelemetryEvents()) != 0 {
		t.Errorf("events reached the relay after the withdrawal: %v", svc.TelemetryEvents())
	}
	if f.setup().ReportsConsent {
		t.Error("the withdrawal did not last across a restart")
	}
}

// E04-REQ-66: a Device linked by a code takes the storage of the account
// over: the setup goes on without the choice of the storage.
func TestJoinedDeviceSkipsTheStorage(t *testing.T) {
	svc := servicetest.New(t)
	ctx := context.Background()
	a := newFixture(t)
	a.enroll(svc)
	b := setupFixture(t, svc, &fakeBoot{since: time.Second, id: "boot-1"})

	st, err := b.ops.StartJoin(ctx, daemon.AccountRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if st.ServerURL != svc.URL {
		t.Errorf("join towards %q, want the Service by default", st.ServerURL)
	}
	if _, err := a.ops.Pair(ctx, st.PairingCode); err != nil {
		t.Fatal(err)
	}
	if st, err := b.ops.JoinStatus(ctx); err != nil || st.State != daemon.JoinLinked {
		t.Fatalf("join: %+v, %v", st, err)
	}
	setup := b.setup()
	if !setup.Enrolled || !setup.SetupPending || !setup.StorageChosen || setup.StorageNeeded {
		t.Errorf("joined device: %+v, want the storage taken over", setup)
	}
	// The founder enrolled by syncsave enroll goes straight to its games.
	if s := a.setup(); s.SetupPending {
		t.Errorf("enrolled device: %+v", s)
	}
}

// INV-19, follow-up review of story 4.5: a first synchronisation that
// reaches the Service in a prepare (before a game) is measured but not
// reported: the report waits for a run after the game, then goes once.
func TestNoReportBeforeAGame(t *testing.T) {
	svc := servicetest.New(t)
	svc.AcceptTelemetry()
	boot := &fakeBoot{since: time.Second, id: "boot-1"}
	f := setupFixture(t, svc, boot)
	synthtest.EdenAndLichii(t, f.appdata)
	ctx := context.Background()
	if _, err := f.ops.RecordFirstLaunch(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := f.ops.SetReportsConsent(ctx, true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.ops.CreateAccount(ctx, daemon.AccountRequest{}); err != nil {
		t.Fatal(err)
	}
	f.scan()
	boot.since += 2 * time.Minute
	f.prepare("eden")
	st := f.setup()
	if st.FirstSyncDurationMS == nil || *st.FirstSyncDurationMS != 120000 {
		t.Fatalf("after the prepare: %+v, want the measure of 120000 ms", st)
	}
	if n := svc.Calls("POST", telemetryPath); n != 0 || st.FirstSyncReported {
		t.Fatalf("%d requests to the relay during a prepare (reported %v)", n, st.FirstSyncReported)
	}
	f.sync()
	if n := svc.Calls("POST", telemetryPath); n != 1 || !f.setup().FirstSyncReported {
		t.Errorf("%d requests to the relay after the game, want 1", n)
	}
}

// Follow-up review of story 4.5: an address by default that is not https
// (outside the loopback) is refused before any call, for a new account as
// for a join; nothing is kept.
func TestDefaultServerURLMustBeHTTPS(t *testing.T) {
	f := newFixture(t)
	f.defaultServer = "http://sync.example.test"
	f.reopen()
	ctx := context.Background()
	if _, err := f.ops.CreateAccount(ctx, daemon.AccountRequest{}); codeOf(err) != daemon.CodeInvalidServerURL {
		t.Errorf("account on plain http: %v, want invalid_server_url", err)
	}
	if _, err := f.ops.StartJoin(ctx, daemon.AccountRequest{}); codeOf(err) != daemon.CodeInvalidServerURL {
		t.Errorf("join on plain http: %v, want invalid_server_url", err)
	}
	if st := f.setup(); st.Enrolled || st.SetupPending {
		t.Errorf("after a refused address: %+v", st)
	}
}

// INV-3, INV-4, INV-17: a Device joined by a code during the setup whose
// save differs from the one of the account keeps both: its first
// synchronisation writes nothing over its save and opens a Conflict with
// the two Versions, for the player to decide.
func TestSetupJoinKeepsBothVersions(t *testing.T) {
	a, svc := synced(t)
	head, _ := svc.Head(keyA())
	ctx := context.Background()
	b := setupFixture(t, svc, &fakeBoot{since: time.Second, id: "boot-1"})
	b.profile = synthtest.ProfileB
	synthtest.SwitchSave(t, b.appdata, "eden", synthtest.ProfileB, synthtest.TitleA, map[string]string{"save.bin": "progress never sent from this device"})
	mine := b.idOf("eden", synthtest.TitleA)

	join, err := b.ops.StartJoin(ctx, daemon.AccountRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.ops.Pair(ctx, join.PairingCode); err != nil {
		t.Fatal(err)
	}
	if st, err := b.ops.JoinStatus(ctx); err != nil || st.State != daemon.JoinLinked {
		t.Fatalf("join: %+v, %v", st, err)
	}
	b.scan()
	before := snapshot(t, b.appdata)
	it := b.sync()["eden/"+synthtest.TitleA]
	if it.State != daemon.StateConflict || it.Written {
		t.Errorf("first sync of the joined device: %+v, want a Conflict, nothing written", it)
	}
	sameTree(t, before, snapshot(t, b.appdata))
	if got := b.idOf("eden", synthtest.TitleA); got != mine {
		t.Errorf("the save of the joined device is now %s, want %s kept", got, mine)
	}
	cs := svc.Conflicts(keyA())
	if len(cs) != 1 || cs[0].Head != head || cs[0].Incoming != mine {
		t.Errorf("Service conflicts %+v, want the Head %s and the Version %s", cs, head, mine)
	}
	if h, _ := svc.Head(keyA()); h != head {
		t.Errorf("the Head of the account moved to %s", h)
	}
	if !b.setup().FirstSyncDone {
		t.Error("the first synchronisation that reached the Service is not recorded")
	}
}

// E04-REQ-67: a failed test of the storage keeps nothing and answers the
// error as it is; the setup stays on the choice of the storage. Without an
// account, neither the storage nor the end of the setup can be chosen.
func TestChooseStorageFailureKeepsNothing(t *testing.T) {
	svc := servicetest.New(t)
	f := setupFixture(t, svc, &fakeBoot{since: time.Second, id: "boot-1"})
	ctx := context.Background()
	if _, err := f.ops.ChooseStorage(ctx, daemon.StorageService); codeOf(err) != daemon.CodeNotEnrolled {
		t.Errorf("without an account: %v, want not_enrolled", err)
	}
	if _, err := f.ops.FinishSetup(ctx); codeOf(err) != daemon.CodeNotEnrolled {
		t.Errorf("done without an account: %v, want not_enrolled", err)
	}
	if _, err := f.ops.CreateAccount(ctx, daemon.AccountRequest{}); err != nil {
		t.Fatal(err)
	}
	svc.Down()
	if _, err := f.ops.ChooseStorage(ctx, daemon.StorageService); codeOf(err) != daemon.CodeServiceUnreachable {
		t.Errorf("Service down: %v, want service_unreachable", err)
	}
	if st := f.setup(); st.StorageChosen || !st.StorageNeeded {
		t.Errorf("after a failed test: %+v", st)
	}
	svc.Up()
	if st, err := f.ops.ChooseStorage(ctx, daemon.StorageService); err != nil || !st.StorageChosen {
		t.Errorf("Service back: %+v, %v", st, err)
	}
}
