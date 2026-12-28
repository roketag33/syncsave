package version

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/roketag33/syncsave/internal/core/savefs"
)

// Synthetic contents of .srm files (story 3.5): raw, RetroArch RZIP
// (deflate) and a Zstandard frame. They are fake: only their first bytes
// look like the real formats, which BuildFile never decodes (AD-10).
var (
	rawSRM  = []byte("battery save of an invented game")
	rzipSRM = append([]byte("#RZIPv\x01#"), []byte{0x00, 0x00, 0x01, 0x00, 0x78, 0x9c, 0x01, 0x02, 0x03}...)
	zstdSRM = []byte{0x28, 0xb5, 0x2f, 0xfd, 0x24, 0x04, 0x21, 0x00, 0x00, 0x61, 0x62, 0x63, 0x64}
)

// E03-REQ-40, E03-REQ-43: a Save of one file is listed under its canonical
// name, whatever its name on the device; two names of the same content give
// the same Version.
func TestBuildFileCanonicalName(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(a, "Invented Game (USA).srm"), rawSRM, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(b, "invented-game.srm"), rawSRM, 0o644); err != nil {
		t.Fatal(err)
	}
	// Neighbours of the save never enter its Version.
	writeFiles(t, a, map[string]string{
		"Invented Game (USA).sfc":        "rom",
		"Invented Game (USA).state":      "state",
		"Invented Game (USA).state.auto": "state",
		"other.srm":                      "another game",
	})
	ma, err := BuildFile(a, "Invented Game (USA).srm", FileName)
	if err != nil {
		t.Fatal(err)
	}
	mb, err := BuildFile(b, "invented-game.srm", FileName)
	if err != nil {
		t.Fatal(err)
	}
	if len(ma.Files) != 1 || ma.Files[0].Path != FileName || ma.Files[0].Size != int64(len(rawSRM)) || ma.Files[0].SHA256 != digest(string(rawSRM)) {
		t.Fatalf("manifest = %+v", ma.Files)
	}
	ida, _ := ma.ID()
	idb, _ := mb.ID()
	if ida == "" || ida != idb {
		t.Errorf("ids %q and %q, want the same", ida, idb)
	}
	if ma.Excluded() != 0 {
		t.Errorf("excluded = %d: neighbours are not counted", ma.Excluded())
	}
}

func TestBuildFileAbsentOrInvalid(t *testing.T) {
	dir := t.TempDir()
	m, err := BuildFile(dir, "absent.srm", FileName)
	if err != nil || len(m.Files) != 0 {
		t.Errorf("absent file: %+v, %v", m, err)
	}
	if _, err := BuildFile(filepath.Join(dir, "no-folder"), "x.srm", FileName); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("absent folder: %v, want ErrNotExist", err)
	}
	for _, file := range []string{"", "..", "sub/x.srm", "."} {
		if _, err := BuildFile(dir, file, FileName); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("file %q: %v, want ErrInvalidPath", file, err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "folder.srm"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildFile(dir, "folder.srm", FileName); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("a folder: %v, want ErrInvalidPath", err)
	}
	// Story 3.7: a file of no byte holds no save.
	writeFiles(t, dir, map[string]string{"empty.sav": ""})
	if m, err = BuildFile(dir, "empty.sav", FileName); err != nil || len(m.Files) != 0 || m.Excluded() != 0 {
		t.Errorf("empty file: %+v, %v", m, err)
	}
	// INV-2: a denied name is counted and never opened.
	writeFiles(t, dir, map[string]string{"game.state": "state"})
	m, err = BuildFile(dir, "game.state", FileName)
	if err != nil || len(m.Files) != 0 || m.Excluded() != 1 {
		t.Errorf("denied file: %+v, excluded %d, %v", m.Files, m.Excluded(), err)
	}
}

func TestBuildFileRefusesALink(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.srm")
	if err := os.WriteFile(outside, rawSRM, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "link.srm")); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	if _, err := BuildFile(dir, "link.srm", FileName); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("link: %v, want ErrInvalidPath", err)
	}
}

// Follow-up review of story 3.5: a file replaced by another between its
// Lstat and its opening is not hashed (os.SameFile).
func TestHashSameFileRefusesAReplacedFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "game.srm")
	if err := os.WriteFile(p, rawSRM, 0o644); err != nil {
		t.Fatal(err)
	}
	seen, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	// The identity of the file seen is read now (Windows reads it lazily).
	os.SameFile(seen, seen)
	if _, size, err := hashSameFile(savefs.Host{}, p, seen); err != nil || size != int64(len(rawSRM)) {
		t.Fatalf("same file: %d, %v", size, err)
	}
	other := filepath.Join(dir, "other.srm")
	if err := os.WriteFile(other, rzipSRM, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(other, p); err != nil {
		t.Fatal(err)
	}
	if _, _, err := hashSameFile(savefs.Host{}, p, seen); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("replaced file: %v, want ErrInvalidPath", err)
	}
}

// E03-REQ-43, AD-10: raw, RZIP and Zstandard .srm files go through an
// archive byte for byte, under the canonical name.
func TestBuildFileArchiveRoundTrip(t *testing.T) {
	for name, content := range map[string][]byte{"raw": rawSRM, "rzip": rzipSRM, "zstd": zstdSRM} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "Invented Game (Europe).srm"), content, 0o644); err != nil {
			t.Fatal(err)
		}
		m, err := BuildFile(dir, "Invented Game (Europe).srm", FileName)
		if err != nil {
			t.Fatal(err)
		}
		id, err := m.ID()
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := WriteArchive(&buf, dir, m); err != nil {
			t.Fatalf("%s: WriteArchive: %v", name, err)
		}
		dst := filepath.Join(t.TempDir(), "out")
		info, err := Extract(bytes.NewReader(buf.Bytes()), id, 1<<20, dst)
		if err != nil || info.FileCount != 1 {
			t.Fatalf("%s: Extract: %+v, %v", name, info, err)
		}
		entries, err := os.ReadDir(dst)
		if err != nil || len(entries) != 1 || entries[0].Name() != FileName {
			t.Fatalf("%s: extracted %v, %v", name, entries, err)
		}
		got, err := os.ReadFile(filepath.Join(dst, FileName))
		if err != nil || !bytes.Equal(got, content) {
			t.Errorf("%s: bytes changed: %x, %v", name, got, err)
		}
		// The archive is checked against the file again.
		if err := os.WriteFile(filepath.Join(dir, "Invented Game (Europe).srm"), []byte("changed"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := WriteArchive(&bytes.Buffer{}, dir, m); !errors.Is(err, ErrChanged) {
			t.Errorf("%s: changed file: %v, want ErrChanged", name, err)
		}
	}
}
