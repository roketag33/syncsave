package fsx

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/core/version"
)

// saveName is the name of the synthetic save file on this device; the
// Versions name it version.FileName.
const saveName = "Invented Game (USA).srm"

// fileArchive writes the archive of a Save of one file holding content and
// returns its path and id.
func fileArchive(t *testing.T, content string) (string, string) {
	t.Helper()
	src := t.TempDir()
	writeFiles(t, src, map[string]string{"invented-game.srm": content})
	m, err := version.BuildFile(src, "invented-game.srm", version.FileName)
	if err != nil {
		t.Fatal(err)
	}
	id, err := m.ID()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "v.tar.zst")
	if err := WriteArchiveFile(path, src, m); err != nil {
		t.Fatal(err)
	}
	return path, id
}

type fileFixture struct {
	dir, vault string
}

// newFileFixture makes a saves folder holding the save file and its
// neighbours: a ROM, a save state and the save of another game.
func newFileFixture(t *testing.T, content string) fileFixture {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "saves")
	writeFiles(t, dir, map[string]string{
		saveName:                    content,
		"Invented Game (USA).sfc":   "rom",
		"Invented Game (USA).state": "state",
		"Other Game (Europe).srm":   "other progress",
	})
	return fileFixture{dir: dir, vault: filepath.Join(t.TempDir(), "vault", "retroarch-snes9x", "retroarch", "x")}
}

func (f fileFixture) params(archive, target string, expect *string) FileParams {
	return FileParams{Dir: f.dir, File: saveName, Name: version.FileName, ArchivePath: archive, TargetID: target, ExpectID: expect, VaultDir: f.vault, MaxSize: 1 << 20}
}

func (f fileFixture) id(t *testing.T) string {
	t.Helper()
	_, id, err := currentFile(savefs.Host{}, f.dir, saveName, version.FileName)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// leftovers lists the siblings an ApplyFile may leave in dir.
func leftovers(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".syncsave-") {
			out = append(out, e.Name())
		}
	}
	return out
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// E03-REQ-38, INV-7: the received Version is written under the name of this
// device after the local one went to the vault; the neighbours stay.
func TestApplyFileWritesAndVaults(t *testing.T) {
	f := newFileFixture(t, "old progress")
	base := f.id(t)
	archive, target := fileArchive(t, "new progress")

	res, err := ApplyFile(f.params(archive, target, &base))
	if err != nil {
		t.Fatalf("ApplyFile: %v", err)
	}
	if !res.Written || res.Vaulted == "" {
		t.Fatalf("result = %+v", res)
	}
	if got := readFile(t, filepath.Join(f.dir, saveName)); got != "new progress" {
		t.Errorf("save file = %q", got)
	}
	if got := f.id(t); got != target {
		t.Errorf("file holds %s, want %s", got, target)
	}
	all := readAll(t, f.dir)
	if len(all) != 4 || all["Invented Game (USA).sfc"] != "rom" || all["Other Game (Europe).srm"] != "other progress" || all["Invented Game (USA).state"] != "state" {
		t.Errorf("folder = %v", all)
	}
	vf, err := os.Open(res.Vaulted)
	if err != nil {
		t.Fatal(err)
	}
	defer vf.Close()
	if _, err := version.VerifyArchive(vf, base, 1<<20); err != nil {
		t.Errorf("vault archive: %v", err)
	}
	if l := leftovers(t, f.dir); len(l) != 0 {
		t.Errorf("siblings left: %v", l)
	}
	again, err := ApplyFile(f.params(archive, target, &base))
	if err != nil || again.Written {
		t.Errorf("second ApplyFile = %+v, %v", again, err)
	}
}

