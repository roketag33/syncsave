package muos

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Story 6.4: the installation of a verified package on the console.

// elfBinary returns an ELF header of a 64-bit little-endian executable for
// the given machine (183: AArch64, 62: x86-64), followed by payload.
func elfBinary(machine uint16, payload string) []byte {
	h := make([]byte, 64)
	copy(h, "\x7fELF")
	h[4], h[5], h[6] = 2, 1, 1
	binary.LittleEndian.PutUint16(h[16:], 2)
	binary.LittleEndian.PutUint16(h[18:], machine)
	return append(h, payload...)
}

func arm64Binary(payload string) []byte { return elfBinary(183, payload) }

// packageOf builds a package of version with binary bin.
func packageOf(t *testing.T, version string, bin []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := Build(&buf, Options{Binary: bin, Version: version, ServerURL: "https://saves.example.net"}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// zipOf writes the given entries as a zip archive.
func zipOf(t *testing.T, files []File) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		h := &zip.FileHeader{Name: f.Name, Method: zip.Deflate}
		h.SetMode(f.Mode)
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(f.Data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// console is a simulated card: root holds MUOS/application/SyncSave (app),
// MUOS/init and a save folder.
type console struct {
	root, app string
	oldBin    []byte
	oldFiles  map[string][]byte // by archive name
}

// newConsole installs the package of version 0.2.0 by hand, as story 6.1
// does, then adds the state of a linked console that played: state.json,
// the vault, the queue, run/, an edited syncsave.conf and a save folder.
func newConsole(t *testing.T) *console {
	t.Helper()
	root := t.TempDir()
	c := &console{root: root, app: filepath.Join(root, filepath.FromSlash(AppDir)), oldBin: arm64Binary("daemon 0.2.0"), oldFiles: map[string][]byte{}}
	files, err := Files(Options{Binary: c.oldBin, Version: "0.2.0", ServerURL: "https://saves.example.net"})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		data := f.Data
		if strings.HasSuffix(f.Name, ".sh") {
			// The scripts of an older version differ from the new ones, so
			// that every file tells old from new.
			data = append(slices.Clone(data), "# version 0.2.0\n"...)
		}
		writeFile(t, filepath.Join(root, filepath.FromSlash(f.Name)), data, f.Mode)
		c.oldFiles[f.Name] = data
	}
	writeFile(t, filepath.Join(c.app, "syncsave.conf"), []byte("server_url=https://edited.example.net\n"), 0o644)
	c.oldFiles[AppDir+"/syncsave.conf"] = []byte("server_url=https://edited.example.net\n")
	writeFile(t, filepath.Join(c.app, "state", "state.json"), []byte(`{"device_id":"d1"}`), 0o600)
	writeFile(t, filepath.Join(c.app, "state", "vault", "v1.tar.zst"), []byte("vault"), 0o600)
	writeFile(t, filepath.Join(c.app, "state", "versions", "q1.tar.zst"), []byte("queued"), 0o600)
	writeFile(t, filepath.Join(c.app, "state", "daemon.log"), []byte("log\n"), 0o600)
	writeFile(t, filepath.Join(c.app, "run", "real", "retroarch"), nil, 0o644)
	writeFile(t, filepath.Join(root, "mnt", "sdcard", "saves", "game.srm"), []byte("save"), 0o644)
	return c
}

// writePackage writes data as the verified file of the updates folder.
func (c *console) writePackage(t *testing.T, data []byte) string {
	t.Helper()
	return writeFile(t, filepath.Join(c.app, "state", "updates", "SyncSave-arm64.muxzip"), data, 0o600)
}

// snapshot reads every file under root, by relative path.
func snapshot(t *testing.T, root string) map[string]string {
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

// untouched are the files an installation never writes (INV-3).
func untouched(snap map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range snap {
		if strings.Contains(k, "/state/") || strings.Contains(k, "/run/") || strings.HasSuffix(k, "/syncsave.conf") ||
			strings.HasPrefix(k, "mnt/sdcard/") {
			out[k] = v
		}
	}
	return out
}

func readFile(t *testing.T, p string) []byte {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// E06-REQ-70, INV-3: the files of the package are replaced; the state
// folder, run/, the edited syncsave.conf and the save folder stay byte for
// byte; the old binary is kept as syncsave.old; nothing is left behind.
func TestInstallReplacesThePackageFiles(t *testing.T) {
	c := newConsole(t)
	newBin := arm64Binary("daemon 0.3.0")
	pkg := c.writePackage(t, packageOf(t, "0.3.0", newBin))
	before := untouched(snapshot(t, c.root))

	if err := Install(c.app, pkg, "0.3.0"); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if after := untouched(snapshot(t, c.root)); !maps.Equal(before, after) {
		t.Errorf("files outside the package changed:\nbefore %v\nafter  %v", before, after)
	}
	newFiles, err := Files(Options{Binary: newBin, Version: "0.3.0", ServerURL: "https://saves.example.net"})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range newFiles {
		if strings.HasSuffix(f.Name, "/syncsave.conf") {
			continue
		}
		if got := readFile(t, filepath.Join(c.root, filepath.FromSlash(f.Name))); !bytes.Equal(got, f.Data) {
			t.Errorf("%s: not replaced", f.Name)
		}
	}
	if got := readFile(t, filepath.Join(c.app, OldBinary)); !bytes.Equal(got, c.oldBin) {
		t.Error("syncsave.old is not the old binary")
	}
	for p := range snapshot(t, c.root) {
		if strings.HasSuffix(p, newSuffix) || strings.HasSuffix(p, tmpSuffix) || strings.HasSuffix(p, Journal) {
			t.Errorf("left behind: %s", p)
		}
	}
}

// The same package installed again (a Daemon run from syncsave.old, or a
// check after a cut) keeps syncsave.old: the binary of the previous
// version, the only one known to run, is never replaced by the new one.
func TestInstallAgainKeepsThePreviousBinary(t *testing.T) {
	c := newConsole(t)
	newBin := arm64Binary("daemon 0.3.0")
	for range 2 {
		pkg := c.writePackage(t, packageOf(t, "0.3.0", newBin))
		if err := Install(c.app, pkg, "0.3.0"); err != nil {
			t.Fatalf("Install: %v", err)
		}
	}
	if got := readFile(t, filepath.Join(c.app, OldBinary)); !bytes.Equal(got, c.oldBin) {
		t.Errorf("syncsave.old = %q, want the binary of 0.2.0", got)
	}
	if got := readFile(t, filepath.Join(c.app, "syncsave")); !bytes.Equal(got, newBin) {
		t.Error("the binary is not the new one")
	}
}

// Pending tells a committed installation that a cut stopped, until Recover
// finishes it.
func TestPendingUntilRecover(t *testing.T) {
	c := newConsole(t)
	if Pending(c.app) {
		t.Fatal("pending without an installation")
	}
	pkg := c.writePackage(t, packageOf(t, "0.3.0", arm64Binary("daemon 0.3.0")))
	fault = func(s string) error {
		if s == "journal" {
			return errCut
		}
		return nil
	}
	t.Cleanup(func() { fault = nil })
	if err := Install(c.app, pkg, "0.3.0"); !errors.Is(err, errCut) {
		t.Fatalf("Install = %v", err)
	}
	fault = nil
	if !Pending(c.app) {
		t.Fatal("not pending after the commit point")
	}
	if err := Recover(c.app); err != nil {
		t.Fatal(err)
	}
	if Pending(c.app) {
		t.Error("pending after Recover")
	}
}

// A package installed on a console without syncsave.conf writes it.
func TestInstallWritesAMissingConfiguration(t *testing.T) {
	c := newConsole(t)
	if err := os.Remove(filepath.Join(c.app, "syncsave.conf")); err != nil {
		t.Fatal(err)
	}
	pkg := c.writePackage(t, packageOf(t, "0.3.0", arm64Binary("daemon 0.3.0")))
	if err := Install(c.app, pkg, "0.3.0"); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if got := string(readFile(t, filepath.Join(c.app, "syncsave.conf"))); !strings.Contains(got, "https://saves.example.net") {
		t.Errorf("syncsave.conf = %q", got)
	}
}

// Without the init folder of muOS, the boot hook is not written outside
// the application folder.
func TestInstallWithoutTheInitFolder(t *testing.T) {
	c := newConsole(t)
	if err := os.RemoveAll(filepath.Join(c.root, "mnt", "mmc", "MUOS", "init")); err != nil {
		t.Fatal(err)
	}
	pkg := c.writePackage(t, packageOf(t, "0.3.0", arm64Binary("daemon 0.3.0")))
	if err := Install(c.app, pkg, "0.3.0"); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if _, err := os.Stat(filepath.Join(c.root, filepath.FromSlash(InitScript))); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("boot hook written without its folder: %v", err)
	}
}

// E06-REQ-69: a package without the binary, with another VERSION, a
// malformed or repeated entry, or a binary that is not for arm64 is
// refused before anything is written.
func TestInstallRefusesAnInvalidPackage(t *testing.T) {
	good, err := Files(Options{Binary: arm64Binary("daemon 0.3.0"), Version: "0.3.0", ServerURL: "https://saves.example.net"})
	if err != nil {
		t.Fatal(err)
	}
	without := func(name string) []File {
		return slices.DeleteFunc(slices.Clone(good), func(f File) bool { return f.Name == name })
	}
	replace := func(name string, data []byte) []File {
		out := slices.Clone(good)
		for i := range out {
			if out[i].Name == name {
				out[i].Data = data
			}
		}
		return out
	}
	cases := map[string][]byte{
		"no binary":         zipOf(t, without(AppDir+"/syncsave")),
		"no VERSION":        zipOf(t, without(AppDir+"/VERSION")),
		"other VERSION":     zipOf(t, replace(AppDir+"/VERSION", []byte("0.4.0\n"))),
		"repeated entry":    zipOf(t, append(slices.Clone(good), good[0])),
		"binary for x86-64": zipOf(t, replace(AppDir+"/syncsave", elfBinary(62, "daemon"))),
		"binary not ELF":    zipOf(t, replace(AppDir+"/syncsave", []byte("#!/bin/sh\necho hi\n"))),
		"empty binary":      zipOf(t, replace(AppDir+"/syncsave", []byte{})),
		"not a zip":         []byte("not a zip archive"),
		"folder entry":      zipOf(t, append(slices.Clone(good), File{Name: AppDir + "/hooks/", Mode: fs.ModeDir | 0o755})),
		"path climbing up":  zipOf(t, append(slices.Clone(good), File{Name: AppDir + "/../../../../state.json", Mode: 0o644, Data: []byte("{}")})),
		"symbolic link": zipOf(t, append(without(AppDir+"/mux_launch.sh"),
			File{Name: AppDir + "/mux_launch.sh", Mode: fs.ModeSymlink | 0o777, Data: []byte("../../../../etc/passwd")})),
	}
	for name, data := range cases {
		c := newConsole(t)
		pkg := c.writePackage(t, data)
		before := snapshot(t, c.root)
		err := Install(c.app, pkg, "0.3.0")
		if !errors.Is(err, ErrInvalidPackage) {
			t.Errorf("%s: Install = %v, want ErrInvalidPackage", name, err)
		}
		if after := snapshot(t, c.root); !maps.Equal(before, after) {
			t.Errorf("%s: files written", name)
		}
	}
}

func TestCheckBinary(t *testing.T) {
	if err := CheckBinary(arm64Binary("x")); err != nil {
		t.Errorf("arm64 binary refused: %v", err)
	}
	pie := arm64Binary("x")
	binary.LittleEndian.PutUint16(pie[16:], 3)
	if err := CheckBinary(pie); err != nil {
		t.Errorf("position-independent arm64 binary refused: %v", err)
	}
	obj := arm64Binary("x")
	binary.LittleEndian.PutUint16(obj[16:], 1)
	b32 := arm64Binary("x")
	b32[4] = 1
	for name, data := range map[string][]byte{"x86-64": elfBinary(62, "x"), "object": obj, "32-bit": b32, "short": arm64Binary("")[:63]} {
		if err := CheckBinary(data); !errors.Is(err, ErrInvalidPackage) {
			t.Errorf("%s: CheckBinary = %v", name, err)
		}
	}
}

var errCut = errors.New("power cut")

// Coupure: an installation stopped after each step (each .new, the copy to
// syncsave.old, the journal, each rename), then Recover, leaves every file
// of the package old or every file new, the binary whole; after the
// journal, the new version. Recover run twice changes nothing more.
func TestInstallCutAtEveryStepThenRecover(t *testing.T) {
	newBin := arm64Binary("daemon 0.3.0")
	newFiles, err := Files(Options{Binary: newBin, Version: "0.3.0", ServerURL: "https://saves.example.net"})
	if err != nil {
		t.Fatal(err)
	}
	newData := map[string][]byte{}
	for _, f := range newFiles {
		newData[f.Name] = f.Data
	}

	var steps []string
	fault = func(s string) error { steps = append(steps, s); return nil }
	{
		c := newConsole(t)
		if err := Install(c.app, c.writePackage(t, packageOf(t, "0.3.0", newBin)), "0.3.0"); err != nil {
			fault = nil
			t.Fatalf("Install: %v", err)
		}
	}
	fault = nil
	t.Cleanup(func() { fault = nil })
	if len(steps) < 10 || !slices.Contains(steps, "old") || !slices.Contains(steps, "journal") || steps[len(steps)-1] != "rename:syncsave" {
		t.Fatalf("steps %q", steps)
	}
	committed := false
	for _, cut := range steps {
		if cut == "journal" {
			committed = true
		}
		c := newConsole(t)
		pkg := c.writePackage(t, packageOf(t, "0.3.0", newBin))
		before := untouched(snapshot(t, c.root))
		fault = func(s string) error {
			if s == cut {
				return errCut
			}
			return nil
		}
		err := Install(c.app, pkg, "0.3.0")
		fault = nil
		if !errors.Is(err, errCut) {
			t.Fatalf("cut after %s: Install = %v", cut, err)
		}
		for range 2 {
			if err := Recover(c.app); err != nil {
				t.Fatalf("cut after %s: Recover = %v", cut, err)
			}
		}
		old, fresh := 0, 0
		for name, oldData := range c.oldFiles {
			if strings.HasSuffix(name, "/syncsave.conf") {
				continue
			}
			got := readFile(t, filepath.Join(c.root, filepath.FromSlash(name)))
			switch {
			case bytes.Equal(got, oldData):
				old++
			case bytes.Equal(got, newData[name]):
				fresh++
			default:
				t.Errorf("cut after %s: %s is neither old nor new", cut, name)
			}
		}
		if old != 0 && fresh != 0 {
			t.Errorf("cut after %s: %d old files and %d new ones", cut, old, fresh)
		}
		// The step after the journal, renames included, commit the new
		// version; the steps before it keep the old one.
		if committed && old != 0 || !committed && fresh != 0 {
			t.Errorf("cut after %s: %d old files, %d new ones (committed %v)", cut, old, fresh, committed)
		}
		if after := untouched(snapshot(t, c.root)); !maps.Equal(before, after) {
			t.Errorf("cut after %s: files outside the package changed", cut)
		}
		for p := range snapshot(t, c.root) {
			if strings.HasSuffix(p, newSuffix) || strings.HasSuffix(p, tmpSuffix) || strings.HasSuffix(p, Journal) {
				t.Errorf("cut after %s: left behind %s", cut, p)
			}
		}
	}
}

// A journal that names a file outside the package is not followed.
func TestRecoverFollowsOnlyTheFilesOfThePackage(t *testing.T) {
	c := newConsole(t)
	writeFile(t, filepath.Join(c.app, "state", "state.json.new"), []byte("other"), 0o600)
	writeFile(t, filepath.Join(c.app, Journal), []byte("state/state.json\n../../../../etc/passwd\n"), 0o644)
	if err := Recover(c.app); err != nil {
		t.Fatalf("Recover: %v", err)
	}
	if got := string(readFile(t, filepath.Join(c.app, "state", "state.json"))); got != `{"device_id":"d1"}` {
		t.Errorf("state.json = %q", got)
	}
	if _, err := os.Stat(filepath.Join(c.app, Journal)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("journal kept: %v", err)
	}
}

// Coupure (sh): with the binary missing or empty and syncsave.old present,
// the launcher and the boot hook put the old binary back before they start
// the Daemon; without syncsave.old nothing changes.
func TestScriptsPutTheOldBinaryBack(t *testing.T) {
	sh := posixShell(t)
	oldScript := []byte("#!/bin/sh\necho \"old $*\" >> \"$SYNCSAVE_APP_DIR/calls.log\"\n")
	for _, missing := range []string{"absent", "empty"} {
		t.Run("mux_launch "+missing, func(t *testing.T) {
			app := filepath.Join(t.TempDir(), "SyncSave")
			script := writeFile(t, filepath.Join(app, "mux_launch.sh"), []byte(lf(string(muxLaunch))), 0o755)
			writeFile(t, filepath.Join(app, OldBinary), oldScript, 0o755)
			if missing == "empty" {
				writeFile(t, filepath.Join(app, "syncsave"), nil, 0o755)
			}
			cmd := exec.Command(sh, script)
			cmd.Env = append(os.Environ(), "SYNCSAVE_APP_DIR=")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("mux_launch.sh: %v\n%s", err, out)
			}
			if got := waitLines(filepath.Join(app, "calls.log"), 2); len(got) != 2 {
				t.Errorf("calls %q, want the daemon and the console run by the old binary", got)
			}
			if got := readFile(t, filepath.Join(app, "syncsave")); !bytes.Equal(got, oldScript) {
				t.Errorf("syncsave = %q", got)
			}
		})
		t.Run("init "+missing, func(t *testing.T) {
			root := t.TempDir()
			app := filepath.Join(root, "SyncSave")
			fakeBin := filepath.Join(root, "fakebin")
			writeFile(t, filepath.Join(app, OldBinary), oldScript, 0o755)
			if missing == "empty" {
				writeFile(t, filepath.Join(app, "syncsave"), nil, 0o755)
			}
			writeFile(t, filepath.Join(app, "syncsave.conf"), []byte("retroarch_bin="+filepath.Join(root, "absent")+"\n"), 0o644)
			writeFile(t, filepath.Join(fakeBin, "mount"), []byte("#!/bin/sh\nexit 0\n"), 0o755)
			script := writeFile(t, filepath.Join(root, "init", "syncsave-init.sh"), []byte(lf(string(initScript))), 0o755)
			cmd := exec.Command(sh, script)
			cmd.Env = append(os.Environ(), "PATH="+fakeBin+":"+os.Getenv("PATH"), "SYNCSAVE_APP_DIR="+app)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("init script: %v\n%s", err, out)
			}
			if got := waitLines(filepath.Join(app, "calls.log"), 1); strings.Join(got, "|") != "old daemon --if-enrolled" {
				t.Errorf("calls %q, want the daemon run by the old binary", got)
			}
		})
	}
	t.Run("nothing to put back", func(t *testing.T) {
		app := filepath.Join(t.TempDir(), "SyncSave")
		script := writeFile(t, filepath.Join(app, "mux_launch.sh"), []byte(lf(string(muxLaunch))), 0o755)
		cmd := exec.Command(sh, script)
		cmd.Env = append(os.Environ(), "SYNCSAVE_APP_DIR=")
		_ = cmd.Run()
		// The daemon the script starts behind itself says that it is missing:
		// until then, it still writes in the folder this test removes.
		if got := waitLines(filepath.Join(app, "state", "daemon.log"), 1); len(got) == 0 {
			t.Error("the journal does not say that the binary is missing")
		}
		if _, err := os.Stat(filepath.Join(app, "syncsave")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("a binary appeared: %v", err)
		}
	})
}
