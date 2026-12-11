package daemon_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/licence"
	"github.com/roketag33/syncsave/internal/protocol"
)

// muosConsole makes the fixture a muOS console simulated under a temporary
// rootfs (story 6.1): the marker of muOS, a save of Snes9x sorted by core
// in MUOS/save/file of the internal card, and its ROM in ROMS/.
func muosConsole(t *testing.T, save []byte) (*fixture, string) {
	t.Helper()
	f := newFixture(t)
	rootfs := t.TempDir()
	f.goos = "linux"
	f.getenv = func(k string) string {
		return map[string]string{"SYNCSAVE_ROOTFS": rootfs, "HOME": filepath.Join(rootfs, "root")}[k]
	}
	retroWrite(t, filepath.Join(rootfs, "opt", "muos", "version"), []byte("invented"))
	retroWrite(t, filepath.Join(rootfs, "mnt", "mmc", "ROMS", "SFC", "jeu.sfc"), retroROM)
	retroWrite(t, filepath.Join(rootfs, "mnt", "mmc", "MUOS", "save", "file", "Snes9x", "jeu.srm"), save)
	f.reopen()
	return f, filepath.Join(rootfs, "mnt", "mmc", "MUOS", "save", "file", "Snes9x", "jeu.srm")
}

// muosPair enrols a PC whose RetroArch holds the progress of the game and a
// muOS console that holds an older save of the same ROM; the PC sends its
// progress.
func muosPair(t *testing.T) (pc, console *fixture, consoleSave string, svc *servicetest.Service) {
	t.Helper()
	svc = servicetest.New(t)
	pc = newFixture(t)
	pc.retroROMs(map[string][]byte{"Invented Game (USA).sfc": retroROM})
	pc.retroPlay("Snes9x", "Invented Game (USA).srm", []byte("start"))
	pc.enroll(svc)
	k := "retroarch-snes9x/" + retroHash(retroROM)
	if it := pc.sync()[k]; !sent(it) {
		t.Fatalf("PC: %+v", it)
	}
	console, consoleSave = muosConsole(t, []byte("start"))
	console.enrollToken(svc, servicetest.Token2)
	if it := console.sync()[k]; it.State != daemon.StateUpToDate {
		t.Fatalf("console: %+v", it)
	}
	pc.retroPlay("Snes9x", "Invented Game (USA).srm", []byte("progress of the PC"))
	if it := pc.sync()[k]; !sent(it) {
		t.Fatalf("PC progress: %+v", it)
	}
	return pc, console, consoleSave, svc
}

// E06-REQ-07, E06-REQ-09: the scan of a muOS console names the firmware
// and finds the save of Snes9x at the root of muOS, without a link.
func TestMuOSScanNamesTheFirmware(t *testing.T) {
	f, _ := muosConsole(t, []byte("start"))
	res := f.scan()
	if res.Firmware != "muos" {
		t.Errorf("firmware %q, want muos", res.Firmware)
	}
	w := newFixture(t)
	if res := w.scan(); res.Firmware != "" {
		t.Errorf("firmware %q on Windows", res.Firmware)
	}
}

// E06-REQ-09, E06-REQ-20: the hook of muOS prepares the alias retroarch:
// the progress of the PC is written into the file of the console, under its
// own name; since story 5.1 the prepare of the alias opens one session
// under the alias, and its finish records it once (OKR-3).
func TestPrepareRetroArchAliasOnMuOS(t *testing.T) {
	_, console, save, _ := muosPair(t)
	k := "retroarch-snes9x/" + retroHash(retroROM)
	it := console.prepare("retroarch")[k]
	if !it.Written || it.State != daemon.StateUpToDate || it.VersionID != fileVersion(t, []byte("progress of the PC")) {
		t.Fatalf("prepare retroarch: %+v", it)
	}
	if got, _ := os.ReadFile(save); !bytes.Equal(got, []byte("progress of the PC")) {
		t.Errorf("console save %q", got)
	}
	if open := console.state().OpenSessions; len(open) != 1 || open["retroarch"] == "" {
		t.Errorf("open sessions %v after a prepare of the alias, want one for retroarch", open)
	}
	before := len(console.state().Sessions)

	retroWrite(t, save, []byte("progress of the console"))
	if it := console.finish("retroarch")[k]; !sent(it) {
		t.Errorf("finish retroarch: %+v", it)
	}
	st := console.state()
	if len(st.OpenSessions) != 0 {
		t.Errorf("open sessions after finish: %v", st.OpenSessions)
	}
	if added := st.Sessions[before:]; len(added) != 1 || added[0].Adapter != "retroarch" {
		t.Errorf("sessions recorded by the finish of the alias: %+v, want one for retroarch", added)
	}

	if _, err := console.ops.Prepare(context.Background(), "not-an-emulator"); codeOf(err) != daemon.CodeUnknownAdapter {
		t.Errorf("unknown name: %v", err)
	}
}