// INV-3: a file that no longer holds its base is never replaced, and
// nothing goes to the vault.
func TestApplyFileNoOverwriteLocalChange(t *testing.T) {
	f := newFileFixture(t, "unsent progress")
	archive, target := fileArchive(t, "progress of another device")
	other := "sha256:" + strings.Repeat("0", 64)
	for name, expect := range map[string]*string{"other base": &other, "no base": nil} {
		if _, err := ApplyFile(f.params(archive, target, expect)); !errors.Is(err, ErrLocalChanged) {
			t.Errorf("%s: err = %v, want ErrLocalChanged", name, err)
		}
		if got := readFile(t, filepath.Join(f.dir, saveName)); got != "unsent progress" {
			t.Errorf("%s: save file = %q", name, got)
		}
	}
	if _, err := os.Stat(f.vault); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("vault written: %v", err)
	}
	if l := leftovers(t, f.dir); len(l) != 0 {
		t.Errorf("siblings left: %v", l)
	}
}

// A Version that is not one file named version.FileName is never written.
func TestApplyFileRefusesOtherVersions(t *testing.T) {
	f := newFileFixture(t, "old")
	base := f.id(t)
	for name, files := range map[string]map[string]string{
		"two files":   {version.FileName: "a", "extra.bin": "b"},
		"other name":  {"save.bin": "a"},
		"in a folder": {"sub/" + version.FileName: "a"},
	} {
		archive, target := archiveOf(t, files)
		if _, err := ApplyFile(f.params(archive, target, &base)); !errors.Is(err, ErrNotFileVersion) {
			t.Errorf("%s: err = %v, want ErrNotFileVersion", name, err)
		}
		if got := readFile(t, filepath.Join(f.dir, saveName)); got != "old" {
			t.Errorf("%s: save file = %q", name, got)
		}
		if l := leftovers(t, f.dir); len(l) != 0 {
			t.Errorf("%s: siblings left: %v", name, l)
		}
	}
}

func TestApplyFileEmulatorRunningAndAbsent(t *testing.T) {
	f := newFileFixture(t, "old")
	base := f.id(t)
	archive, target := fileArchive(t, "new")
	p := f.params(archive, target, &base)
	p.IsRunning = func() (bool, error) { return true, nil }
	if _, err := ApplyFile(p); !errors.Is(err, ErrEmulatorRunning) {
		t.Errorf("running: %v", err)
	}
	p.IsRunning = func() (bool, error) { return false, errors.New("no process list") }
	if _, err := ApplyFile(p); !errors.Is(err, ErrEmulatorRunning) {
		t.Errorf("unreadable process list: %v", err)
	}
	p = f.params(archive, target, &base)
	p.Dir = filepath.Join(f.dir, "absent")
	if _, err := ApplyFile(p); !errors.Is(err, ErrAbsent) {
		t.Errorf("absent folder: %v", err)
	}
	if got := readFile(t, filepath.Join(f.dir, saveName)); got != "old" {
		t.Errorf("save file = %q", got)
	}
	// No save file yet: the received Version is written.
	p = f.params(archive, target, nil)
	p.File = "Third Game (Japan).srm"
	if res, err := ApplyFile(p); err != nil || !res.Written || res.Vaulted != "" {
		t.Errorf("new file: %+v, %v", res, err)
	}
	if got := readFile(t, filepath.Join(f.dir, "Third Game (Japan).srm")); got != "new" {
		t.Errorf("new file = %q", got)
	}
}

// INV-3: a write between the last check and the move aside goes back in
// place; a file the emulator creates before the rename is never replaced.
func TestApplyFileChangeDuringTheWrite(t *testing.T) {
	f := newFileFixture(t, "old")
	base := f.id(t)
	archive, target := fileArchive(t, "new")
	save := filepath.Join(f.dir, saveName)

	testHookBeforeMoveAside = func() { writeFiles(t, f.dir, map[string]string{saveName: "played meanwhile"}) }
	t.Cleanup(func() { testHookBeforeMoveAside = nil })
	if _, err := ApplyFile(f.params(archive, target, &base)); !errors.Is(err, ErrLocalChanged) {
		t.Errorf("change before the move aside: %v", err)
	}
	testHookBeforeMoveAside = nil
	if got := readFile(t, save); got != "played meanwhile" {
		t.Errorf("save file = %q", got)
	}
	if l := leftovers(t, f.dir); len(l) != 0 {
		t.Errorf("siblings left: %v", l)
	}

	base = f.id(t)
	testHookBeforeRenameNew = func() { writeFiles(t, f.dir, map[string]string{saveName: "created by the emulator"}) }
	t.Cleanup(func() { testHookBeforeRenameNew = nil })
	if _, err := ApplyFile(f.params(archive, target, &base)); !errors.Is(err, ErrLocalChanged) {
		t.Errorf("file created before the rename: %v", err)
	}
	testHookBeforeRenameNew = nil
	if got := readFile(t, save); got != "created by the emulator" {
		t.Errorf("save file = %q", got)
	}
	// The old file stays aside until RecoverFile keeps it as an orphan.
	rec, err := RecoverFile(f.dir, saveName, version.FileName, target)
	if err != nil || rec.Restored || len(rec.Orphans) != 1 {
		t.Fatalf("RecoverFile = %+v, %v", rec, err)
	}
	if got := readFile(t, filepath.Join(f.dir, rec.Orphans[0])); got != "played meanwhile" {
		t.Errorf("orphan = %q", got)
	}
}

