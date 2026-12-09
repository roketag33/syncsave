package daemon_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/catalogtest"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/catalogsign"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// catalogFixture is an enrolled fixture with Eden, Lichii and a save of
// sample-fork, an emulator the embedded catalogue does not know, a fake
// Service and a trusted key made in memory. Logs are captured.
type catalogFixture struct {
	*fixture
	svc  *servicetest.Service
	pub  ed25519.PublicKey
	priv ed25519.PrivateKey
	logs *bytes.Buffer
}

func newCatalogFixture(t *testing.T) *catalogFixture {
	t.Helper()
	f := newFixture(t)
	synthtest.EdenAndLichii(t, f.appdata)
	synthtest.SwitchSave(t, f.appdata, catalogtest.SampleFork, synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "fork progress"})
	svc := servicetest.New(t)
	f.enroll(svc)
	pub, priv := catalogtest.NewKey(t)
	logs := &bytes.Buffer{}
	f.trustedKeys = catalogsign.NewKeySet(pub)
	f.logger = slog.New(slog.NewJSONHandler(logs, nil))
	f.reopen()
	return &catalogFixture{fixture: f, svc: svc, pub: pub, priv: priv, logs: logs}
}

// sign returns a catalogue of version signed by the trusted key.
func (f *catalogFixture) sign(version int, edits ...func(map[string]any)) []byte {
	f.t.Helper()
	return catalogtest.Sign(f.t, catalogtest.Catalog(f.t, version, edits...), f.priv)
}

// serve makes the fake Service serve a signed catalogue and returns it.
func (f *catalogFixture) serve(version int, edits ...func(map[string]any)) []byte {
	f.t.Helper()
	env := f.sign(version, edits...)
	f.svc.SetCatalog(env, version)
	return env
}

func (f *catalogFixture) calls() int { return f.svc.Calls(http.MethodGet, "/v1/catalog") }

func (f *fixture) catalogTick() {
	f.t.Helper()
	if err := f.ops.CatalogTick(context.Background()); err != nil {
		f.t.Fatal(err)
	}
}

