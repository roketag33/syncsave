package daemon_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// lastDevice returns the Device the fake Service created last.
func lastDevice(t *testing.T, svc *servicetest.Service) servicetest.Device {
	t.Helper()
	devs := svc.Devices()
	if len(devs) == 0 {
		t.Fatal("the fake Service knows no Device")
	}
	return devs[len(devs)-1]
}

// hostname returns a Config.Hostname that answers name.
func hostname(name string) func() (string, error) {
	return func() (string, error) { return name, nil }
}

// E07-REQ-01 to E07-REQ-03, INV-20: an account is created without any
// question; the device token is kept in state.json as by enroll, the trial
// dates come from the Service clock, the default name is the host name.
func TestCreateAccountStoresToken(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	f.hostname = hostname("Living-room PC\x07")
	f.reopen()

	res, err := f.ops.CreateAccount(context.Background(), daemon.AccountRequest{ServerURL: svc.URL + "/"})
	if err != nil {
		t.Fatal(err)
	}
	dev := lastDevice(t, svc)
	if res.DeviceID != dev.ID || res.PlayerID != dev.PlayerID || res.PlayerID == servicetest.PlayerID {
		t.Errorf("result %+v, want the new Device %+v of a new Player", res, dev)
	}
	if res.DeviceName != "Living-room PC" || res.DeviceType != protocol.DeviceTypePC || dev.Name != "Living-room PC" {
		t.Errorf("name %q type %q, want the cleaned host name and pc", res.DeviceName, res.DeviceType)
	}
	if res.ServerURL != svc.URL {
		t.Errorf("server URL %q, want %q", res.ServerURL, svc.URL)
	}
	if want := svc.Now(); !res.TrialStartedAt.Equal(want) || !res.TrialEndsAt.Equal(want.AddDate(0, 0, 14)) {
		t.Errorf("trial %v to %v, want 14 days from %v", res.TrialStartedAt, res.TrialEndsAt, want)
	}
	st := f.state()
	if st.DeviceToken != dev.Token || st.DeviceID != dev.ID || st.PlayerID != dev.PlayerID || st.ServerURL != svc.URL {
		t.Errorf("state %s %s %s, want the new Device", st.ServerURL, st.DeviceID, st.PlayerID)
	}
	if st.PairingDurationMS != nil {
		t.Errorf("a created account has no pairing duration: %d", *st.PairingDurationMS)
	}
	// The token works: the Device lists the Devices of its account.
	list, err := f.ops.Devices(context.Background())
	if err != nil || len(list.Devices) != 1 || !list.Devices[0].Current || list.Devices[0].DeviceID != dev.ID {
		t.Errorf("devices after the creation: %+v, %v", list, err)
	}

	// Refusals made here, before any call: name, type, address.
	g := newFixture(t)
	before := svc.Calls("POST", "/v1/accounts")
	for _, c := range []struct {
		req  daemon.AccountRequest
		code string
	}{
		{daemon.AccountRequest{ServerURL: svc.URL, DeviceType: "web"}, daemon.CodeInvalidRequest},
		{daemon.AccountRequest{ServerURL: svc.URL, DeviceType: "console"}, daemon.CodeInvalidRequest},
		{daemon.AccountRequest{ServerURL: svc.URL, DeviceName: strings.Repeat("é", 65)}, daemon.CodeInvalidRequest},
		{daemon.AccountRequest{ServerURL: svc.URL, DeviceName: "PC\x00"}, daemon.CodeInvalidRequest},
		{daemon.AccountRequest{ServerURL: "ftp://example.com"}, daemon.CodeInvalidServerURL},
		{daemon.AccountRequest{ServerURL: "http://example.com"}, daemon.CodeInvalidServerURL},
		{daemon.AccountRequest{}, daemon.CodeInvalidServerURL},
	} {
		if _, err := g.ops.CreateAccount(context.Background(), c.req); codeOf(err) != c.code {
			t.Errorf("%+v: %v, want %s", c.req, err, c.code)
		}
	}
	if got := svc.Calls("POST", "/v1/accounts"); got != before {
		t.Errorf("refused requests reached the Service: %d calls", got-before)
	}
	if g.state().Enrolled() {
		t.Error("a refused creation linked the device")
	}
}