// INV-3: a crash leaves the old file aside; RecoverFile puts it back, or
// drops it once the file holds the Version the write brought, or keeps it.
func TestRecoverFile(t *testing.T) {
	_, target := fileArchive(t, "new")
	for name, c := range map[string]struct {
		present           string // content of the save file, "" when absent
		restored, orphans bool
	}{
		"absent: put back":        {"", true, false},
		"holds the target: drop":  {"new", false, false},
		"changed since: orphaned": {"other", false, true},
	} {
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			".syncsave-old-" + saveName + "-0123abcd":                 "old progress",
			".syncsave-new-" + saveName + "-4567/" + version.FileName: "new",
		})
		if c.present != "" {
			writeFiles(t, dir, map[string]string{saveName: c.present})
		}
		names, err := FileLeftovers(dir)
		if err != nil || !slices.Equal(names, []string{saveName}) {
			t.Errorf("%s: FileLeftovers = %v, %v", name, names, err)
		}
		rec, err := RecoverFile(dir, saveName, version.FileName, target)
		if err != nil || rec.Restored != c.restored || (len(rec.Orphans) == 1) != c.orphans {
			t.Errorf("%s: RecoverFile = %+v, %v", name, rec, err)
		}
		want := c.present
		if c.restored {
			want = "old progress"
		}
		if got := readFile(t, filepath.Join(dir, saveName)); got != want {
			t.Errorf("%s: save file = %q, want %q", name, got, want)
		}
		l := leftovers(t, dir)
		if c.orphans {
			if len(l) != 1 || !strings.HasPrefix(l[0], ".syncsave-orphan-"+saveName+"-") {
				t.Errorf("%s: siblings %v", name, l)
			}
		} else if len(l) != 0 {
			t.Errorf("%s: siblings left: %v", name, l)
		}
	}
}

// E03-REQ-47: EmuDeck links saves to another folder; the write happens in
// the target, and the link stays a link to the same target.
func TestApplyFileThroughALink(t *testing.T) {
	root := t.TempDir()
	targetDir := filepath.Join(root, "Emulation", "saves", "retroarch", "saves")
	writeFiles(t, targetDir, map[string]string{saveName: "old"})
	link := filepath.Join(root, "retroarch", "saves")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(targetDir, link); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	f := fileFixture{dir: link, vault: filepath.Join(t.TempDir(), "vault")}
	base := f.id(t)
	archive, target := fileArchive(t, "new")
	if res, err := ApplyFile(f.params(archive, target, &base)); err != nil || !res.Written {
		t.Fatalf("ApplyFile = %+v, %v", res, err)
	}
	if got := readFile(t, filepath.Join(targetDir, saveName)); got != "new" {
		t.Errorf("target file = %q", got)
	}
	info, err := os.Lstat(link)
	if err != nil || info.Mode()&fs.ModeSymlink == 0 {
		t.Fatalf("the link is gone: %v, %v", info, err)
	}
	if got, err := os.Readlink(link); err != nil || got != targetDir {
		t.Errorf("link points to %q, %v", got, err)
	}
	if l := leftovers(t, targetDir); len(l) != 0 {
		t.Errorf("siblings left: %v", l)
	}
}
