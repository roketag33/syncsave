package version

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
)

var idPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func paths(m Manifest) []string {
	var out []string
	for _, f := range m.Files {
		out = append(out, f.Path)
	}
	return out
}

// E02-REQ-06, E02-REQ-07, INV-1, INV-2: keys, ROMs, BIOS and save states
// never enter a manifest, even with the widest Adapter pattern.
func TestManifestExcludesKeysAndROMs(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"save.bin":          "progress",
		"prod.keys":         "secret",
		"jeu.nsp":           "rom",
		"keys/title.keys":   "secret",
		"sub/game.XCI":      "rom",
		"bios.bin":          "bios",
		"quick.state":       "state",
		"firmware/fw.nca":   "firmware",
		"nand/system/x.bin": "system",
	})
	m, err := Build(dir, []string{"**"})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if got := strings.Join(paths(m), ","); got != "save.bin" {
		t.Fatalf("manifest = %q, want save.bin only", got)
	}
	if m.Files[0].Size != int64(len("progress")) || m.Files[0].SHA256 != digest("progress") {
		t.Errorf("save.bin entry = %+v", m.Files[0])
	}
}

// E02-REQ-06: only the files that match the Adapter patterns enter.
func TestManifestFollowsAdapterPatterns(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"a.bin": "a", "b.dat": "b", "sub/c.bin": "c"})
	m, err := Build(dir, []string{"**/*.bin"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(paths(m), ","); got != "a.bin,sub/c.bin" {
		t.Errorf("manifest = %q", got)
	}
}

// E02-REQ-09, INV-6: the id depends on the content only, not on the order
// of the files nor on their dates; the JSON holds no date.
func TestManifestIDIgnoresOrder(t *testing.T) {
	a := File{Path: "a/save.bin", Size: 3, SHA256: digest("abc")}
	b := File{Path: "b.dat", Size: 1, SHA256: digest("x")}
	c := File{Path: "a-z.bin", Size: 0, SHA256: digest("")}
	id1, err := Manifest{Format: Format, Files: []File{a, b, c}}.ID()
	if err != nil {
		t.Fatal(err)
	}
	id2, err := Manifest{Format: Format, Files: []File{c, b, a}}.ID()
	if err != nil {
		t.Fatal(err)
	}
	if id1 != id2 || !idPattern.MatchString(id1) {
		t.Fatalf("ids %q and %q, want equal sha256:<64 hex>", id1, id2)
	}

	canonical, err := Manifest{Format: Format, Files: []File{b}}.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	want := `{"format":"syncsave-manifest-v1","files":[{"path":"b.dat","size":1,"sha256":"` + digest("x") + `"}]}`
	if string(canonical) != want {
		t.Errorf("canonical = %s\nwant        %s", canonical, want)
	}

	// Same content written in another order, with other dates.
	dir1, dir2 := t.TempDir(), t.TempDir()
	writeFiles(t, dir1, map[string]string{"z.bin": "z", "a.bin": "a", "m/n.bin": "n"})
	writeFiles(t, dir2, map[string]string{"m/n.bin": "n"})
	writeFiles(t, dir2, map[string]string{"a.bin": "a"})
	writeFiles(t, dir2, map[string]string{"z.bin": "z"})
	old := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, rel := range []string{"z.bin", "a.bin", "m/n.bin"} {
		if err := os.Chtimes(filepath.Join(dir2, filepath.FromSlash(rel)), old, old); err != nil {
			t.Fatal(err)
		}
	}
	m1, err := Build(dir1, []string{"**"})
	if err != nil {
		t.Fatal(err)
	}
	m2, err := Build(dir2, []string{"**"})
	if err != nil {
		t.Fatal(err)
	}
	i1, _ := m1.ID()
	i2, _ := m2.ID()
	if i1 != i2 {
		t.Errorf("same content, different ids: %s vs %s", i1, i2)
	}
}

func TestCanonicalOfEmptyManifest(t *testing.T) {
	got, err := Manifest{Format: Format}.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"format":"syncsave-manifest-v1","files":[]}` {
		t.Errorf("canonical = %s", got)
	}
}

func TestManifestPathsAreNFC(t *testing.T) {
	dir := t.TempDir()
	nfd := "e\u0301te.bin" // "été" written with a combining accent
	writeFiles(t, dir, map[string]string{nfd: "x"})
	m, err := Build(dir, []string{"**"})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Files) != 1 || m.Files[0].Path != "\u00e9te.bin" {
		t.Fatalf("paths = %q, want the NFC form", paths(m))
	}
	var buf bytes.Buffer
	if err := WriteArchive(&buf, dir, m); err != nil {
		t.Fatalf("WriteArchive: %v", err)
	}
}

func TestManifestSkipsSymlinks(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"save.bin": "x"})
	outside := filepath.Join(t.TempDir(), "outside.bin")
	if err := os.WriteFile(outside, []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "link.bin")); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	m, err := Build(dir, []string{"**"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(paths(m), ","); got != "save.bin" {
		t.Errorf("manifest = %q, want save.bin only", got)
	}
}

func TestValidPath(t *testing.T) {
	for _, p := range []string{"a", "a/b.bin", "dir.x/y", "\u00e9.bin"} {
		if err := ValidPath(p); err != nil {
			t.Errorf("ValidPath(%q): %v", p, err)
		}
	}
	for _, p := range []string{"", "/a", "a/../b", "..", "./a", "a//b", "a/", `a\b`, "C:/x", "c:x", "e\u0301", "a\x00b", string([]byte{0xff})} {
		if err := ValidPath(p); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("ValidPath(%q) = %v, want ErrInvalidPath", p, err)
		}
	}
}

func TestCanonicalRejectsBadManifests(t *testing.T) {
	ok := digest("x")
	cases := map[string]Manifest{
		"format":         {Format: "other", Files: []File{{Path: "a", SHA256: ok}}},
		"duplicate":      {Format: Format, Files: []File{{Path: "a", SHA256: ok}, {Path: "a", SHA256: ok}}},
		"file and dir":   {Format: Format, Files: []File{{Path: "a", SHA256: ok}, {Path: "a-b", SHA256: ok}, {Path: "a/b", SHA256: ok}}},
		"negative size":  {Format: Format, Files: []File{{Path: "a", Size: -1, SHA256: ok}}},
		"bad sha256":     {Format: Format, Files: []File{{Path: "a", SHA256: "ABC"}}},
		"invalid path":   {Format: Format, Files: []File{{Path: "../a", SHA256: ok}}},
		"upper-case hex": {Format: Format, Files: []File{{Path: "a", SHA256: strings.ToUpper(ok)}}},
	}
	for name, m := range cases {
		if _, err := m.Canonical(); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

// E02-REQ-09: an archive written by WriteArchive passes VerifyArchive; its
// members carry no date.
func TestArchiveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"save.bin": "progress", "meta/system.dat": "meta", "empty.bin": ""})
	m, err := Build(dir, []string{"**"})
	if err != nil {
		t.Fatal(err)
	}
	id, err := m.ID()
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := WriteArchive(&buf, dir, m); err != nil {
		t.Fatalf("WriteArchive: %v", err)
	}
	info, err := VerifyArchive(bytes.NewReader(buf.Bytes()), id, 1<<20)
	if err != nil {
		t.Fatalf("VerifyArchive: %v", err)
	}
	if info.FileCount != 3 || info.SizeBytes != m.SizeBytes() {
		t.Errorf("info = %+v, want 3 files of %d bytes", info, m.SizeBytes())
	}

	zr, err := zstd.NewReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	tr := tar.NewReader(zr)
	var names []string
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, hdr.Name)
		if hdr.ModTime.Unix() != 0 || hdr.Mode != 0o644 || hdr.Uid != 0 || hdr.Gid != 0 {
			t.Errorf("%s: mtime %v, mode %o, uid %d, gid %d", hdr.Name, hdr.ModTime, hdr.Mode, hdr.Uid, hdr.Gid)
		}
	}
	want := "manifest.json,files/empty.bin,files/meta/system.dat,files/save.bin"
	if got := strings.Join(names, ","); got != want {
		t.Errorf("members = %s, want %s", got, want)
	}

	// The same id at another size limit is too large.
	if _, err := VerifyArchive(bytes.NewReader(buf.Bytes()), id, 3); !errors.Is(err, ErrTooLarge) {
		t.Errorf("small limit: err = %v, want ErrTooLarge", err)
	}
}

func TestWriteArchiveDetectsChange(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"save.bin": "before"})
	m, err := Build(dir, []string{"**"})
	if err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{"after!", "longer content", "x"} {
		writeFiles(t, dir, map[string]string{"save.bin": content})
		if err := WriteArchive(io.Discard, dir, m); !errors.Is(err, ErrChanged) {
			t.Errorf("content %q: err = %v, want ErrChanged", content, err)
		}
	}
}

type member struct {
	name    string
	content string
}

// craft writes an arbitrary zstd(tar) archive.
func craft(t *testing.T, members ...member) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw, err := zstd.NewWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(zw)
	for _, m := range members {
		if err := tw.WriteHeader(memberHeader(m.name, int64(len(m.content)))); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(m.content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func manifestOf(t *testing.T, files map[string]string) string {
	t.Helper()
	m := Manifest{Format: Format}
	for p, content := range files {
		m.Files = append(m.Files, File{Path: p, Size: int64(len(content)), SHA256: digest(content)})
	}
	c, err := m.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	return string(c)
}

func rawManifest(path, content string) string {
	return `{"format":"syncsave-manifest-v1","files":[{"path":"` + path + `","size":` +
		strconv.Itoa(len(content)) + `,"sha256":"` + digest(content) + `"}]}`
}

// INV-1, INV-2, E02-REQ-13: VerifyArchive refuses every archive that is not
// exactly the Version it claims to be.
func TestVerifyArchiveRejects(t *testing.T) {
	good := manifestOf(t, map[string]string{"save.bin": "data"})
	goodID := idOf([]byte(good))
	check := func(name string, archive []byte, id string, want error) {
		t.Helper()
		if _, err := VerifyArchive(bytes.NewReader(archive), id, 1<<20); !errors.Is(err, want) {
			t.Errorf("%s: err = %v, want %v", name, err, want)
		}
	}

	check("valid", craft(t, member{ManifestName, good}, member{"files/save.bin", "data"}), goodID, nil)
	check("invalid id", craft(t, member{ManifestName, good}), "sha256:XYZ", ErrInvalidID)
	check("other id", craft(t, member{ManifestName, good}, member{"files/save.bin", "data"}), idOf([]byte("other")), ErrMismatch)
	check("not zstd", []byte("plain bytes"), goodID, ErrMismatch)
	check("manifest not first", craft(t, member{"files/save.bin", "data"}, member{ManifestName, good}), goodID, ErrMismatch)
	check("content differs", craft(t, member{ManifestName, good}, member{"files/save.bin", "DATA"}), goodID, ErrMismatch)
	check("member renamed", craft(t, member{ManifestName, good}, member{"files/other.bin", "data"}), goodID, ErrMismatch)
	check("member missing", craft(t, member{ManifestName, good}), goodID, ErrMismatch)
	check("extra member", craft(t, member{ManifestName, good}, member{"files/save.bin", "data"}, member{"files/x", ""}), goodID, ErrMismatch)

	forbidden := manifestOf(t, map[string]string{"prod.keys": "k", "save.bin": "data"})
	check("forbidden file", craft(t, member{ManifestName, forbidden}, member{"files/prod.keys", "k"}, member{"files/save.bin", "data"}), idOf([]byte(forbidden)), ErrForbidden)
	rom := manifestOf(t, map[string]string{"game.nsp": "rom"})
	check("rom", craft(t, member{ManifestName, rom}, member{"files/game.nsp", "rom"}), idOf([]byte(rom)), ErrForbidden)

	empty := `{"format":"syncsave-manifest-v1","files":[]}`
	check("empty", craft(t, member{ManifestName, empty}), idOf([]byte(empty)), ErrEmpty)

	indented := strings.Replace(good, `,"files"`, `, "files"`, 1)
	check("not canonical", craft(t, member{ManifestName, indented}, member{"files/save.bin", "data"}), idOf([]byte(indented)), ErrMismatch)
	unknown := strings.Replace(good, `{"format"`, `{"date":"2026-01-01","format"`, 1)
	check("unknown field", craft(t, member{ManifestName, unknown}, member{"files/save.bin", "data"}), idOf([]byte(unknown)), ErrMismatch)

	for _, bad := range []string{"../x", "/x", `a\\b`, "e\u0301"} {
		raw := rawManifest(bad, "v")
		check("path "+bad, craft(t, member{ManifestName, raw}, member{"files/" + bad, "v"}), idOf([]byte(raw)), ErrMismatch)
	}
}

func TestBlobKey(t *testing.T) {
	player := "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"
	id := "sha256:" + digest("x")
	key, err := BlobKey(player, id)
	if err != nil {
		t.Fatal(err)
	}
	want := "syncsave/" + player + "/v/" + digest("x")[:2] + "/" + digest("x") + ".tar.zst"
	if key != want {
		t.Errorf("BlobKey = %q, want %q", key, want)
	}
	if _, err := BlobKey(player, "sha256:nothex"); !errors.Is(err, ErrInvalidID) {
		t.Errorf("bad id: err = %v", err)
	}
	if _, err := BlobKey("../other", id); err == nil {
		t.Error("bad player: expected an error")
	}
	if _, err := BlobKey(strings.ToUpper(player), id); err == nil {
		t.Error("upper-case player: expected an error")
	}
}
