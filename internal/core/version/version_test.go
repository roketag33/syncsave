package version

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
	// Every denied file is counted, those of denied folders too.
	if m.Excluded() != 8 {
		t.Errorf("Excluded() = %d, want 8", m.Excluded())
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

// craft writes a zstd(tar) archive of canonical members.
func craft(t *testing.T, members ...member) []byte {
	t.Helper()
	return craftTar(t, func(tw *tar.Writer) error {
		for _, m := range members {
			if err := writeMember(tw, memberHeader(m.name, int64(len(m.content))), m.content); err != nil {
				return err
			}
		}
		return nil
	})
}

func writeMember(tw *tar.Writer, h *tar.Header, content string) error {
	if err := tw.WriteHeader(h); err != nil {
		return err
	}
	_, err := tw.Write([]byte(content))
	return err
}

// craftTar compresses the tar archive that write produces.
func craftTar(t *testing.T, write func(tw *tar.Writer) error) []byte {
	t.Helper()
	var raw bytes.Buffer
	tw := tar.NewWriter(&raw)
	if err := write(tw); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return compress(t, raw.Bytes())
}

func compress(t *testing.T, raw []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw, err := zstd.NewWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := zw.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// ustarBlock builds a USTAR header block by hand, with the canonical
// attributes, for the archives archive/tar refuses to write.
func ustarBlock(name string, typeflag byte, size int) []byte {
	b := make([]byte, tarBlock)
	copy(b[0:], name)
	copy(b[100:], "0000644\x00")
	copy(b[108:], "0000000\x00")
	copy(b[116:], "0000000\x00")
	copy(b[124:], fmt.Sprintf("%011o\x00", size))
	copy(b[136:], "00000000000\x00")
	b[156] = typeflag
	copy(b[257:], "ustar\x00")
	copy(b[263:], "00")
	copy(b[148:], "        ")
	sum := 0
	for _, c := range b {
		sum += int(c)
	}
	copy(b[148:], fmt.Sprintf("%06o\x00 ", sum))
	return b
}

// padded returns s padded with zeros to a whole number of tar blocks.
func padded(s string) []byte {
	b := []byte(s)
	if r := len(b) % tarBlock; r != 0 {
		b = append(b, make([]byte, tarBlock-r)...)
	}
	return b
}

// paxRecord formats a PAX record as archive/tar does.
func paxRecord(k, v string) string {
	size := len(k) + len(v) + 3
	size += len(strconv.Itoa(size))
	rec := strconv.Itoa(size) + " " + k + "=" + v + "\n"
	if len(rec) != size {
		rec = strconv.Itoa(len(rec)) + " " + k + "=" + v + "\n"
	}
	return rec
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

	// Long and non-ASCII paths: a USTAR header with a prefix, or a PAX
	// header holding only the path, as WriteArchive writes them.
	for _, p := range []string{
		"été.bin",
		strings.Repeat("d", 120) + "/x.bin",
		strings.Repeat("n", 130) + ".bin",
		strings.Repeat("folder/", 40) + "save.bin",
	} {
		m := manifestOf(t, map[string]string{p: "v"})
		check("long or non-ASCII path "+p[:5], craft(t, member{ManifestName, m}, member{"files/" + p, "v"}), idOf([]byte(m)), nil)
	}
}

// INV-1, INV-2: VerifyArchive refuses what is not in the canonical form of
// the contract, even when the members carry the right names and contents:
// skippable or empty zstd frames, data after the archive, headers that are
// not canonical USTAR (PAX records, GNU, sparse, links, attributes).
func TestVerifyArchiveRejectsNonCanonical(t *testing.T) {
	good := manifestOf(t, map[string]string{"save.bin": "data"})
	goodID := idOf([]byte(good))
	check := func(name string, archive []byte, id string, want error) {
		t.Helper()
		if _, err := VerifyArchive(bytes.NewReader(archive), id, 1<<20); !errors.Is(err, want) {
			t.Errorf("%s: err = %v, want %v", name, err, want)
		}
	}
	valid := craft(t, member{ManifestName, good}, member{"files/save.bin", "data"})
	check("valid", valid, goodID, nil)

	// zstd frames.
	skippable := []byte{0x5A, 0x2A, 0x4D, 0x18, 4, 0, 0, 0, 'j', 'u', 'n', 'k'}
	check("skippable frame first", append(slices.Clone(skippable), valid...), goodID, ErrMismatch)
	check("skippable frame last", append(slices.Clone(valid), skippable...), goodID, ErrMismatch)
	enc, err := zstd.NewWriter(nil, zstd.WithZeroFrames(true))
	if err != nil {
		t.Fatal(err)
	}
	emptyFrame := enc.EncodeAll(nil, nil)
	if len(emptyFrame) == 0 {
		t.Fatal("no empty frame")
	}
	flood := bytes.Repeat(emptyFrame, (2<<20)/len(emptyFrame))
	check("empty frames after the archive", append(slices.Clone(valid), flood...), goodID, ErrMismatch)
	check("two frames", append(slices.Clone(valid), emptyFrame...), goodID, nil)

	// Hand-made tar streams.
	plain := slices.Concat(ustarBlock(ManifestName, '0', len(good)), padded(good),
		ustarBlock("files/save.bin", '0', 4), padded("data"))
	end := make([]byte, 2*tarBlock)
	check("hand-made valid", compress(t, slices.Concat(plain, end)), goodID, nil)
	check("record padding", compress(t, slices.Concat(plain, end, make([]byte, 9*tarBlock))), goodID, nil)
	check("data after the end", compress(t, slices.Concat(plain, end, padded("hidden payload"))), goodID, ErrMismatch)
	pax := paxRecord("GNU.sparse.major", "0") + paxRecord("GNU.sparse.minor", "1") +
		paxRecord("GNU.sparse.name", "files/save.bin") + paxRecord("GNU.sparse.numblocks", "1") +
		paxRecord("GNU.sparse.map", "0,4") + paxRecord("GNU.sparse.size", "4")
	sparse := slices.Concat(ustarBlock(ManifestName, '0', len(good)), padded(good),
		ustarBlock("PaxHeaders.0/save.bin", 'x', len(pax)), padded(pax),
		ustarBlock("files/GNUSparseFile.0/save.bin", '0', 4), padded("data"), end)
	check("sparse member", compress(t, sparse), goodID, ErrMismatch)

	// Headers archive/tar writes, with the right name, size and content.
	withHeader := func(content string, edit func(h *tar.Header)) []byte {
		return craftTar(t, func(tw *tar.Writer) error {
			if err := writeMember(tw, memberHeader(ManifestName, int64(len(good))), good); err != nil {
				return err
			}
			h := memberHeader("files/save.bin", int64(len(content)))
			edit(h)
			return writeMember(tw, h, content)
		})
	}
	for name, edit := range map[string]func(h *tar.Header){
		"mode 0600":      func(h *tar.Header) { h.Mode = 0o600 },
		"mode with type": func(h *tar.Header) { h.Mode = 0o100644 },
		"mtime":          func(h *tar.Header) { h.ModTime = time.Unix(1, 0) },
		"uid":            func(h *tar.Header) { h.Uid = 1000 },
		"gid":            func(h *tar.Header) { h.Gid = 1000 },
		"user name":      func(h *tar.Header) { h.Uname = "player" },
		"group name":     func(h *tar.Header) { h.Gname = "players" },
		"GNU header":     func(h *tar.Header) { h.Format = tar.FormatGNU },
		"PAX record": func(h *tar.Header) {
			h.Format = tar.FormatPAX
			h.PAXRecords = map[string]string{"comment": "hidden"}
		},
		"PAX mtime": func(h *tar.Header) {
			h.Format = tar.FormatPAX
			h.ModTime = time.Unix(0, 5)
		},
		"huge PAX header": func(h *tar.Header) {
			h.Format = tar.FormatPAX
			h.PAXRecords = map[string]string{"comment": strings.Repeat("x", 64<<10)}
		},
	} {
		check(name, withHeader("data", edit), goodID, ErrMismatch)
	}
	for name, edit := range map[string]func(h *tar.Header){
		"symbolic link": func(h *tar.Header) { h.Typeflag, h.Linkname, h.Size = tar.TypeSymlink, "save.bin", 0 },
		"hard link":     func(h *tar.Header) { h.Typeflag, h.Linkname, h.Size = tar.TypeLink, "files/save.bin", 0 },
		"directory":     func(h *tar.Header) { h.Typeflag, h.Size = tar.TypeDir, 0 },
	} {
		check(name, withHeader("", edit), goodID, ErrMismatch)
	}

	// A GNU long name in place of a USTAR prefix.
	long := strings.Repeat("d/", 55) + "save.bin"
	longManifest := manifestOf(t, map[string]string{long: "v"})
	gnu := craftTar(t, func(tw *tar.Writer) error {
		if err := writeMember(tw, memberHeader(ManifestName, int64(len(longManifest))), longManifest); err != nil {
			return err
		}
		h := memberHeader("files/"+long, 1)
		h.Format = tar.FormatGNU
		return writeMember(tw, h, "v")
	})
	check("GNU long name", gnu, idOf([]byte(longManifest)), ErrMismatch)
	check("USTAR prefix", craft(t, member{ManifestName, longManifest}, member{"files/" + long, "v"}), idOf([]byte(longManifest)), nil)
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
