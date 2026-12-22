package daemon_test

import (
	"archive/zip"
	"bytes"
	"context"
	byteorder "encoding/binary"
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/core/catalogsign"
	"github.com/roketag33/syncsave/internal/core/releasesign"
	"github.com/roketag33/syncsave/packaging/cfw/muos"
)

// Story 6.4: the muOS console updates through the signed distribution and
// refuses a changed package. Each case runs the real installer
// (SystemInstaller with the application folder) on a simulated card; the
// CI also runs them on linux/arm64 under qemu-user.

// arm64ELF is an ELF header of an arm64 executable followed by payload: a
// binary the installer accepts, never run by the tests.
func arm64ELF(payload string) []byte {
	return elfOf(183, payload)
}

func elfOf(machine uint16, payload string) []byte {
	h := make([]byte, 64)
	copy(h, "\x7fELF")
	h[4], h[5], h[6] = 2, 1, 1
	byteorder.LittleEndian.PutUint16(h[16:], 2)
	byteorder.LittleEndian.PutUint16(h[18:], machine)
	return append(h, payload...)
}

// muosPackage builds the package of version with bin.
func muosPackage(t *testing.T, version string, bin []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := muos.Build(&buf, muos.Options{Binary: bin, Version: version, ServerURL: "https://saves.example.net"}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// muosFixture is an enrolled console of version 0.2.0 whose package lies
// under a simulated card: root/mnt/mmc/MUOS/application/SyncSave (app),
// with an edited syncsave.conf, files of its own state, run/ and a save
// folder.
type muosFixture struct {
	*releaseFixture
	root, app string
	oldBin    []byte
	clk       *fakeClock
	wall      func() time.Time
	netUp     func() bool
	appDir    string
	// catKeys are the keys the catalogue trusts (nil: the embedded ones).
	catKeys *catalogsign.KeySet
}

func newMuOSFixture(t *testing.T) *muosFixture {
	t.Helper()
	f := &muosFixture{releaseFixture: newReleaseFixture(t), root: t.TempDir(), oldBin: arm64ELF("daemon 0.2.0"), clk: &fakeClock{}}
	f.app = filepath.Join(f.root, filepath.FromSlash(muos.AppDir))
	f.appDir = f.app
	files, err := muos.Files(muos.Options{Binary: f.oldBin, Version: "0.2.0", ServerURL: "https://saves.example.net"})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		data := file.Data
		if strings.HasSuffix(file.Name, ".sh") {
			data = append(bytes.Clone(data), "# version 0.2.0\n"...)
		}
		retroWrite(t, filepath.Join(f.root, filepath.FromSlash(file.Name)), data)
	}
	retroWrite(t, filepath.Join(f.app, "syncsave.conf"), []byte("server_url=https://edited.example.net\n"))
	retroWrite(t, filepath.Join(f.app, "state", "state.json"), []byte(`{"device_id":"console"}`))
	retroWrite(t, filepath.Join(f.app, "state", "vault", "v.tar.zst"), []byte("vault"))
	retroWrite(t, filepath.Join(f.app, "run", "real", "retroarch"), nil)
	retroWrite(t, filepath.Join(f.root, "mnt", "mmc", "MUOS", "save", "file", "Snes9x", "jeu.srm"), []byte("save"))
	f.target = releasesign.TargetLinuxARM64
	f.reopenConsole()
	return f
}

// reopenConsole starts the operations as the Daemon of the console: Linux
// under the simulated card, the application folder, the system installer.
func (f *muosFixture) reopenConsole() {
	f.t.Helper()
	ops, err := daemon.New(daemon.Config{
		StateDir: f.stateDir, GOOS: "linux",
		Getenv: func(k string) string {
			return map[string]string{"SYNCSAVE_ROOTFS": f.root, "HOME": filepath.Join(f.root, "root")}[k]
		},
		Clock: &fakeClock{}, CatalogClock: f.clk, Processes: f.procs.list,
		ReleaseKeys: f.keys, DaemonVersion: f.version, Target: f.target,
		AppDir: f.appDir, Restart: func() { f.restarts.Add(1) }, HTTPClient: f.httpClient,
		WallClock: f.wall, NetworkUp: f.netUp, TrustedKeys: f.catKeys,
	})
	if err != nil {
		f.t.Fatal(err)
	}
	f.ops = ops
}

// muosRelease names the package of the console and the Daemon of linux-arm64.
func muosRelease(t *testing.T, version string, pkg []byte) release {
	t.Helper()
	r := release{manifest: releasesign.Manifest{Format: releasesign.ManifestFormat, Version: version}, files: map[string][]byte{}}
	add := func(kind, name string, data []byte) {
		r.manifest.Files = append(r.manifest.Files, fileOf(kind, releasesign.TargetLinuxARM64, name, data))
		r.files[name] = data
	}
	add(releasesign.KindMuOS, "SyncSave-"+version+"-arm64.muxzip", pkg)
	add(releasesign.KindDaemon, "syncsave-"+version+"-linux-arm64", arm64ELF("daemon alone "+version))
	return r
}

// snapshot reads every file under root, by relative path.
func snapshotTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		out[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// kept are the files an update never writes (INV-3): the state folder of
// the Daemon (its updates folder aside), and on the card the state and run
// folders of the package, syncsave.conf and the save folders.
func (f *muosFixture) kept() map[string]string {
	f.t.Helper()
	out := map[string]string{}
	for k, v := range snapshotTree(f.t, f.stateDir) {
		if !strings.HasPrefix(k, daemon.UpdatesDir+"/") {
			out["statedir/"+k] = v
		}
	}
	for k, v := range snapshotTree(f.t, f.root) {
		if strings.Contains(k, "/SyncSave/state/") || strings.Contains(k, "/SyncSave/run/") ||
			strings.HasSuffix(k, "/syncsave.conf") || strings.Contains(k, "/MUOS/save/") {
			out[k] = v
		}
	}
	return out
}

func (f *muosFixture) card() map[string]string { return snapshotTree(f.t, f.root) }

func (f *muosFixture) packageFileCalls(r release) int {
	n := 0
	for name := range r.files {
		n += f.svc.Calls(http.MethodGet, "/v1/releases/files/"+name)
	}
	return n
}

func (f *muosFixture) manifestCalls() int {
	return f.svc.Calls(http.MethodGet, "/v1/releases/manifest")
}

func (f *muosFixture) tick() {
	f.t.Helper()
	if err := f.ops.UpdateTick(context.Background()); err != nil {
		f.t.Fatalf("UpdateTick: %v", err)
	}
}

// E06-REQ-68, E06-REQ-70, INV-3: a signed manifest of a newer version: the
// package is verified, then its files replace those of the application
// folder; the state, run/, syncsave.conf and the saves stay byte for byte;
// the old binary is kept as syncsave.old; the Daemon restarts.
func TestMuOSUpdateInstallsANewerPackage(t *testing.T) {
	f := newMuOSFixture(t)
	newBin := arm64ELF("daemon 0.3.0")
	r := muosRelease(t, "0.3.0", muosPackage(t, "0.3.0", newBin))
	f.publish(r)
	before := f.kept()

	res := f.apply()
	f.want(res, daemon.UpdateInstalled, "", "0.3.0")
	if res.Kind != releasesign.KindMuOS || res.Target != releasesign.TargetLinuxARM64 || !res.RestartRequired {
		t.Errorf("apply = %+v", res)
	}
	if f.restarts.Load() != 1 {
		t.Errorf("%d restarts, want 1", f.restarts.Load())
	}
	if after := f.kept(); !maps.Equal(before, after) {
		t.Errorf("an update changed files it must not touch:\nbefore %v\nafter  %v", before, after)
	}
	got, err := os.ReadFile(filepath.Join(f.app, "syncsave"))
	if err != nil || !bytes.Equal(got, newBin) {
		t.Errorf("the binary is not the new one (%v)", err)
	}
	if v, _ := os.ReadFile(filepath.Join(f.app, "VERSION")); string(v) != "0.3.0\n" {
		t.Errorf("VERSION = %q", v)
	}
	if old, _ := os.ReadFile(filepath.Join(f.app, muos.OldBinary)); !bytes.Equal(old, f.oldBin) {
		t.Error("syncsave.old is not the old binary")
	}
	for _, s := range []string{"mux_launch.sh", "hooks/retroarch-wrapper.sh"} {
		if data, _ := os.ReadFile(filepath.Join(f.app, filepath.FromSlash(s))); strings.Contains(string(data), "0.2.0") {
			t.Errorf("%s is the old script", s)
		}
	}
	if f.failure() != nil {
		t.Errorf("update_failure after an install: %+v", f.failure())
	}
	if left := f.updatesLeft(); len(left) != 0 {
		t.Errorf("the updates folder keeps %v", left)
	}
}

// E06-REQ-69, INV-9: a manifest changed by one byte is refused before any
// download; the files in place stay; the refusal is kept for the status
// (shown by the home screen of the console).
func TestMuOSUpdateRefusesABadSignature(t *testing.T) {
	f := newMuOSFixture(t)
	r := muosRelease(t, "0.3.0", muosPackage(t, "0.3.0", arm64ELF("daemon 0.3.0")))
	env := signRelease(t, r.manifest, f.priv)
	f.svc.SetRelease(tamperEnvelope(t, env, func(m, s []byte) ([]byte, []byte) {
		s[len(s)-1] ^= 1
		return m, s
	}), r.files)
	before := f.card()

	f.want(f.apply(), daemon.UpdateRefused, releasesign.CodeInvalidSignature, "")
	if n := f.packageFileCalls(r); n != 0 {
		t.Errorf("%d downloads after a bad signature", n)
	}
	if !maps.Equal(before, f.card()) {
		t.Error("the files in place changed")
	}
	if fl := f.failure(); fl == nil || fl.Code != releasesign.CodeInvalidSignature {
		t.Errorf("update_failure = %+v", fl)
	}
	if f.restarts.Load() != 0 {
		t.Error("a refused update restarted the Daemon")
	}
}

// E06-REQ-69: a package changed by one byte is refused by its SHA-256; the
// partial file is removed; the files in place stay.
func TestMuOSUpdateRefusesAModifiedPackage(t *testing.T) {
	f := newMuOSFixture(t)
	pkg := muosPackage(t, "0.3.0", arm64ELF("daemon 0.3.0"))
	r := muosRelease(t, "0.3.0", pkg)
	env := signRelease(t, r.manifest, f.priv)
	changed := maps.Clone(r.files)
	bad := bytes.Clone(pkg)
	bad[len(bad)/2] ^= 1
	changed[r.name(releasesign.KindMuOS, releasesign.TargetLinuxARM64)] = bad
	f.svc.SetRelease(env, changed)
	before := f.card()

	f.want(f.apply(), daemon.UpdateRefused, releasesign.CodeDigestMismatch, "0.3.0")
	if left := f.updatesLeft(); len(left) != 0 {
		t.Errorf("a refused package stays: %v", left)
	}
	if !maps.Equal(before, f.card()) {
		t.Error("the files in place changed")
	}
	if fl := f.failure(); fl == nil || fl.Code != releasesign.CodeDigestMismatch {
		t.Errorf("update_failure = %+v", fl)
	}
}

// zipEntries writes a zip of the given entries.
func zipEntries(t *testing.T, files []muos.File) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, file := range files {
		h := &zip.FileHeader{Name: file.Name, Method: zip.Deflate}
		h.SetMode(file.Mode)
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(file.Data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// E06-REQ-69: a signed package without the binary, with another VERSION,
// with a malformed entry or with a binary that is not for arm64 is refused
// (update_invalid_package); no file is written.
func TestMuOSUpdateRefusesAnIncompletePackage(t *testing.T) {
	good, err := muos.Files(muos.Options{Binary: arm64ELF("daemon 0.3.0"), Version: "0.3.0", ServerURL: "https://saves.example.net"})
	if err != nil {
		t.Fatal(err)
	}
	edit := func(f func([]muos.File) []muos.File) []byte {
		return zipEntries(t, f(append([]muos.File(nil), good...)))
	}
	cases := map[string][]byte{
		"no binary": edit(func(files []muos.File) []muos.File {
			var out []muos.File
			for _, file := range files {
				if file.Name != muos.AppDir+"/syncsave" {
					out = append(out, file)
				}
			}
			return out
		}),
		"other VERSION": edit(func(files []muos.File) []muos.File {
			for i := range files {
				if files[i].Name == muos.AppDir+"/VERSION" {
					files[i].Data = []byte("0.9.0\n")
				}
			}
			return files
		}),
		"entry climbing up": edit(func(files []muos.File) []muos.File {
			return append(files, muos.File{Name: muos.AppDir + "/../state.json", Mode: 0o644, Data: []byte("{}")})
		}),
		"binary for x86-64": edit(func(files []muos.File) []muos.File {
			for i := range files {
				if files[i].Name == muos.AppDir+"/syncsave" {
					files[i].Data = elfOf(62, "daemon 0.3.0")
				}
			}
			return files
		}),
	}
	for name, pkg := range cases {
		f := newMuOSFixture(t)
		f.publish(muosRelease(t, "0.3.0", pkg))
		before := f.card()
		f.want(f.apply(), daemon.UpdateRefused, daemon.CodeUpdateInvalidPackage, "0.3.0")
		if !maps.Equal(before, f.card()) {
			t.Errorf("%s: files written", name)
		}
		if fl := f.failure(); fl == nil || fl.Code != daemon.CodeUpdateInvalidPackage {
			t.Errorf("%s: update_failure = %+v", name, fl)
		}
		if f.restarts.Load() != 0 {
			t.Errorf("%s: restarted", name)
		}
	}
}

// The Daemon of a console installs the package of a later version whose list
// of files changed: one file less, which stays in place, and one more, which
// is never written.
func TestMuOSUpdateTakesAPackageOfTheFuture(t *testing.T) {
	const gone, added = muos.AppDir + "/hooks/halt-wrapper.sh", muos.AppDir + "/hooks/other-wrapper.sh"
	files, err := muos.Files(muos.Options{Binary: arm64ELF("daemon 0.3.0"), Version: "0.3.0", ServerURL: "https://saves.example.net"})
	if err != nil {
		t.Fatal(err)
	}
	files = slices.DeleteFunc(files, func(f muos.File) bool { return f.Name == gone })
	files = append(files, muos.File{Name: added, Mode: 0o755, Data: []byte("#!/bin/sh")})
	f := newMuOSFixture(t)
	f.publish(muosRelease(t, "0.3.0", zipEntries(t, files)))
	before := f.card()

	f.want(f.apply(), daemon.UpdateInstalled, "", "0.3.0")
	after := f.card()
	if before[gone] == "" || after[gone] != before[gone] {
		t.Error("the file the package does not hold was not left in place")
	}
	if _, ok := after[added]; ok {
		t.Error("an unknown entry was written")
	}
	if after[muos.AppDir+"/syncsave"] != string(arm64ELF("daemon 0.3.0")) {
		t.Error("the binary is not the new one")
	}
	if n := f.restarts.Load(); n != 1 {
		t.Errorf("%d restarts, want 1", n)
	}
}

// E06-REQ-69, INV-16: a signed manifest of an older version is refused.
func TestMuOSUpdateRefusesADowngrade(t *testing.T) {
	f := newMuOSFixture(t)
	f.publish(muosRelease(t, "0.1.0", muosPackage(t, "0.1.0", arm64ELF("daemon 0.1.0"))))
	before := f.card()
	f.want(f.apply(), daemon.UpdateRefused, daemon.CodeUpdateDowngrade, "0.1.0")
	if !maps.Equal(before, f.card()) {
		t.Error("the files in place changed")
	}
}

// E06-REQ-72: a manifest signed by a key of the catalogue, absent from the
// distribution keys, is refused.
func TestMuOSUpdateRefusesTheCatalogueKey(t *testing.T) {
	f := newMuOSFixture(t)
	catPub, catPriv := newReleaseKey(t)
	f.catKeys = catalogsign.NewKeySet(catPub)
	f.reopenConsole()
	r := muosRelease(t, "0.3.0", muosPackage(t, "0.3.0", arm64ELF("daemon 0.3.0")))
	f.svc.SetRelease(signRelease(t, r.manifest, catPriv), r.files)
	f.want(f.apply(), daemon.UpdateRefused, releasesign.CodeUntrustedKey, "")
	if n := f.packageFileCalls(r); n != 0 {
		t.Errorf("%d downloads", n)
	}
}

// INV-16: a console whose clock reads 1970 installs a valid signed
// manifest: no date takes part in the check.
func TestMuOSUpdateIgnoresTheWallClock(t *testing.T) {
	f := newMuOSFixture(t)
	f.wall = func() time.Time { return time.Unix(0, 0) }
	f.reopenConsole()
	f.publish(muosRelease(t, "0.3.0", muosPackage(t, "0.3.0", arm64ELF("daemon 0.3.0"))))
	f.want(f.apply(), daemon.UpdateInstalled, "", "0.3.0")
}

// E06-REQ-71: while RetroArch runs, nothing is downloaded nor installed;
// the update is postponed, then installed by the first UpdateTick without
// a game. A process list that cannot be read counts as a game running.
func TestMuOSUpdatePostponedWhileAGameRuns(t *testing.T) {
	f := newMuOSFixture(t)
	r := muosRelease(t, "0.3.0", muosPackage(t, "0.3.0", arm64ELF("daemon 0.3.0")))
	f.publish(r)
	before := f.card()

	f.procs.set("retroarch")
	f.want(f.apply(), daemon.UpdatePostponed, daemon.CodeUpdateGameRunning, "0.3.0")
	f.tick()
	f.tick()
	if n := f.packageFileCalls(r); n != 0 {
		t.Errorf("%d downloads while a game runs", n)
	}
	if !maps.Equal(before, f.card()) || f.restarts.Load() != 0 {
		t.Fatal("something was installed while a game runs")
	}
	if f.failure() != nil {
		t.Errorf("a postponement is shown as a refusal: %+v", f.failure())
	}

	f.procs.fail(errors.New("unreadable"))
	f.want(f.apply(), daemon.UpdatePostponed, daemon.CodeUpdateGameRunning, "0.3.0")
	f.procs.fail(nil)

	// The game is closed: the next tick installs.
	f.procs.set()
	f.tick()
	if f.restarts.Load() != 1 {
		t.Fatalf("%d restarts after the game closed, want 1", f.restarts.Load())
	}
	if v, _ := os.ReadFile(filepath.Join(f.app, "VERSION")); string(v) != "0.3.0\n" {
		t.Errorf("VERSION = %q after the game closed", v)
	}
}

// Cadence: UpdateTick checks at its first call, then after 24 h of the
// monotonic clock whatever the outcome (a Service out of reach
// included), never while the network is down, and never for a Daemon that
// is not the one of a package.
func TestMuOSUpdateTickCadence(t *testing.T) {
	f := newMuOSFixture(t)
	f.svc.SetRelease(nil, nil)
	up := true
	f.netUp = func() bool { return up }
	f.reopenConsole()

	f.tick()
	if n := f.manifestCalls(); n != 1 {
		t.Fatalf("first tick: %d manifest requests, want 1", n)
	}
	f.clk.advance(23 * time.Hour)
	f.tick()
	if n := f.manifestCalls(); n != 1 {
		t.Fatalf("before 24 h: %d manifest requests", n)
	}
	f.clk.advance(time.Hour)
	up = false
	f.tick()
	if n := f.manifestCalls(); n != 1 {
		t.Fatalf("network down: %d manifest requests", n)
	}
	up = true
	f.tick()
	if n := f.manifestCalls(); n != 2 {
		t.Fatalf("after 24 h: %d manifest requests, want 2", n)
	}

	// Out of reach: at most once a day all the same.
	f.svc.Down()
	f.clk.advance(24 * time.Hour)
	f.tick()
	if fl := f.failure(); fl == nil || fl.Code != daemon.CodeUpdateUnreachable {
		t.Fatalf("update_failure = %+v", fl)
	}
	f.svc.Up()
	f.clk.advance(time.Hour)
	calls := f.manifestCalls()
	f.tick()
	if f.manifestCalls() != calls {
		t.Fatal("checked again 1 h after a Service out of reach")
	}
	f.clk.advance(23 * time.Hour)
	f.tick()
	if f.manifestCalls() != calls+1 {
		t.Fatal("not checked again 24 h after a Service out of reach")
	}

	// A Daemon without an application folder updates when asked only.
	f.appDir = ""
	f.reopenConsole()
	calls = f.manifestCalls()
	f.tick()
	if f.manifestCalls() != calls {
		t.Error("the Daemon alone checked by itself")
	}
}