// Followup review of story 6.1: syncsave run --emulator retroarch (a launch)
// takes the alias as a prepare does: every Adapter of RetroArch, the Save of
// the core that runs included, and (since story 5.1) one session under the
// alias, as for a prepare.
func TestLaunchRetroArchAliasOnMuOS(t *testing.T) {
	_, console, save, _ := muosPair(t)
	k := "retroarch-snes9x/" + retroHash(retroROM)
	res := console.launch(daemon.LaunchRequest{Adapter: "retroarch"})
	if res.Adapter != "retroarch" || res.Waiting || res.Conflicts == nil {
		t.Fatalf("launch of the alias: %+v", res)
	}
	var item daemon.SyncItem
	for _, it := range res.Sync.Items {
		if it.Adapter == "retroarch-snes9x" {
			item = it
		}
	}
	if !item.Written || item.State != daemon.StateUpToDate {
		t.Fatalf("launch retroarch, %s: %+v", k, item)
	}
	if got, _ := os.ReadFile(save); !bytes.Equal(got, []byte("progress of the PC")) {
		t.Errorf("console save %q", got)
	}
	if open := console.state().OpenSessions; len(open) != 1 || open["retroarch"] == "" {
		t.Errorf("open sessions %v after a launch of the alias, want one for retroarch", open)
	}
}

// INV-3, AD-07: the Wi-Fi drops in the middle of the download: the
// save of the console stays as it was, nothing is left beside it, and the
// game is not up to date.
func TestNoOverwriteMuOSCutDownload(t *testing.T) {
	_, console, save, svc := muosPair(t)
	svc.CutNextBlob()
	it := console.prepare("retroarch")["retroarch-snes9x/"+retroHash(retroROM)]
	if it.Written || it.State == daemon.StateUpToDate {
		t.Errorf("cut download: %+v", it)
	}
	if got, _ := os.ReadFile(save); !bytes.Equal(got, []byte("start")) {
		t.Errorf("console save %q after a cut download", got)
	}
	noFileLeftovers(t, filepath.Dir(save))
}

// E06-REQ-26: the last time of the Service is the Date of its answers,
// kept in the state; it never moves back.
func TestServiceTimeIsKeptAndNeverMovesBack(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	f.enroll(svc)
	if got := f.state().LastServiceTime; got != licence.FormatTime(svc.Now()) {
		t.Fatalf("last service time %q, want %q", got, licence.FormatTime(svc.Now()))
	}
	svc.Advance(48 * time.Hour)
	f.sync()
	later := licence.FormatTime(svc.Now())
	if got := f.state().LastServiceTime; got != later {
		t.Fatalf("last service time %q, want %q", got, later)
	}
	svc.Advance(-72 * time.Hour)
	f.reopen()
	f.sync()
	if got := f.state().LastServiceTime; got != later {
		t.Errorf("last service time moved back to %q", got)
	}
}

// selfSigned returns a certificate for 127.0.0.1 valid from notBefore to
// notAfter, and a pool that trusts it.
func selfSigned(t *testing.T, notBefore, notAfter time.Time) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "syncsave test"},
		NotBefore: notBefore, NotAfter: notAfter,
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, IsCA: true, BasicConstraintsValid: true,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}

