package version

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Follow-up (1) of the 2.1 review: a path that Windows or Linux cannot
// hold as it is never enters a Version.
func TestCheckPortable(t *testing.T) {
	for _, ps := range [][]string{
		{"save.bin"},
		{"a/b/c.bin", "a/b/d.bin", "a/e.bin"},
		{"CONSOLE.bin", "console/x", "COM10", "LPT0.bin", "nul_file", "aux-data/save"},
		{"dir.x/y", "été.bin", ".hidden", "a b/c d.bin"},
		{"Save.bin", "other/Save.bin"},
	} {
		if err := CheckPortable(ps); err != nil {
			t.Errorf("CheckPortable(%q): %v", ps, err)
		}
	}
	for _, ps := range [][]string{
		{"CON.txt"},
		{"con"},
		{"dir/Nul.tar.gz"},
		{"aux/save.bin"},
		{"COM1"},
		{"lpt9.dat"},
		{"COM¹.bin"},
		{"CON .txt"},
		{"a:b"},
		{"dir/a:b.bin"},
		{"what?.bin"},
		{"star*.bin"},
		{`quote".bin`},
		{"pipe|.bin"},
		{"less<.bin"},
		{"more>.bin"},
		{"tab\t.bin"},
		{"bell\x07"},
		{"del\x7f"},
		{"x."},
		{"dir./x"},
		{"x "},
		{"dir /x"},
		{"save.bin", "SAVE.BIN"},
		{"Dir/a.bin", "dir/b.bin"},
		{"a", "A/b"},
	} {
		if err := CheckPortable(ps); !errors.Is(err, ErrNotPortable) {
			t.Errorf("CheckPortable(%q) = %v, want ErrNotPortable", ps, err)
		}
	}
}

// Follow-up (1) of the 2.1 review: an archive holding a non-portable path
// is refused with ErrNotPortable, even when it is otherwise exact. The
// archives are built in memory: no test writes such a name on disk.
func TestVerifyArchiveRejectsNonPortable(t *testing.T) {
	for _, files := range []map[string]string{
		{"CON.txt": "v"},
		{"x.": "v"},
		{"save.bin": "a", "SAVE.bin": "b"},
	} {
		m := manifestOf(t, files)
		members := []member{{ManifestName, m}}
		for _, f := range sortedPaths(files) {
			members = append(members, member{FilesPrefix + f, files[f]})
		}
		if _, err := VerifyArchive(bytes.NewReader(craft(t, members...)), idOf([]byte(m)), 1<<20); !errors.Is(err, ErrNotPortable) {
			t.Errorf("%v: err = %v, want ErrNotPortable", files, err)
		}
	}
	// "a:b" is also a drive for ValidPath, so Canonical refuses it: the
	// manifest is written by hand.
	raw := rawManifest("a:b", "v")
	if _, err := VerifyArchive(bytes.NewReader(craft(t, member{ManifestName, raw}, member{"files/a:b", "v"})), idOf([]byte(raw)), 1<<20); !errors.Is(err, ErrNotPortable) {
		t.Errorf("a:b: err = %v, want ErrNotPortable", err)
	}
}

func sortedPaths(files map[string]string) []string {
	m := Manifest{Format: Format}
	for p, c := range files {
		m.Files = append(m.Files, File{Path: p, Size: int64(len(c)), SHA256: digest(c)})
	}
	files2, err := m.sortedFiles()
	if err != nil {
		panic(err)
	}
	var out []string
	for _, f := range files2 {
		out = append(out, f.Path)
	}
	return out
}

// E02-REQ-24: Extract writes exactly the files of a verified Version under
// a new folder.
func TestExtractWritesTheVersion(t *testing.T) {
	src := t.TempDir()
	writeFiles(t, src, map[string]string{"save.bin": "progress", "meta/system.dat": "meta", "empty.bin": ""})
	m, err := Build(src, []string{"**"})
	if err != nil {
		t.Fatal(err)
	}
	id, _ := m.ID()
	var buf bytes.Buffer
	if err := WriteArchive(&buf, src, m); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "new")
	info, err := Extract(bytes.NewReader(buf.Bytes()), id, 1<<20, dst)
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if info.FileCount != 3 {
		t.Errorf("info = %+v", info)
	}
	got, err := Build(dst, []string{"**"})
	if err != nil {
		t.Fatal(err)
	}
	if gotID, _ := got.ID(); gotID != id {
		t.Errorf("extracted id %s, want %s", gotID, id)
	}

	// dst must be new.
	if _, err := Extract(bytes.NewReader(buf.Bytes()), id, 1<<20, dst); err == nil {
		t.Error("Extract into an existing folder: expected an error")
	}
}

// E02-REQ-24, INV-3: an archive that fails a check leaves nothing behind.
func TestExtractLeavesNothingOnError(t *testing.T) {
	good := manifestOf(t, map[string]string{"a.bin": "first", "b.bin": "data"})
	id := idOf([]byte(good))
	for name, archive := range map[string][]byte{
		"second file differs": craft(t, member{ManifestName, good}, member{"files/a.bin", "first"}, member{"files/b.bin", "DATA"}),
		"extra member":        craft(t, member{ManifestName, good}, member{"files/a.bin", "first"}, member{"files/b.bin", "data"}, member{"files/c", ""}),
		"truncated":           craft(t, member{ManifestName, good}, member{"files/a.bin", "first"}),
	} {
		dst := filepath.Join(t.TempDir(), "new")
		if _, err := Extract(bytes.NewReader(archive), id, 1<<20, dst); !errors.Is(err, ErrMismatch) {
			t.Errorf("%s: err = %v, want ErrMismatch", name, err)
		}
		if _, err := os.Stat(dst); !os.IsNotExist(err) {
			t.Errorf("%s: %s left behind (%v)", name, dst, err)
		}
	}
	nonPortable := manifestOf(t, map[string]string{"x.": "v"})
	dst := filepath.Join(t.TempDir(), "new")
	if _, err := Extract(bytes.NewReader(craft(t, member{ManifestName, nonPortable}, member{"files/x.", "v"})), idOf([]byte(nonPortable)), 1<<20, dst); !errors.Is(err, ErrNotPortable) {
		t.Errorf("non-portable: err = %v", err)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Errorf("non-portable: %s left behind", dst)
	}
}