// The default name: control and format characters dropped, 64 runes at
// most, "SyncSave device" when the host name is empty, unreadable or shows
// nothing; the type given is kept.
func TestDefaultDeviceName(t *testing.T) {
	svc := servicetest.New(t)
	long := strings.Repeat("ü", 80)
	cases := []struct {
		host func() (string, error)
		want string
	}{
		{hostname("deck"), "deck"},
		{hostname("  deck\n"), "deck"},
		{hostname("Mac-of-Somebody.local"), "Mac-of-Somebody"},
		{hostname(".local"), daemon.DefaultDeviceName},
		{hostname(""), daemon.DefaultDeviceName},
		{hostname("\x01\x02"), daemon.DefaultDeviceName},
		{hostname("de" + string(rune(0x200B)) + "ck" + string(rune(0x202E))), "deck"},
		{hostname(string([]rune{0x200B, 0x3164, 0x2028})), daemon.DefaultDeviceName},
		{func() (string, error) { return "", errors.New("no host name") }, daemon.DefaultDeviceName},
		{hostname(long), strings.Repeat("ü", 64)},
	}
	f := newFixture(t)
	for _, c := range cases {
		f.hostname = c.host
		f.reopen()
		st, err := f.ops.StartJoin(context.Background(), daemon.AccountRequest{ServerURL: svc.URL, DeviceType: protocol.DeviceTypeSteamDeck})
		if err != nil {
			t.Fatal(err)
		}
		if st.DeviceName != c.want || utf8.RuneCountInString(st.DeviceName) > protocol.MaxDeviceNameRunes {
			t.Errorf("default name %q, want %q", st.DeviceName, c.want)
		}
		if _, err := f.ops.CancelJoin(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	// A name given wins over the host name.
	st, err := f.ops.StartJoin(context.Background(), daemon.AccountRequest{ServerURL: svc.URL, DeviceName: " Salon "})
	if err != nil || st.DeviceName != "Salon" {
		t.Errorf("given name: %+v, %v", st, err)
	}
}

// A Device whose token the Service still accepts neither creates nor joins
// an account; a Service out of reach cannot tell, so nothing is done.
func TestCreateAccountRefusedWhenLinked(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	f.enroll(svc)
	ctx := context.Background()
	req := daemon.AccountRequest{ServerURL: svc.URL}
	if _, err := f.ops.CreateAccount(ctx, req); codeOf(err) != daemon.CodeAlreadyLinked {
		t.Errorf("create while linked: %v", err)
	}
	if _, err := f.ops.StartJoin(ctx, req); codeOf(err) != daemon.CodeAlreadyLinked {
		t.Errorf("join while linked: %v", err)
	}
	if n := svc.Calls("POST", "/v1/accounts") + svc.Calls("POST", "/v1/pairings"); n != 0 {
		t.Errorf("%d account or pairing calls while linked", n)
	}
	svc.Down()
	if _, err := f.ops.CreateAccount(ctx, req); codeOf(err) != daemon.CodeServiceUnreachable {
		t.Errorf("create with the Service down: %v", err)
	}
	if _, err := f.ops.StartJoin(ctx, req); codeOf(err) != daemon.CodeServiceUnreachable {
		t.Errorf("join with the Service down: %v", err)
	}
	svc.Up()
	if st := f.state(); st.DeviceToken != servicetest.Token || st.PlayerID != servicetest.PlayerID {
		t.Error("a refused creation changed the link of the device")
	}
}

// E07-REQ-17: a removed Device (its token refused) may create a new
// account; the Saves of the former Player are forgotten as by enroll.
func TestCreateAccountAfterRemovalIsAllowed(t *testing.T) {
	svc := servicetest.New(t)
	ctx := context.Background()
	a := newFixture(t)
	a.enroll(svc)
	b := newFixture(t)
	synthtest.EdenAndLichii(t, b.appdata)
	b.enrollToken(svc, servicetest.Token2)
	b.scan()
	b.sync()
	based := 0
	for _, bd := range b.state().Bindings {
		if bd.BaseVersionID != nil {
			based++
		}
	}
	if based == 0 {
		t.Fatal("the first sync left no base")
	}

	removed, err := a.ops.RemoveDevice(ctx, servicetest.DeviceID2)
	if err != nil || removed.Device.State != protocol.DeviceStateRemoved || removed.Device.DeviceID != servicetest.DeviceID2 {
		t.Fatalf("remove: %+v, %v", removed, err)
	}
	if _, err := b.ops.Devices(ctx); codeOf(err) != daemon.CodeInvalidDeviceToken {
		t.Errorf("devices with a removed token: %v", err)
	}

	res, err := b.ops.CreateAccount(ctx, daemon.AccountRequest{ServerURL: svc.URL, DeviceName: "VM"})
	if err != nil {
		t.Fatal(err)
	}
	st := b.state()
	if st.PlayerID != res.PlayerID || st.PlayerID == servicetest.PlayerID || st.DeviceToken == servicetest.Token2 {
		t.Errorf("state after the new account: player %s", st.PlayerID)
	}
	if len(st.Saves) != 0 || len(st.Queue) != 0 || st.ChangesCursor != "" {
		t.Errorf("the Saves of the former Player were kept: %d saves, %d queued", len(st.Saves), len(st.Queue))
	}
	for _, bd := range st.Bindings {
		if bd.BaseVersionID != nil {
			t.Errorf("binding %s %s keeps the base %s of the former Player", bd.Adapter, bd.TitleID, *bd.BaseVersionID)
		}
	}
}

// E07-REQ-04 to E07-REQ-08: the joining Device shows a code that a linked
// Device approves; the next status links it to that account, with a token
// of its own, without any password.
func TestJoinShowsCodeAndLinks(t *testing.T) {
	svc := servicetest.New(t)
	ctx := context.Background()
	a := newFixture(t)
	a.enroll(svc)
	b := newFixture(t)

	st, err := b.ops.StartJoin(ctx, daemon.AccountRequest{ServerURL: svc.URL, DeviceName: "Steam Deck", DeviceType: protocol.DeviceTypeSteamDeck})
	if err != nil {
		t.Fatal(err)
	}
	codes := svc.PairingCodes()
	if st.State != daemon.JoinWaiting || len(codes) != 1 || st.PairingCode != codes[0] || st.ExpiresInMS != (10*time.Minute).Milliseconds() {
		t.Fatalf("start: %+v, codes %v", st, codes)
	}
	if st.DeviceName != "Steam Deck" || st.ServerURL != svc.URL || st.PlayerID != "" || st.PairingDurationMS != nil {
		t.Errorf("start: %+v", st)
	}
	// Pending: the countdown runs on the monotonic clock.
	b.clock.advance(time.Minute)
	st, err = b.ops.JoinStatus(ctx)
	if err != nil || st.State != daemon.JoinWaiting || st.PairingCode != codes[0] || st.ExpiresInMS != (9*time.Minute).Milliseconds() {
		t.Fatalf("pending: %+v, %v", st, err)
	}
	// A second start towards the same Service, with the same name and type,
	// gives the wait back.
	again, err := b.ops.StartJoin(ctx, daemon.AccountRequest{ServerURL: svc.URL, DeviceName: "Steam Deck", DeviceType: protocol.DeviceTypeSteamDeck})
	if err != nil || again.PairingCode != codes[0] || len(svc.PairingCodes()) != 1 {
		t.Errorf("second start: %+v, %v, codes %v", again, err, svc.PairingCodes())
	}

	// Typed in lower case, without the dash, on the linked Device.
	typed := strings.ToLower(strings.ReplaceAll(codes[0], "-", ""))
	pr, err := a.ops.Pair(ctx, typed)
	if err != nil || pr.DeviceName != "Steam Deck" || pr.DeviceType != protocol.DeviceTypeSteamDeck {
		t.Fatalf("pair: %+v, %v", pr, err)
	}
	if _, err := a.ops.Pair(ctx, codes[0]); codeOf(err) != daemon.CodePairingCodeUsed {
		t.Errorf("second approval: %v", err)
	}

	st, err = b.ops.JoinStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	dev := lastDevice(t, svc)
	if st.State != daemon.JoinLinked || st.PlayerID != servicetest.PlayerID || st.DeviceID != dev.ID || st.DeviceName != "Steam Deck" || st.PairingCode != "" {
		t.Errorf("linked: %+v, device %+v", st, dev)
	}
	if dev.PlayerID != servicetest.PlayerID || dev.Type != protocol.DeviceTypeSteamDeck {
		t.Errorf("new Device %+v", dev)
	}
	state := b.state()
	if state.DeviceToken != dev.Token || state.DeviceID != dev.ID || state.PlayerID != servicetest.PlayerID || state.ServerURL != svc.URL {
		t.Errorf("state after the link: %s %s", state.DeviceID, state.PlayerID)
	}
	// The linked state stays without asking the Service again.
	collects := svc.Calls("POST", "/v1/pairings/token")
	if again, err := b.ops.JoinStatus(ctx); err != nil || again.State != daemon.JoinLinked || again.DeviceID != dev.ID {
		t.Errorf("status after the link: %+v, %v", again, err)
	}
	if got := svc.Calls("POST", "/v1/pairings/token"); got != collects {
		t.Errorf("status after the link asked the Service %d times", got-collects)
	}
	// Both Devices see each other.
	list, err := b.ops.Devices(ctx)
	if err != nil || len(list.Devices) != 3 {
		t.Fatalf("devices: %+v, %v", list, err)
	}
	if last := list.Devices[2]; last.DeviceID != dev.ID || !last.Current || list.Devices[0].Current {
		t.Errorf("devices seen by the new Device: %+v", list.Devices)
	}
	// Now linked, the Device neither creates nor joins another account.
	if _, err := b.ops.StartJoin(ctx, daemon.AccountRequest{ServerURL: svc.URL}); codeOf(err) != daemon.CodeAlreadyLinked {
		t.Errorf("join after the link: %v", err)
	}
	if st, err := b.ops.CancelJoin(ctx); err != nil || st.State != daemon.JoinNone {
		t.Errorf("cancel: %+v, %v", st, err)
	}
	if st, err := b.ops.JoinStatus(ctx); err != nil || st.State != daemon.JoinNone {
		t.Errorf("status after cancel: %+v, %v", st, err)
	}
}

// E07-REQ-09, E07-REQ-10: an expired code is replaced by a new one at the
// next status; the old one is refused; the pairing duration still counts
// from the first code shown.
func TestJoinRenewsExpiredCode(t *testing.T) {
	svc := servicetest.New(t)
	ctx := context.Background()
	a := newFixture(t)
	a.enroll(svc)
	b := newFixture(t)

	first, err := b.ops.StartJoin(ctx, daemon.AccountRequest{ServerURL: svc.URL, DeviceName: "Deck"})
	if err != nil {
		t.Fatal(err)
	}
	b.clock.advance(10 * time.Minute)
	if st, err := b.ops.JoinStatus(ctx); err != nil || st.ExpiresInMS != 0 || st.PairingCode != first.PairingCode {
		t.Errorf("countdown at the end: %+v, %v", st, err)
	}
	b.clock.advance(time.Second)
	svc.Advance(10*time.Minute + time.Second)

	st, err := b.ops.JoinStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	codes := svc.PairingCodes()
	if st.State != daemon.JoinWaiting || len(codes) != 2 || st.PairingCode != codes[1] || st.PairingCode == first.PairingCode {
		t.Fatalf("renewed: %+v, codes %v", st, codes)
	}
	if st.ExpiresInMS != (10 * time.Minute).Milliseconds() {
		t.Errorf("countdown of the new code %d ms, want 10 minutes", st.ExpiresInMS)
	}
	if _, err := a.ops.Pair(ctx, first.PairingCode); codeOf(err) != daemon.CodePairingCodeExpired {
		t.Errorf("approval of the expired code: %v", err)
	}
	if _, err := a.ops.Pair(ctx, st.PairingCode); err != nil {
		t.Fatal(err)
	}
	b.clock.advance(40 * time.Second)
	st, err = b.ops.JoinStatus(ctx)
	if err != nil || st.State != daemon.JoinLinked {
		t.Fatalf("link: %+v, %v", st, err)
	}
	want := (10*time.Minute + 41*time.Second).Milliseconds()
	if st.PairingDurationMS == nil || *st.PairingDurationMS != want {
		t.Errorf("pairing duration %v, want %d ms from the first code", st.PairingDurationMS, want)
	}
}

// OKR-5, INV-16, INV-19: the pairing duration is measured on the monotonic
// clock, kept in state.json across a restart, and sent nowhere: only the
// routes of the pairing reach the Service.
func TestJoinRecordsPairingDuration(t *testing.T) {
	svc := servicetest.New(t)
	ctx := context.Background()
	a := newFixture(t)
	b := newFixture(t)
	a.enroll(svc)
	calls := svc.AllCalls()

	st, err := b.ops.StartJoin(ctx, daemon.AccountRequest{ServerURL: svc.URL, DeviceName: "Deck"})
	if err != nil {
		t.Fatal(err)
	}
	b.clock.advance(15 * time.Second)
	if _, err := b.ops.JoinStatus(ctx); err != nil {
		t.Fatal(err)
	}
	// The wall clock of the Service moves a lot: no effect on the duration.
	svc.Advance(3 * time.Minute)
	b.clock.advance(25 * time.Second)
	if _, err := a.ops.Pair(ctx, st.PairingCode); err != nil {
		t.Fatal(err)
	}
	st, err = b.ops.JoinStatus(ctx)
	if err != nil || st.State != daemon.JoinLinked || st.PairingDurationMS == nil || *st.PairingDurationMS != 40000 {
		t.Fatalf("link: %+v, %v", st, err)
	}
	if d := b.state().PairingDurationMS; d == nil || *d != 40000 {
		t.Errorf("state.json pairing duration %v, want 40000", d)
	}
	b.reopen()
	if d := b.state().PairingDurationMS; d == nil || *d != 40000 {
		t.Errorf("pairing duration after a restart %v, want 40000", d)
	}

	allowed := map[string]bool{"POST /v1/pairings": true, "POST /v1/pairings/token": true, "POST /v1/pairings/approval": true}
	for k, n := range svc.AllCalls() {
		if n != calls[k] && !allowed[k] {
			t.Errorf("the pairing called %s %d times", k, n-calls[k])
		}
	}
}

// E07-REQ-06: the code is approved from a linked Device; a code that cannot
// be one is refused without asking the Service; the refusals of the
// Service keep their code.
func TestPairApprovesCode(t *testing.T) {
	svc := servicetest.New(t)
	ctx := context.Background()
	a := newFixture(t)
	a.enroll(svc)
	for _, code := range []string{"", "ABCD-EFG", "ABCD-EFGHJ", "ABCD-EFG1", "ABCD-EFGO", "ABCD_EFGH"} {
		if _, err := a.ops.Pair(ctx, code); codeOf(err) != daemon.CodePairingCodeInvalid {
			t.Errorf("Pair(%q): %v", code, err)
		}
	}
	if n := svc.Calls("POST", "/v1/pairings/approval"); n != 0 {
		t.Errorf("malformed codes reached the Service: %d calls", n)
	}
	if _, err := a.ops.Pair(ctx, "2345-6789"); codeOf(err) != daemon.CodePairingCodeInvalid {
		t.Errorf("unknown code: %v", err)
	}
	if n := svc.Calls("POST", "/v1/pairings/approval"); n != 1 {
		t.Errorf("unknown code: %d calls, want 1", n)
	}
	unlinked := newFixture(t)
	if _, err := unlinked.ops.Pair(ctx, "2345-6789"); codeOf(err) != daemon.CodeNotEnrolled {
		t.Errorf("pair from an unlinked device: %v", err)
	}
	svc.Down()
	if _, err := a.ops.Pair(ctx, "2345-6789"); codeOf(err) != daemon.CodeServiceUnreachable {
		t.Errorf("pair with the Service down: %v", err)
	}
}

// E07-REQ-15 to E07-REQ-17: the Devices are listed with their state and
// this Device marked, renamed and removed by their id or a prefix of it.
func TestDevicesRenameRemoveByPrefix(t *testing.T) {
	svc := servicetest.New(t)
	ctx := context.Background()
	a := newFixture(t)
	a.enroll(svc)

	list, err := a.ops.Devices(ctx)
	if err != nil || len(list.Devices) != 2 {
		t.Fatalf("devices: %+v, %v", list, err)
	}
	pc, vm := list.Devices[0], list.Devices[1]
	if pc.DeviceID != servicetest.DeviceID || !pc.Current || pc.Name != servicetest.DeviceName || pc.State != protocol.DeviceStateActive || pc.LastSeenAt == nil {
		t.Errorf("this device: %+v", pc)
	}
	if vm.DeviceID != servicetest.DeviceID2 || vm.Current || vm.Type != protocol.DeviceTypePC || vm.LastSeenAt != nil {
		t.Errorf("the other device: %+v", vm)
	}
	if want := protocol.FormatTime(svc.Now()); pc.LastSeenAt != nil && *pc.LastSeenAt != want {
		t.Errorf("last activity %s, want the Service clock %s", *pc.LastSeenAt, want)
	}

	for _, c := range []struct{ ref, code string }{
		{"0190a1b2", daemon.CodeAmbiguousDevice},
		{"0190a1b2-c3d4-7e5f-8a9b-00000000000", daemon.CodeAmbiguousDevice},
		{"ffffffff", daemon.CodeUnknownDevice},
		{"0190a1b", daemon.CodeInvalidRequest},
		{"", daemon.CodeInvalidRequest},
	} {
		if _, err := a.ops.RenameDevice(ctx, c.ref, "Deck"); codeOf(err) != c.code {
			t.Errorf("rename %q: %v, want %s", c.ref, err, c.code)
		}
	}
	if _, err := a.ops.RenameDevice(ctx, servicetest.DeviceID2, " \t"); codeOf(err) != daemon.CodeInvalidRequest {
		t.Errorf("rename to a blank name: %v", err)
	}
	if n := svc.Calls("PATCH", "/v1/devices/"+servicetest.DeviceID2); n != 0 {
		t.Errorf("refused renames reached the Service: %d", n)
	}
	renamed, err := a.ops.RenameDevice(ctx, strings.ToUpper(servicetest.DeviceID2), "  Deck du salon ")
	if err != nil || renamed.Device.DeviceID != servicetest.DeviceID2 || renamed.Device.Name != "Deck du salon" {
		t.Fatalf("rename: %+v, %v", renamed, err)
	}

	// A third Device makes a prefix unique enough.
	b := newFixture(t)
	if _, err := b.ops.StartJoin(ctx, daemon.AccountRequest{ServerURL: svc.URL, DeviceName: "Retroid"}); err != nil {
		t.Fatal(err)
	}
	st, _ := b.ops.JoinStatus(ctx)
	if _, err := a.ops.Pair(ctx, st.PairingCode); err != nil {
		t.Fatal(err)
	}
	if st, err = b.ops.JoinStatus(ctx); err != nil || st.State != daemon.JoinLinked {
		t.Fatalf("join: %+v, %v", st, err)
	}
	prefix := st.DeviceID[:len(st.DeviceID)-4]
	if r, err := a.ops.RenameDevice(ctx, prefix, "Retroid Pocket"); err != nil || r.Device.DeviceID != st.DeviceID {
		t.Errorf("rename by a prefix: %+v, %v", r, err)
	}

	if _, err := a.ops.RemoveDevice(ctx, servicetest.DeviceID); codeOf(err) != daemon.CodeCurrentDevice {
		t.Errorf("remove this device: %v", err)
	}
	removed, err := a.ops.RemoveDevice(ctx, servicetest.DeviceID2)
	if err != nil || removed.Device.State != protocol.DeviceStateRemoved || removed.Device.Name != "Deck du salon" {
		t.Fatalf("remove: %+v, %v", removed, err)
	}
	list, err = a.ops.Devices(ctx)
	if err != nil || len(list.Devices) != 3 || list.Devices[1].State != protocol.DeviceStateRemoved {
		t.Errorf("devices after the removal: %+v, %v", list, err)
	}
	// A removed Device can still be renamed: it stays the origin of its
	// Versions.
	if r, err := a.ops.RenameDevice(ctx, servicetest.DeviceID2, "Old VM"); err != nil || r.Device.State != protocol.DeviceStateRemoved {
		t.Errorf("rename a removed device: %+v, %v", r, err)
	}

	unlinked := newFixture(t)
	for name, op := range map[string]func() error{
		"devices": func() error { _, err := unlinked.ops.Devices(ctx); return err },
		"rename":  func() error { _, err := unlinked.ops.RenameDevice(ctx, servicetest.DeviceID2, "x"); return err },
		"remove":  func() error { _, err := unlinked.ops.RemoveDevice(ctx, servicetest.DeviceID2); return err },
	} {
		if err := op(); codeOf(err) != daemon.CodeNotEnrolled {
			t.Errorf("%s from an unlinked device: %v", name, err)
		}
	}
}

// A Service out of reach while the code waits: service_unreachable, and the
// wait goes on with the same code once the Service is back.
func TestJoinKeepsWaitingWhenUnreachable(t *testing.T) {
	svc := servicetest.New(t)
	ctx := context.Background()
	a := newFixture(t)
	a.enroll(svc)
	b := newFixture(t)
	st, err := b.ops.StartJoin(ctx, daemon.AccountRequest{ServerURL: svc.URL})
	if err != nil {
		t.Fatal(err)
	}
	svc.Down()
	if _, err := b.ops.JoinStatus(ctx); codeOf(err) != daemon.CodeServiceUnreachable {
		t.Errorf("status with the Service down: %v", err)
	}
	svc.Up()
	again, err := b.ops.JoinStatus(ctx)
	if err != nil || again.State != daemon.JoinWaiting || again.PairingCode != st.PairingCode {
		t.Errorf("status once back: %+v, %v", again, err)
	}
	if _, err := a.ops.Pair(ctx, st.PairingCode); err != nil {
		t.Fatal(err)
	}
	if again, err = b.ops.JoinStatus(ctx); err != nil || again.State != daemon.JoinLinked {
		t.Errorf("link once back: %+v, %v", again, err)
	}
}

// A proxy that answers 502 while the code waits, as when the Service
// restarts behind it: service_unreachable, and the wait goes on.
func TestJoinKeepsWaitingOnProxyError(t *testing.T) {
	ctx := context.Background()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/pairings" {
			http.Error(w, "bad gateway", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(protocol.PairingResponse{
			PairingCode: "2345-6789", WaitToken: "ssw_synthetic-wait-token",
			ExpiresInMS: (10 * time.Minute).Milliseconds(), IntervalMS: 2000,
		})
	}))
	t.Cleanup(proxy.Close)
	b := newFixture(t)
	st, err := b.ops.StartJoin(ctx, daemon.AccountRequest{ServerURL: proxy.URL})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.ops.JoinStatus(ctx); codeOf(err) != daemon.CodeServiceUnreachable {
		t.Errorf("status behind a failing proxy: %v; want service_unreachable", err)
	}
	again, err := b.ops.StartJoin(ctx, daemon.AccountRequest{ServerURL: proxy.URL})
	if err != nil || again.State != daemon.JoinWaiting || again.PairingCode != st.PairingCode {
		t.Errorf("the wait must go on: %+v, %v", again, err)
	}
}