// E06-REQ-24, E06-REQ-25: a console whose clock starts in 1970 reaches the
// Service over TLS: the certificate is checked at the bounded time (here
// the last time of the Service kept in the state). Without that time, the
// certificate is not valid yet at the build date, and the link fails.
func TestTLSAtTheBoundedTime(t *testing.T) {
	cert, pool := selfSigned(t, time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2022, 1, 1, 0, 0, 0, 0, time.UTC))
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/device" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(protocol.DeviceInfo{DeviceID: servicetest.DeviceID2, PlayerID: servicetest.DeviceID2, Name: "console"})
	}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	srv.StartTLS()
	t.Cleanup(srv.Close)

	for _, tc := range []struct {
		name string
		last string
		ok   bool
	}{
		{"with the last time of the Service", "2021-06-01T00:00:00Z", true},
		{"without it", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			if err := os.MkdirAll(f.stateDir, 0o700); err != nil {
				t.Fatal(err)
			}
			st := &state.State{LastServiceTime: tc.last}
			if err := state.Save(f.stateDir, st); err != nil {
				t.Fatal(err)
			}
			tr := http.DefaultTransport.(*http.Transport).Clone()
			tr.TLSClientConfig = &tls.Config{RootCAs: pool}
			f.httpClient = &http.Client{Transport: tr}
			f.wallClock = func() time.Time { return time.Unix(0, 0) }
			f.buildTime = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
			f.reopen()
			_, err := f.ops.Enroll(context.Background(), srv.URL, servicetest.Token)
			if tc.ok && err != nil {
				t.Fatalf("enroll at the bounded time: %v", err)
			}
			if !tc.ok && err == nil {
				t.Fatal("enroll succeeded with a certificate not valid yet")
			}
		})
	}
}