// check asks the Service now, whatever the rhythm.
func (f *fixture) check() daemon.CatalogResult {
	f.t.Helper()
	res, err := f.ops.CheckCatalog(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	return res
}

func (f *fixture) catalog() daemon.CatalogResult {
	f.t.Helper()
	res, err := f.ops.Catalog(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	return res
}

// lastCheck returns the outcome of the last check.
func (f *fixture) lastCheck() state.CatalogCheck {
	f.t.Helper()
	c := f.catalog().LastCheck
	if c == nil {
		f.t.Fatal("no last_check")
	}
	return *c
}

func (f *fixture) wantCheck(outcome, code string, version int) {
	f.t.Helper()
	got := f.lastCheck()
	if want := (state.CatalogCheck{Outcome: outcome, Code: code, CatalogVersion: version}); got != want {
		f.t.Errorf("last_check = %+v, want %+v", got, want)
	}
}

// wantInUse checks the version and the origin of the catalogue in use.
func (f *fixture) wantInUse(version int, origin string) {
	f.t.Helper()
	res := f.catalog()
	if res.Version != version || res.Origin != origin || res.EmbeddedVersion != 1 {
		f.t.Errorf("catalogue in use %d (%s), embedded %d; want %d (%s)", res.Version, res.Origin, res.EmbeddedVersion, version, origin)
	}
}

func emulatorIDs(res daemon.ScanResult) []string {
	var ids []string
	for _, e := range res.Emulators {
		ids = append(ids, e.Adapter)
	}
	return ids
}

func (f *fixture) storedCatalog() ([]byte, bool) {
	raw, err := os.ReadFile(filepath.Join(f.stateDir, daemon.CatalogFile))
	if err != nil {
		return nil, false
	}
	return raw, true
}

// noPathInLogs checks that the logs name no folder of the test.
func (f *catalogFixture) noPathInLogs() {
	f.t.Helper()
	logs := f.logs.String()
	for _, p := range []string{f.appdata, f.stateDir} {
		escaped, _ := json.Marshal(p)
		if strings.Contains(logs, p) || strings.Contains(logs, strings.Trim(string(escaped), `"`)) {
			f.t.Errorf("the logs name a path:\n%s", logs)
		}
	}
}

// E03-REQ-07, INV-16: one request at start, none before 24 h on the
// monotonic clock, a second one at 24 h.
func TestCatalogFetchedAtStartThenEvery24Hours(t *testing.T) {
	f := newCatalogFixture(t)
	f.catalogTick()
	if n := f.calls(); n != 1 {
		t.Fatalf("%d requests at start, want 1", n)
	}
	f.wantCheck(state.CatalogNonePublished, "", 0)
	f.catalogTick()
	f.clock.advance(23*time.Hour + 59*time.Minute)
	f.catalogTick()
	if n := f.calls(); n != 1 {
		t.Fatalf("%d requests before 24 h, want 1", n)
	}
	f.clock.advance(time.Minute)
	f.catalogTick()
	if n := f.calls(); n != 2 {
		t.Fatalf("%d requests at 24 h, want 2", n)
	}
	// A restarted Daemon asks again at once (a new process, a new clock).
	f.reopen()
	f.catalogTick()
	if n := f.calls(); n != 3 {
		t.Errorf("%d requests after a restart, want 3", n)
	}
}

// E03-REQ-07, INV-16: the rhythm of the catalogue follows the clock
// injected as Config.CatalogClock, not the clock of the other delays: 48 h
// on Config.Clock ask nothing, 24 h on the catalogue clock ask again.
func TestCatalogRhythmUsesTheCatalogClock(t *testing.T) {
	f := newCatalogFixture(t)
	f.catalogClock = &fakeClock{}
	f.reopen()
	f.catalogTick()
	if n := f.calls(); n != 1 {
		t.Fatalf("%d requests at start, want 1", n)
	}
	f.clock.advance(48 * time.Hour)
	f.catalogTick()
	if n := f.calls(); n != 1 {
		t.Fatalf("%d requests after 48 h on Config.Clock, want 1", n)
	}
	f.catalogClock.advance(24 * time.Hour)
	f.catalogTick()
	if n := f.calls(); n != 2 {
		t.Errorf("%d requests after 24 h on the catalogue clock, want 2", n)
	}
}

// E03-REQ-07, INV-16: a wall clock set back a year changes nothing to the
// rhythm, since catalog.go reads no wall clock: neither time.Now nor
// time.Since, only Config.CatalogClock.
func TestCatalogReadsNoWallClock(t *testing.T) {
	src, err := os.ReadFile("catalog.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"time.Now", "time.Since"} {
		if bytes.Contains(src, []byte(word)) {
			t.Errorf("catalog.go contains %s: the rhythm of the catalogue reads Config.CatalogClock only", word)
		}
	}
	// The time package under another name, or a call to time.Until.
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "catalog.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	name := ""
	for _, imp := range file.Imports {
		if imp.Path.Value == `"time"` {
			name = "time"
			if imp.Name != nil {
				name = imp.Name.Name
			}
		}
	}
	if name == "." {
		t.Fatal("catalog.go imports time with a dot")
	}
	ast.Inspect(file, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); ok && name != "" && id.Name == name {
			switch sel.Sel.Name {
			case "Now", "Since", "Until":
				t.Errorf("%s: catalog.go calls time.%s", fset.Position(sel.Pos()), sel.Sel.Name)
			}
		}
		return true
	})
}

// A check of the catalogue does not hold the lock of the operations while
// it waits for the Service: a prepare of the launcher and the status run
// during a slow request, then the answer is applied.
func TestSlowCatalogueDoesNotDelayOperations(t *testing.T) {
	f := newCatalogFixture(t)
	f.sync()
	f.serve(2, catalogtest.AddSampleFork)
	arrived, release := f.svc.HoldNextCatalog()
	defer release()
	done := make(chan error, 1)
	go func() {
		_, err := f.ops.CheckCatalog(context.Background())
		done <- err
	}()
	<-arrived
	// The request waits on the Service.
	if !daemon.Unlocked(f.ops) {
		release()
		<-done
		t.Fatal("the operations stay locked while the catalogue is requested")
	}
	f.prepare("eden")
	if res := f.status(); res.Catalog.Version != 1 {
		t.Errorf("catalogue in use during the request: %d, want 1", res.Catalog.Version)
	}
	release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	f.wantCheck(state.CatalogAccepted, "", 2)
	f.wantInUse(2, daemon.OriginReceived)
	f.binding(catalogtest.SampleFork, synthtest.TitleA)
}

