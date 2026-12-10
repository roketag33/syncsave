package romhash

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeZip writes a .zip archive with the given entries, in order.
func writeZip(t *testing.T, p string, entries [][2]string) {
	t.Helper()
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for _, e := range entries {
		w, err := zw.Create(e[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(e[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// Follow-up review of story 3.5 (H1): the only ROM of a .zip archive is
// hashed as the same ROM out of the archive; several ROMs, none, an unsafe
// entry name or a .7z are not found.
func TestZipEntry(t *testing.T) {
	dir := t.TempDir()
	exts := []string{".sfc", ".smc"}
	one := filepath.Join(dir, "one.zip")
	game := strings.Repeat("invented game ", MinBytes/8)
	writeZip(t, one, [][2]string{{"readme.txt", "notes"}, {"Game (USA).sfc", game}})
	entry, err := ZipEntry(one, exts, "")
	if err != nil || entry != "Game (USA).sfc" {
		t.Fatalf("ZipEntry = %q, %v", entry, err)
	}
	if _, err := ZipEntry(one, exts, "Game (USA).sfc"); err != nil {
		t.Errorf("named entry: %v", err)
	}
	if _, err := ZipEntry(one, exts, "Other.sfc"); !errors.Is(err, ErrNoEntry) {
		t.Errorf("another named entry: %v", err)
	}
	got, err := File(RulePlain, ArchivePath(one, entry))
	if want := md5Hex([]byte(game)); err != nil || got != want {
		t.Errorf("File in the archive = %s, %v; want %s", got, err, want)
	}
	if a, e, ok := SplitArchive(ArchivePath(one, entry)); !ok || a != one || e != entry {
		t.Errorf("SplitArchive = %q, %q, %v", a, e, ok)
	}

	two := filepath.Join(dir, "two.zip")
	writeZip(t, two, [][2]string{{"a.sfc", "abc"}, {"b.smc", "def"}})
	if _, err := ZipEntry(two, exts, ""); !errors.Is(err, ErrAmbiguous) {
		t.Errorf("two ROMs: %v", err)
	}
	none := filepath.Join(dir, "none.zip")
	writeZip(t, none, [][2]string{{"game.nes", "abc"}})
	if _, err := ZipEntry(none, exts, ""); !errors.Is(err, ErrNoEntry) {
		t.Errorf("no ROM of the extensions: %v", err)
	}
	unsafe := filepath.Join(dir, "unsafe.zip")
	writeZip(t, unsafe, [][2]string{{"../game.sfc", "abc"}})
	if _, err := ZipEntry(unsafe, exts, ""); !errors.Is(err, ErrUnsafeEntry) {
		t.Errorf("entry out of the archive: %v", err)
	}
	if _, _, ok := SplitArchive(filepath.Join(dir, "game.7z") + "#game.sfc"); ok {
		t.Error("a .7z archive is not read")
	}
	if _, _, ok := SplitArchive(one + "#../game.sfc"); ok {
		t.Error("an entry out of the archive is not read")
	}
	broken := filepath.Join(dir, "broken.zip")
	if err := os.WriteFile(broken, []byte("PK not an archive"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ZipEntry(broken, exts, ""); err == nil {
		t.Error("a broken archive must fail")
	}
}

// Follow-up review of story 3.5 (L3): a ROM of which nothing is left after
// its header is not a Game.
func TestEmptyROM(t *testing.T) {
	dir := t.TempDir()
	header := append([]byte("NES\x1a"), make([]byte, 12)...)
	for name, c := range map[string]struct {
		rule string
		data []byte
	}{
		"empty.gb":        {RulePlain, nil},
		"header.nes":      {RuleNES, header},
		"empty.nes":       {RuleNES, nil},
		"header-only.sfc": {RuleSNES, make([]byte, 512)},
	} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, c.data, 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := File(c.rule, p); !errors.Is(err, ErrEmpty) {
			t.Errorf("%s: File = %q, %v; want ErrEmpty", name, got, err)
		}
	}
	empty := filepath.Join(dir, "empty.zip")
	writeZip(t, empty, [][2]string{{"game.gb", ""}})
	if _, err := File(RulePlain, ArchivePath(empty, "game.gb")); !errors.Is(err, ErrEmpty) {
		t.Errorf("empty entry: %v", err)
	}
	// Less than MinBytes after the header is not a Game either; MinBytes
	// without a header is one.
	small := append(append([]byte(nil), header...), make([]byte, MinBytes-1)...)
	p := filepath.Join(dir, "small.nes")
	if err := os.WriteFile(p, small, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := File(RuleNES, p); !errors.Is(err, ErrEmpty) {
		t.Errorf("small NES: File = %q, %v; want ErrEmpty", got, err)
	}
	least := []byte(strings.Repeat("a", MinBytes))
	p = filepath.Join(dir, "least.nes")
	if err := os.WriteFile(p, least, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := File(RuleNES, p); err != nil || got != md5Hex(least) {
		t.Errorf("least NES: %s, %v", got, err)
	}
}