// Followup review of story 6.1, E06-REQ-24, E06-REQ-26: a Service whose
// Date is past the end of its certificate (a clock that jumped, or whoever
// holds a key the bounded time still accepts) does not move the last time
// of the Service: otherwise the bounded time would pass the certificate and
// the console could never reach the Service again. A Date within the
// validity of the certificate is kept.
func TestServiceDatePastTheCertificateIsNotKept(t *testing.T) {
	cert, pool := selfSigned(t, time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2022, 1, 1, 0, 0, 0, 0, time.UTC))
	var date atomic.Value
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Date", date.Load().(time.Time).Format(http.TimeFormat))
		if r.URL.Path != "/v1/device" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(protocol.DeviceInfo{DeviceID: servicetest.DeviceID2, PlayerID: servicetest.DeviceID2, Name: "console"})
	}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	srv.StartTLS()
	t.Cleanup(srv.Close)

	f := newFixture(t)
	if err := os.MkdirAll(f.stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := state.Save(f.stateDir, &state.State{LastServiceTime: "2021-06-01T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{RootCAs: pool}
	f.httpClient = &http.Client{Transport: tr}
	f.wallClock = func() time.Time { return time.Unix(0, 0) }
	f.buildTime = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	f.reopen()

	date.Store(time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))
	for i := range 2 {
		if _, err := f.ops.Enroll(context.Background(), srv.URL, servicetest.Token); err != nil {
			t.Fatalf("enroll %d with a Date past the certificate: %v", i+1, err)
		}
	}
	if got := f.state().LastServiceTime; got != "2021-06-01T00:00:00Z" {
		t.Fatalf("last service time %q after a Date past the certificate", got)
	}

	date.Store(time.Date(2021, 9, 1, 0, 0, 0, 0, time.UTC))
	if _, err := f.ops.Enroll(context.Background(), srv.URL, servicetest.Token); err != nil {
		t.Fatal(err)
	}
	if got := f.state().LastServiceTime; got != "2021-09-01T00:00:00Z" {
		t.Errorf("last service time %q, want the Date within the certificate", got)
	}
}

// fakeBoot is a boot clock and a boot id the test moves.
type fakeBoot struct {
	since time.Duration
	id    string
}

func (b *fakeBoot) time() (time.Duration, error) { return b.since, nil }
func (b *fakeBoot) bootID() string               { return b.id }

// OKR-5, E06-REQ-31: the first synchronisation is measured on the boot
// clock from the first launch, once; it is kept in the state only.
func TestFirstSyncMeasured(t *testing.T) {
	svc := servicetest.New(t)
	boot := &fakeBoot{since: 10 * time.Second, id: "boot-1"}
	f := newFixture(t)
	f.bootTime, f.bootID = boot.time, boot.bootID
	f.reopen()
	if err := f.ops.MarkFirstLaunch(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st := f.status(); st.Enrolled {
		t.Fatal("status: enrolled before the link")
	}
	boot.since = 105 * time.Second
	f.enroll(svc)
	if !f.status().Enrolled {
		t.Error("status: not enrolled after the link")
	}
	f.sync()
	st := f.state()
	if st.FirstSyncDurationMS == nil || *st.FirstSyncDurationMS != int64(95000) || st.FirstSyncInterrupted {
		t.Fatalf("measure %v interrupted %v", st.FirstSyncDurationMS, st.FirstSyncInterrupted)
	}
	boot.since += time.Hour
	f.sync()
	if got := *f.state().FirstSyncDurationMS; got != int64(95000) {
		t.Errorf("measure moved to %d", got)
	}
	// A second launch never records a new first launch.
	if err := f.ops.MarkFirstLaunch(context.Background()); err != nil {
		t.Fatal(err)
	}
	if fl := f.state().FirstLaunch; fl == nil || fl.SinceBootMS != (10*time.Second).Milliseconds() {
		t.Errorf("first launch %+v", fl)
	}
}

// OKR-5: a reboot between the first launch and the first synchronisation
// makes the measure interrupted, never a duration.
func TestFirstSyncInterruptedByAReboot(t *testing.T) {
	svc := servicetest.New(t)
	boot := &fakeBoot{since: 10 * time.Minute, id: "boot-1"}
	f := newFixture(t)
	f.bootTime, f.bootID = boot.time, boot.bootID
	f.reopen()
	if err := f.ops.MarkFirstLaunch(context.Background()); err != nil {
		t.Fatal(err)
	}
	boot.since, boot.id = 30*time.Second, "boot-2"
	f.reopen()
	f.enroll(svc)
	f.sync()
	if st := f.state(); st.FirstSyncDurationMS != nil || !st.FirstSyncInterrupted {
		t.Errorf("measure %v interrupted %v, want interrupted", st.FirstSyncDurationMS, st.FirstSyncInterrupted)
	}
}

// E06-REQ-59: a muOS console unpairs itself: the Service removes it, the
// state.json it keeps holds no device token, id nor licence token, while
// the address of the Service and the Player stay; every file of the save
// folder of RetroArch is byte-identical. A second unpairing answers
// not_enrolled.
func TestUnpairForgetsTokenKeepsSaves(t *testing.T) {
	_, console, save, svc := muosPair(t)
	tree := filepath.Dir(filepath.Dir(save))
	before := snapshot(t, tree)
	queue := len(console.state().Queue)

	res, err := console.ops.Unpair(context.Background())
	if err != nil || !res.Unpaired || res.QueueLength != queue {
		t.Fatalf("unpair: %+v, %v", res, err)
	}
	if !svc.Removed(servicetest.DeviceID2) {
		t.Errorf("the Service did not remove the console")
	}
	raw, err := os.ReadFile(filepath.Join(console.stateDir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var st state.State
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatal(err)
	}
	if st.DeviceToken != "" || st.DeviceID != "" || st.LicenceToken != "" || st.Storage != nil || st.Enrolled() {
		t.Errorf("state after unpairing keeps the link: token %v, device %q, licence %v", st.DeviceToken != "", st.DeviceID, st.LicenceToken != "")
	}
	if bytes.Contains(raw, []byte(servicetest.Token2)) {
		t.Errorf("state.json still holds the device token")
	}
	if st.ServerURL != svc.URL || st.PlayerID != servicetest.PlayerID {
		t.Errorf("state after unpairing: server %q player %q, want them kept", st.ServerURL, st.PlayerID)
	}
	sameTree(t, before, snapshot(t, tree))
	if _, err := console.ops.Unpair(context.Background()); codeOf(err) != daemon.CodeNotEnrolled {
		t.Errorf("second unpairing: %v, want not_enrolled", err)
	}
}

// E06-REQ-59: without the Service the console forgets nothing
// (service_unreachable); once the Service no longer knows its token (401),
// the console forgets it all the same.
func TestUnpairOfflineKeepsTokenRemovedForgets(t *testing.T) {
	pc, console, _, svc := muosPair(t)
	svc.Down()
	if _, err := console.ops.Unpair(context.Background()); codeOf(err) != daemon.CodeServiceUnreachable {
		t.Errorf("unpair offline: %v, want service_unreachable", err)
	}
	if st := console.state(); st.DeviceToken != servicetest.Token2 || st.DeviceID != servicetest.DeviceID2 {
		t.Errorf("the console forgot its link offline")
	}
	svc.Up()
	if _, err := pc.ops.RemoveDevice(context.Background(), servicetest.DeviceID2); err != nil {
		t.Fatalf("remove the console from the PC: %v", err)
	}
	if res, err := console.ops.Unpair(context.Background()); err != nil || !res.Unpaired {
		t.Fatalf("unpair a removed console: %+v, %v", res, err)
	}
	if st := console.state(); st.DeviceToken != "" || st.Enrolled() {
		t.Errorf("a removed console kept its token")
	}
}