// E03-REQ-07: a Service that does not answer is asked again 1 h later on
// the monotonic clock, then every 24 h once it answers.
func TestCatalogRetriedAfterAFailure(t *testing.T) {
	f := newCatalogFixture(t)
	// The requests are counted only while the Service answers: the HTTP
	// client may retry a request on a connection closed without an answer.
	f.svc.Down()
	f.catalogTick()
	f.wantCheck(state.CatalogUnreachable, daemon.CodeServiceUnreachable, 0)
	f.svc.Up()
	base := f.calls()
	f.clock.advance(59 * time.Minute)
	f.catalogTick()
	if n := f.calls() - base; n != 0 {
		t.Fatalf("%d requests before 1 h, want 0", n)
	}
	f.svc.FailNextCatalog(http.StatusInternalServerError, "internal_error")
	f.clock.advance(time.Minute)
	f.catalogTick()
	if n := f.calls() - base; n != 1 {
		t.Fatalf("%d requests 1 h after the Service was unreachable, want 1", n)
	}
	f.wantCheck(state.CatalogServiceError, "internal_error", 0)
	f.clock.advance(59 * time.Minute)
	f.catalogTick()
	if n := f.calls() - base; n != 1 {
		t.Fatalf("%d requests before 1 h after a Service error, want 1", n)
	}
	f.clock.advance(time.Minute)
	f.catalogTick()
	if n := f.calls() - base; n != 2 {
		t.Fatalf("%d requests 1 h after a Service error, want 2", n)
	}
	f.wantCheck(state.CatalogNonePublished, "", 0)
	// Back to the 24 h rhythm.
	f.clock.advance(time.Hour)
	f.catalogTick()
	f.clock.advance(22 * time.Hour)
	f.catalogTick()
	if n := f.calls() - base; n != 2 {
		t.Fatalf("%d requests within 24 h of a success, want 2", n)
	}
	f.clock.advance(time.Hour)
	f.catalogTick()
	if n := f.calls() - base; n != 3 {
		t.Errorf("%d requests 24 h after a success, want 3", n)
	}
	f.wantInUse(1, daemon.OriginEmbedded)
}

// E03-REQ-07: no request before enrolment.
func TestCatalogNotFetchedBeforeEnrolment(t *testing.T) {
	f := newFixture(t)
	svc := servicetest.New(t)
	f.catalogTick()
	f.clock.advance(48 * time.Hour)
	f.catalogTick()
	if res := f.check(); res.LastCheck != nil || res.Version != 1 || res.Origin != daemon.OriginEmbedded {
		t.Errorf("catalogue before enrolment = %+v", res)
	}
	if n := svc.Calls(http.MethodGet, "/v1/catalog"); n != 0 {
		t.Fatalf("%d requests before enrolment, want 0", n)
	}
	f.enroll(svc)
	f.catalogTick()
	if n := svc.Calls(http.MethodGet, "/v1/catalog"); n != 1 {
		t.Errorf("%d requests after enrolment, want 1", n)
	}
}

// E03-REQ-08, E03-REQ-09: an envelope whose signature is wrong is refused
// before its content is read; the current catalogue stays; the refusal is
// logged with its code, without a path.
func TestBadSignatureKeepsTheCatalogue(t *testing.T) {
	f := newCatalogFixture(t)
	f.svc.SetCatalog(catalogtest.Tamper(f.sign(2, catalogtest.AddSampleFork)), 2)
	f.catalogTick()
	// No version: nothing is read before the signature is verified.
	f.wantCheck(state.CatalogRefused, catalogsign.CodeInvalidSignature, 0)
	f.wantInUse(1, daemon.OriginEmbedded)
	if _, ok := f.storedCatalog(); ok {
		t.Error("a refused catalogue was kept")
	}
	if ids := emulatorIDs(f.scan()); !slices.Equal(ids, []string{"eden", "lichii"}) {
		t.Errorf("emulators %v", ids)
	}
	if !strings.Contains(f.logs.String(), "received catalogue refused") || !strings.Contains(f.logs.String(), catalogsign.CodeInvalidSignature) {
		t.Errorf("refusal not logged with its code:\n%s", f.logs.String())
	}
	f.noPathInLogs()
}