// A wait whose code expired, left by a join that stopped without
// cancelling, is not given back: a new start asks for a new code, and the
// pairing duration counts from it only (E07-REQ-80).
func TestStartJoinDropsAnExpiredWait(t *testing.T) {
	svc := servicetest.New(t)
	ctx := context.Background()
	a := newFixture(t)
	a.enroll(svc)
	b := newFixture(t)
	if _, err := b.ops.StartJoin(ctx, daemon.AccountRequest{ServerURL: svc.URL}); err != nil {
		t.Fatal(err)
	}
	b.clock.advance(30 * time.Minute)
	st, err := b.ops.StartJoin(ctx, daemon.AccountRequest{ServerURL: svc.URL})
	if err != nil || st.State != daemon.JoinWaiting || len(svc.PairingCodes()) != 2 {
		t.Fatalf("start after an expired wait: %+v, %v, codes %v", st, err, svc.PairingCodes())
	}
	if st.ExpiresInMS != (10 * time.Minute).Milliseconds() {
		t.Errorf("new code valid for %d ms, want 10 minutes", st.ExpiresInMS)
	}
	if _, err := a.ops.Pair(ctx, st.PairingCode); err != nil {
		t.Fatal(err)
	}
	linked, err := b.ops.JoinStatus(ctx)
	if err != nil || linked.State != daemon.JoinLinked || linked.PairingDurationMS == nil || *linked.PairingDurationMS != 0 {
		t.Errorf("link: %+v, %v; want a pairing duration counted from the new code", linked, err)
	}
}