// E03-REQ-10: a catalogue that needs a newer Daemon is refused.
func TestCatalogNeedingANewerDaemonIsRefused(t *testing.T) {
	f := newCatalogFixture(t)
	f.daemonVersion = "0.1.0"
	f.reopen()
	f.serve(2, catalogtest.AddSampleFork, func(m map[string]any) { m["min_daemon_version"] = "99.0.0" })
	f.catalogTick()
	f.wantCheck(state.CatalogRefused, catalogsign.CodeDaemonTooOld, 2)
	f.wantInUse(1, daemon.OriginEmbedded)
	// A development build reads a catalogue that needs its release.
	f.daemonVersion = "0.1.0-dev"
	f.reopen()
	f.serve(2, catalogtest.AddSampleFork)
	f.check()
	f.wantCheck(state.CatalogAccepted, "", 2)
}

// E03-REQ-11: a catalogue of an unknown format is refused.
func TestUnknownCatalogFormatIsRefused(t *testing.T) {
	f := newCatalogFixture(t)
	f.serve(2, catalogtest.AddSampleFork, func(m map[string]any) { m["format_version"] = 1 })
	f.catalogTick()
	f.wantCheck(state.CatalogRefused, catalogsign.CodeUnsupportedFormat, 2)
	f.wantInUse(1, daemon.OriginEmbedded)
}

// E03-REQ-12: a catalogue of the version in use or older, served again or
// replayed after a newer publication, is ignored and nothing is written.
func TestOlderOrEqualCatalogIsIgnored(t *testing.T) {
	f := newCatalogFixture(t)
	v2 := f.serve(2, catalogtest.AddSampleFork)
	f.check()
	v3 := f.serve(3, catalogtest.AddSampleFork)
	f.check()
	f.wantCheck(state.CatalogAccepted, "", 3)
	stored, _ := f.storedCatalog()
	if !bytes.Equal(stored, v3) {
		t.Fatal("v3 is not the stored catalogue")
	}
	cases := []struct {
		name    string
		env     []byte
		etag    int
		version int
	}{
		{"same version, not modified", v3, 3, 0},
		{"same version, served in full", v3, 9, 3},
		{"replay of an older catalogue", v2, 2, 2},
	}
	for _, c := range cases {
		f.svc.SetCatalog(c.env, c.etag)
		f.check()
		if got := f.lastCheck(); got.Outcome != state.CatalogIgnored || got.Code != daemon.CodeCatalogNotNewer || got.CatalogVersion != c.version {
			t.Errorf("%s: last_check %+v", c.name, got)
		}
		f.wantInUse(3, daemon.OriginReceived)
		if now, _ := f.storedCatalog(); !bytes.Equal(now, v3) {
			t.Errorf("%s: the stored catalogue changed", c.name)
		}
	}
	// The embedded catalogue of version 1 itself, well signed.
	f.svc.SetCatalog(f.sign(1), 1)
	f.check()
	f.wantCheck(state.CatalogIgnored, daemon.CodeCatalogNotNewer, 1)
}

// E03-REQ-13, E03-REQ-17: a Daemon already open finds sample-fork with the
// catalogue that adds its Adapter, without a restart nor a new binary;
// new_emulators names it, not Eden found before.
func TestAcceptedCatalogFindsANewEmulator(t *testing.T) {
	f := newCatalogFixture(t)
	if ids := emulatorIDs(f.scan()); !slices.Equal(ids, []string{"eden", "lichii"}) {
		t.Fatalf("emulators with the embedded catalogue: %v", ids)
	}
	env := f.serve(2, catalogtest.AddSampleFork)
	f.catalogTick()
	f.wantCheck(state.CatalogAccepted, "", 2)
	f.wantInUse(2, daemon.OriginReceived)
	res := f.catalog()
	want := []daemon.NewEmulator{{Adapter: catalogtest.SampleFork, DisplayName: catalogtest.SampleForkName, CatalogVersion: 2}}
	if !reflect.DeepEqual(res.NewEmulators, want) {
		t.Errorf("new_emulators = %+v, want %+v", res.NewEmulators, want)
	}
	if stored, ok := f.storedCatalog(); !ok || !bytes.Equal(stored, env) {
		t.Error("the accepted envelope is not kept as received")
	}
	// Detected and bound in the same process, without a question.
	st := f.state()
	if st.Detections[catalogtest.SampleFork] != "auto" || st.DetectionCatalogs[catalogtest.SampleFork] != 2 {
		t.Errorf("detection of sample-fork: %q, catalogue %d", st.Detections[catalogtest.SampleFork], st.DetectionCatalogs[catalogtest.SampleFork])
	}
	f.binding(catalogtest.SampleFork, synthtest.TitleA)
	if ids := emulatorIDs(f.scan()); !slices.Equal(ids, []string{"eden", "lichii", catalogtest.SampleFork}) {
		t.Errorf("emulators with the received catalogue: %v", ids)
	}
	if status := f.status(); !reflect.DeepEqual(status.Catalog, res) {
		t.Errorf("status catalogue %+v, want %+v", status.Catalog, res)
	}
	logs := f.logs.String()
	if !strings.Contains(logs, "new emulator supported by the received catalogue") || !strings.Contains(logs, `"adapter":"sample-fork"`) {
		t.Errorf("the new emulator is not logged:\n%s", logs)
	}
	f.noPathInLogs()

	// The next accepted catalogue replaces the list: nothing new in v3.
	f.serve(3, catalogtest.AddSampleFork)
	f.check()
	if res := f.catalog(); res.Version != 3 || len(res.NewEmulators) != 0 {
		t.Errorf("after v3: %+v", res)
	}
}