// An enrolment while a wait is in progress ends that wait: the Device is
// linked, so the next join is refused (already_linked).
func TestEnrollEndsTheWait(t *testing.T) {
	svc := servicetest.New(t)
	ctx := context.Background()
	b := newFixture(t)
	if _, err := b.ops.StartJoin(ctx, daemon.AccountRequest{ServerURL: svc.URL}); err != nil {
		t.Fatal(err)
	}
	b.enroll(svc)
	if st, err := b.ops.JoinStatus(ctx); err != nil || st.State != daemon.JoinNone {
		t.Errorf("status after the enrolment: %+v, %v; want no wait", st, err)
	}
	if _, err := b.ops.StartJoin(ctx, daemon.AccountRequest{ServerURL: svc.URL}); codeOf(err) != daemon.CodeAlreadyLinked {
		t.Errorf("join after the enrolment: %v; want already_linked", err)
	}
}

// No device token, wait token nor pairing code in the logs of either
// Device during a pairing.
func TestNoTokenNorCodeInLogs(t *testing.T) {
	svc := servicetest.New(t)
	ctx := context.Background()
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	a := newFixture(t)
	a.logger = logger
	a.reopen()
	a.enroll(svc)
	b := newFixture(t)
	b.logger = logger
	b.reopen()

	st, err := b.ops.StartJoin(ctx, daemon.AccountRequest{ServerURL: svc.URL, DeviceName: "Deck"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.ops.JoinStatus(ctx); err != nil {
		t.Fatal(err)
	}
	svc.Advance(11 * time.Minute)
	renewed, err := b.ops.JoinStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.ops.Pair(ctx, renewed.PairingCode); err != nil {
		t.Fatal(err)
	}
	if _, err := b.ops.JoinStatus(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ops.Devices(ctx); err != nil {
		t.Fatal(err)
	}
	c := newFixture(t)
	c.logger = logger
	c.reopen()
	if _, err := c.ops.CreateAccount(ctx, daemon.AccountRequest{ServerURL: svc.URL}); err != nil {
		t.Fatal(err)
	}

	out := logs.String()
	if !strings.Contains(out, "pairing code received") || !strings.Contains(out, "device linked by a pairing code") {
		t.Errorf("the pairing events are not logged:\n%s", out)
	}
	secrets := []string{"ssw_", "ssd_", servicetest.Token}
	for _, code := range []string{st.PairingCode, renewed.PairingCode} {
		secrets = append(secrets, code, strings.ReplaceAll(code, "-", ""))
	}
	for _, d := range svc.Devices() {
		secrets = append(secrets, d.Token)
	}
	for _, s := range secrets {
		if strings.Contains(out, s) {
			t.Errorf("the logs hold %q:\n%s", s, out)
		}
	}
}

// Follow-up review: a code approved in its last 12 seconds by the clock of
// the Service is refused as expired, since the joining Device could not
// collect its token in time; the message asks to approve the new code. The
// joining Device renews its code at the expiry, and the new one links it.
func TestPairRefusesACodeAboutToExpire(t *testing.T) {
	svc := servicetest.New(t)
	ctx := context.Background()
	a := newFixture(t)
	a.enroll(svc)
	b := newFixture(t)
	first, err := b.ops.StartJoin(ctx, daemon.AccountRequest{ServerURL: svc.URL, DeviceName: "Deck"})
	if err != nil {
		t.Fatal(err)
	}
	svc.Advance(10*time.Minute - 11*time.Second)
	_, err = a.ops.Pair(ctx, first.PairingCode)
	if codeOf(err) != daemon.CodePairingCodeExpired {
		t.Fatalf("approval with 11 s left: %v; want pairing_code_expired", err)
	}
	if msg := err.Error(); !strings.Contains(msg, "new code") || strings.Contains(msg, first.PairingCode) {
		t.Errorf("message %q: want it to ask for the new code, without the code", msg)
	}
	if st, err := b.ops.JoinStatus(ctx); err != nil || st.State != daemon.JoinWaiting || st.PairingCode != first.PairingCode {
		t.Fatalf("status before the expiry: %+v, %v; want the same code, still pending", st, err)
	}
	svc.Advance(12 * time.Second)
	renewed, err := b.ops.JoinStatus(ctx)
	if err != nil || renewed.State != daemon.JoinWaiting || renewed.PairingCode == first.PairingCode {
		t.Fatalf("status after the expiry: %+v, %v; want a new code", renewed, err)
	}
	if _, err := a.ops.Pair(ctx, renewed.PairingCode); err != nil {
		t.Fatal(err)
	}
	if st, err := b.ops.JoinStatus(ctx); err != nil || st.State != daemon.JoinLinked {
		t.Errorf("link with the new code: %+v, %v", st, err)
	}
}

// Follow-up review: the wait of Retry-After goes into the message of a
// refusal for too many attempts; without it, or given as a date, the
// message gives no duration.
func TestRefusalTellsTheWaitOfRetryAfter(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		header, want string
	}{
		{"45", "try again in 45 seconds"},
		{"1", "try again in 1 second"},
		{"120", "try again in 2 minutes"},
		{"61", "try again in 2 minutes"},
		{"3600", "try again in 1 hour"},
		{"5400", "try again in 1 hour 30 minutes"},
		{"7260", "try again in 2 hours 1 minute"},
		{"", "try again later"},
		{"Wed, 21 Oct 2026 07:28:00 GMT", "try again later"},
		{"-5", "try again later"},
	} {
		svc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			code := protocol.CodeTooManyAccounts
			if r.URL.Path == "/v1/pairings" {
				code = protocol.CodeTooManyPairings
			}
			if c.header != "" {
				w.Header().Set("Retry-After", c.header)
			}
			w.Header().Set("Content-Type", protocol.MediaTypeProblem)
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(protocol.Problem{Type: "about:blank", Title: "Too Many Requests", Status: http.StatusTooManyRequests, Code: code})
		}))
		f := newFixture(t)
		_, errCreate := f.ops.CreateAccount(ctx, daemon.AccountRequest{ServerURL: svc.URL})
		_, errJoin := f.ops.StartJoin(ctx, daemon.AccountRequest{ServerURL: svc.URL})
		svc.Close()
		for _, r := range []struct {
			err  error
			code string
		}{{errCreate, daemon.CodeTooManyAccounts}, {errJoin, daemon.CodeTooManyPairings}} {
			if codeOf(r.err) != r.code {
				t.Errorf("Retry-After %q: %v; want %s", c.header, r.err, r.code)
				continue
			}
			msg := r.err.Error()
			if !strings.Contains(msg, c.want) {
				t.Errorf("Retry-After %q: message %q lacks %q", c.header, msg, c.want)
			}
			if strings.Contains(msg, "an hour") {
				t.Errorf("Retry-After %q: message %q still gives a fixed hour", c.header, msg)
			}
		}
	}
}