// E03-REQ-14: a reopened Daemon uses the stored catalogue without network.
func TestStoredCatalogIsUsedOffline(t *testing.T) {
	f := newCatalogFixture(t)
	f.serve(2, catalogtest.AddSampleFork)
	f.catalogTick()
	f.svc.Down()
	f.reopen()
	f.wantInUse(2, daemon.OriginReceived)
	if ids := emulatorIDs(f.scan()); !slices.Equal(ids, []string{"eden", "lichii", catalogtest.SampleFork}) {
		t.Errorf("emulators offline: %v", ids)
	}
	if res := f.catalog(); len(res.NewEmulators) != 1 || res.NewEmulators[0].Adapter != catalogtest.SampleFork {
		t.Errorf("new_emulators after a restart: %+v", res.NewEmulators)
	}
	f.catalogTick()
	f.wantCheck(state.CatalogUnreachable, daemon.CodeServiceUnreachable, 0)
	f.wantInUse(2, daemon.OriginReceived)
}

// E03-REQ-15: a stored catalogue altered on disk is discarded at the next
// start (logged), and the embedded one is used; so is one not newer than
// the embedded one.
func TestTamperedStoredCatalogFallsBackToEmbedded(t *testing.T) {
	f := newCatalogFixture(t)
	env := f.serve(2, catalogtest.AddSampleFork)
	f.catalogTick()
	path := filepath.Join(f.stateDir, daemon.CatalogFile)
	if err := os.WriteFile(path, catalogtest.Tamper(env), 0o600); err != nil {
		t.Fatal(err)
	}
	f.logs.Reset()
	f.reopen()
	f.wantInUse(1, daemon.OriginEmbedded)
	if logs := f.logs.String(); !strings.Contains(logs, "stored catalogue discarded") || !strings.Contains(logs, catalogsign.CodeInvalidSignature) {
		t.Errorf("discarded catalogue not logged:\n%s", logs)
	}
	f.noPathInLogs()
	if ids := emulatorIDs(f.scan()); !slices.Equal(ids, []string{"eden", "lichii"}) {
		t.Errorf("emulators with the embedded catalogue: %v", ids)
	}
	if res := f.catalog(); len(res.NewEmulators) != 0 {
		t.Errorf("new_emulators of a discarded catalogue: %+v", res.NewEmulators)
	}

	// Signed by a key no longer trusted (a revoked key).
	if err := os.WriteFile(path, env, 0o600); err != nil {
		t.Fatal(err)
	}
	other, _ := catalogtest.NewKey(t)
	f.trustedKeys = catalogsign.NewKeySet(other)
	f.reopen()
	f.wantInUse(1, daemon.OriginEmbedded)
	f.trustedKeys = catalogsign.NewKeySet(f.pub)
	f.reopen()
	f.wantInUse(2, daemon.OriginReceived)

	// A stored catalogue not newer than the embedded one.
	if err := os.WriteFile(path, f.sign(1), 0o600); err != nil {
		t.Fatal(err)
	}
	f.reopen()
	f.wantInUse(1, daemon.OriginEmbedded)
}