// Follow-up review: a StartJoin gives the wait in progress back only for
// the same name and type; another name or type drops it and asks for a new
// code, so that the approving Device sees the identity asked last.
func TestStartJoinRestartsForAnotherNameOrType(t *testing.T) {
	svc := servicetest.New(t)
	ctx := context.Background()
	a := newFixture(t)
	a.enroll(svc)
	b := newFixture(t)
	deck := daemon.AccountRequest{ServerURL: svc.URL, DeviceName: "Deck", DeviceType: protocol.DeviceTypeSteamDeck}
	first, err := b.ops.StartJoin(ctx, deck)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := b.ops.StartJoin(ctx, deck); err != nil || again.PairingCode != first.PairingCode || len(svc.PairingCodes()) != 1 {
		t.Fatalf("same name and type: %+v, %v, codes %v; want the wait given back", again, err, svc.PairingCodes())
	}

	renamed := deck
	renamed.DeviceName = "Deck du salon"
	st, err := b.ops.StartJoin(ctx, renamed)
	if err != nil || st.PairingCode == first.PairingCode || st.DeviceName != "Deck du salon" || len(svc.PairingCodes()) != 2 {
		t.Fatalf("another name: %+v, %v, codes %v; want a new code", st, err, svc.PairingCodes())
	}
	retyped := renamed
	retyped.DeviceType = protocol.DeviceTypeHandheld
	last, err := b.ops.StartJoin(ctx, retyped)
	if err != nil || last.PairingCode == st.PairingCode || len(svc.PairingCodes()) != 3 {
		t.Fatalf("another type: %+v, %v, codes %v; want a new code", last, err, svc.PairingCodes())
	}

	res, err := a.ops.Pair(ctx, last.PairingCode)
	if err != nil || res != (daemon.PairResult{DeviceName: "Deck du salon", DeviceType: protocol.DeviceTypeHandheld}) {
		t.Fatalf("approval: %+v, %v", res, err)
	}
	if linked, err := b.ops.JoinStatus(ctx); err != nil || linked.State != daemon.JoinLinked {
		t.Fatalf("link: %+v, %v", linked, err)
	}
	if d := lastDevice(t, svc); d.Name != "Deck du salon" || d.Type != protocol.DeviceTypeHandheld {
		t.Errorf("new Device %+v, want the name and type asked last", d)
	}
}

// Follow-up review: the client follows no redirect, so that no wait token
// nor pairing code goes to another address; the redirect is said plainly.
func TestJoinFollowsNoRedirect(t *testing.T) {
	ctx := context.Background()
	var elsewhere atomic.Int32
	svc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/elsewhere" {
			elsewhere.Add(1)
			return
		}
		http.Redirect(w, r, "/elsewhere", http.StatusPermanentRedirect)
	}))
	t.Cleanup(svc.Close)
	b := newFixture(t)
	_, err := b.ops.StartJoin(ctx, daemon.AccountRequest{ServerURL: svc.URL})
	if codeOf(err) != daemon.CodeServiceError || !strings.Contains(err.Error(), "redirect") {
		t.Errorf("join behind a redirect: %v; want service_error naming the redirect", err)
	}
	if n := elsewhere.Load(); n != 0 {
		t.Errorf("the redirect was followed %d times", n)
	}
}