// E03-REQ-18, OKR-6: every detected emulator carries its method and the
// version of the catalogue in use.
func TestDetectionRecordsTheCatalogVersion(t *testing.T) {
	f := newCatalogFixture(t)
	f.scan()
	st := f.state()
	for _, id := range []string{"eden", "lichii"} {
		if st.Detections[id] != "auto" || st.DetectionCatalogs[id] != 1 {
			t.Errorf("%s: method %q, catalogue %d", id, st.Detections[id], st.DetectionCatalogs[id])
		}
	}
	if _, err := f.ops.Link(context.Background(), "lichii", filepath.Join(f.appdata, "lichii")); err != nil {
		t.Fatal(err)
	}
	if st := f.state(); st.Detections["lichii"] != "manual" || st.DetectionCatalogs["lichii"] != 1 {
		t.Errorf("lichii linked by hand: %q, catalogue %d", st.Detections["lichii"], st.DetectionCatalogs["lichii"])
	}
	f.serve(2, catalogtest.AddSampleFork)
	f.catalogTick()
	st = f.state()
	want := map[string]string{"eden": "auto", "lichii": "manual", catalogtest.SampleFork: "auto"}
	for id, method := range want {
		if st.Detections[id] != method || st.DetectionCatalogs[id] != 2 {
			t.Errorf("%s after v2: method %q, catalogue %d", id, st.Detections[id], st.DetectionCatalogs[id])
		}
	}
}

// AD-09: without a trusted key, or with the keys embedded in the binary
// (none today), a catalogue signed by a test key is refused.
func TestNoProductionKeyRefusesRemoteCatalogues(t *testing.T) {
	f := newCatalogFixture(t)
	f.trustedKeys = catalogsign.NewKeySet()
	f.reopen()
	f.serve(2, catalogtest.AddSampleFork)
	f.catalogTick()
	f.wantCheck(state.CatalogRefused, catalogsign.CodeNoTrustedKey, 0)
	f.wantInUse(1, daemon.OriginEmbedded)

	f.trustedKeys = nil
	f.reopen()
	f.catalogTick()
	embedded, err := catalogsign.EmbeddedKeys()
	if err != nil {
		t.Fatal(err)
	}
	want := catalogsign.CodeUntrustedKey
	if embedded.Len() == 0 {
		want = catalogsign.CodeNoTrustedKey
	}
	f.wantCheck(state.CatalogRefused, want, 0)
	f.wantInUse(1, daemon.OriginEmbedded)
	if _, ok := f.storedCatalog(); ok {
		t.Error("a refused catalogue was kept")
	}
}

// AD-09: a catalogue that changes the key fields of an Adapter in use is
// refused and the Bindings stay as they were.
func TestCatalogChangingKeysIsRefused(t *testing.T) {
	f := newCatalogFixture(t)
	f.scan()
	before := f.state().Bindings
	changes := map[string]func(map[string]any){
		"system":        catalogtest.Edit("eden", func(a map[string]any) { a["system"] = "switch2" }),
		"format_family": catalogtest.Edit("eden", func(a map[string]any) { a["format_family"] = "switch-save-other" }),
		"slot":          catalogtest.Edit("lichii", func(a map[string]any) { a["slot"] = "device" }),
		"family group": func(m map[string]any) {
			m["compatible_format_families"] = []any{[]any{"switch-save-new", "switch-save-fs"}}
		},
		// E02-REQ-32: the order of the catalogue gives the reference family
		// of a game; the profile pattern chooses the profile.
		"order": func(m map[string]any) {
			as := m["adapters"].([]any)
			as[0], as[1] = as[1], as[0]
		},
		"new adapter first": func(m map[string]any) {
			as := m["adapters"].([]any)
			m["adapters"] = append([]any{as[len(as)-1]}, as[:len(as)-1]...)
		},
		"profile_pattern": catalogtest.Edit("lichii", func(a map[string]any) { a["profile_pattern"] = "^[0-9A-Fa-f]{16,32}$" }),
	}
	for name, change := range changes {
		f.serve(2, catalogtest.AddSampleFork, change)
		f.check()
		if got := f.lastCheck(); got.Outcome != state.CatalogRefused || got.Code != daemon.CodeCatalogChangesKeys || got.CatalogVersion != 2 {
			t.Errorf("%s: last_check %+v", name, got)
		}
		f.wantInUse(1, daemon.OriginEmbedded)
		if after := f.state().Bindings; !reflect.DeepEqual(after, before) {
			t.Errorf("%s: the Bindings changed:\n%+v\nwant\n%+v", name, after, before)
		}
	}
	// A family added at the end of a group keeps the names of the Saves; the
	// groups of the RetroArch cores (story 3.5) stay.
	f.serve(2, catalogtest.AddSampleFork, func(m map[string]any) {
		groups, _ := m["compatible_format_families"].([]any)
		m["compatible_format_families"] = append(groups, []any{"switch-save-fs", "switch-save-new"})
	})
	f.check()
	f.wantCheck(state.CatalogAccepted, "", 2)
}

// INV-2: a well signed catalogue whose Adapter reaches nand/system or a
// keys folder is refused by the Daemon.
func TestDeniedTargetIsRefusedByTheDaemon(t *testing.T) {
	f := newCatalogFixture(t)
	for name, edit := range map[string]func(map[string]any){
		"layout under nand/system": catalogtest.Edit("eden", func(a map[string]any) { a["save_layout"] = "nand/system/save/{profile}/{title_id}" }),
		"root ending with keys":    catalogtest.Edit("eden", func(a map[string]any) { a["roots"] = map[string]any{"windows": []any{"{APPDATA}/eden/keys"}} }),
		"pattern of keys":          catalogtest.Edit("eden", func(a map[string]any) { a["save_patterns"] = []any{"**", "prod.keys"} }),
		// The root and the layout reach nand/system together.
		"root ending with nand, layout starting with system": catalogtest.Edit("eden", func(a map[string]any) {
			a["roots"] = map[string]any{"windows": []any{"{APPDATA}/eden/nand"}}
			a["save_layout"] = "system/save/0000000000000000/{profile}/{title_id}"
		}),
		// A profile pattern that accepts "system" under nand.
		"profile named system under nand": catalogtest.Edit("eden", func(a map[string]any) {
			a["save_layout"] = "nand/{profile}/save/{title_id}"
			a["profile_pattern"] = "^(system|[0-9A-Fa-f]{32})$"
		}),
	} {
		f.serve(2, catalogtest.AddSampleFork, edit)
		f.check()
		f.wantCheck(state.CatalogRefused, catalogsign.CodeInvalidCatalog, 2)
		f.wantInUse(1, daemon.OriginEmbedded)
		if _, ok := f.storedCatalog(); ok {
			t.Errorf("%s: a refused catalogue was kept", name)
		}
	}
}

// AD-09: accepting or refusing a catalogue leaves the Bindings, their bases
// and the save folders intact.
func TestBindingsSurviveACatalogue(t *testing.T) {
	f := newCatalogFixture(t)
	f.sync()
	before := map[string]*string{}
	for _, b := range f.state().Bindings {
		if b.BaseVersionID == nil {
			t.Fatalf("%s/%s has no base after a sync", b.Adapter, b.TitleID)
		}
		before[b.Adapter+"/"+b.ProfileID+"/"+b.TitleID] = b.BaseVersionID
	}
	if len(before) != 4 {
		t.Fatalf("%d Bindings after a sync, want 4", len(before))
	}
	tree := snapshot(t, f.appdata)
	intact := func(step string) {
		t.Helper()
		got := map[string]*string{}
		for _, b := range f.state().Bindings {
			got[b.Adapter+"/"+b.ProfileID+"/"+b.TitleID] = b.BaseVersionID
		}
		for k, base := range before {
			if got[k] == nil || *got[k] != *base {
				t.Errorf("%s: Binding %s lost its base", step, k)
			}
		}
		if !reflect.DeepEqual(snapshot(t, f.appdata), tree) {
			t.Errorf("%s: a save folder changed", step)
		}
	}
	f.serve(2, catalogtest.AddSampleFork)
	f.catalogTick()
	f.wantCheck(state.CatalogAccepted, "", 2)
	intact("accepted")
	f.svc.SetCatalog(catalogtest.Tamper(f.sign(3, catalogtest.AddSampleFork)), 3)
	f.check()
	f.wantCheck(state.CatalogRefused, catalogsign.CodeInvalidSignature, 0)
	intact("refused")
	f.serve(3, catalogtest.AddSampleFork, catalogtest.Edit("eden", func(a map[string]any) { a["slot"] = "device" }))
	f.check()
	f.wantCheck(state.CatalogRefused, daemon.CodeCatalogChangesKeys, 3)
	intact("keys changed")
	f.wantInUse(2, daemon.OriginReceived)
}
