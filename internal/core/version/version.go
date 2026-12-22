// Package version builds and checks Versions (AD-04): the manifest of a
// save folder, the Version id derived from it, the tar+zstd archive that
// carries the files, and the key of that archive in a blob store. The
// format is described in contracts/archive/version-format.md.
//
// No date enters a manifest nor an archive (INV-6, INV-16): a Version is
// identified by its content only.
package version

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/klauspost/compress/zstd"
	"golang.org/x/text/unicode/norm"

	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/core/scope"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Format names the manifest format.
const Format = "syncsave-manifest-v1"

// Archive layout.
const (
	// ManifestName is the first member of an archive.
	ManifestName = "manifest.json"
	// FilesPrefix precedes the path of each file member.
	FilesPrefix = "files/"
	// MaxManifestBytes bounds the manifest member.
	MaxManifestBytes = 4 << 20
	// maxTrailingBytes bounds what may follow the tar end in the zstd
	// stream (tar padding).
	maxTrailingBytes = 64 << 10
	// maxWindow bounds the zstd window a reader accepts.
	maxWindow = 8 << 20
	// maxPathBytes bounds a file path.
	maxPathBytes = 4096
)

// Errors. Callers test them with errors.Is; the wrapped message explains.
var (
	ErrInvalidID   = errors.New("invalid version id")
	ErrInvalidPath = errors.New("invalid file path")
	ErrMismatch    = errors.New("archive does not match the version id")
	ErrForbidden   = errors.New("archive holds a forbidden file")
	ErrEmpty       = errors.New("version holds no file")
	ErrTooLarge    = errors.New("version is too large")
	ErrChanged     = errors.New("a file changed while it was archived")
)

var (
	hexSHA256 = regexp.MustCompile(`^[0-9a-f]{64}$`)
	uuidText  = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

// File is one file of a Version.
type File struct {
	// Path is relative to the save folder, '/'-separated, in Unicode NFC.
	Path string `json:"path"`
	Size int64  `json:"size"`
	// SHA256 is the lower-case hex digest of the content.
	SHA256 string `json:"sha256"`

	// src is the path on disk relative to the save folder, when Build found
	// the file under a name that is not NFC.
	src string
}

// Manifest lists the files of a Version.
type Manifest struct {
	Format string `json:"format"`
	Files  []File `json:"files"`

	// excluded counts the files Build left out because the deny list of
	// the Core refuses them; it is not part of the manifest.
	excluded int
}

// Excluded returns the number of regular files of the save folder that
// Build left out because the deny list of the Core refuses them (keys,
// ROMs, BIOS, firmware, save states), whatever the Adapter patterns.
func (m Manifest) Excluded() int { return m.excluded }

// SizeBytes returns the sum of the file sizes.
func (m Manifest) SizeBytes() int64 {
	var total int64
	for _, f := range m.Files {
		total += f.Size
	}
	return total
}

// Build hashes the files of a save folder that are in scope: they match one
// of patterns and are not on the deny list of the Core (scope.Included).
// Symbolic links and other non-regular files are skipped. Files are sorted
// by path; the manifest is empty when no file is in scope. Denied files
// are counted (Excluded), never opened; a denied folder that cannot be
// read is skipped.
func Build(dir string, patterns []string) (Manifest, error) {
	return BuildOn(savefs.Host{}, dir, patterns)
}

// BuildOn is Build for a save folder of fsys.
func BuildOn(fsys savefs.FS, dir string, patterns []string) (Manifest, error) {
	m := Manifest{Format: Format, Files: []File{}}
	seen := map[string]bool{}
	err := savefs.WalkDir(fsys, dir, func(p string, d fs.DirEntry, walkErr error) error {
		if p == dir {
			return walkErr
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		slash := filepath.ToSlash(rel)
		name := norm.NFC.String(slash)
		denied := scope.Denied(name)
		if walkErr != nil {
			if denied && d != nil && d.IsDir() {
				return fs.SkipDir
			}
			if denied {
				return nil
			}
			return walkErr
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		if denied {
			m.excluded++
			return nil
		}
		if !scope.Included(patterns, name) {
			return nil
		}
		if err := ValidPath(name); err != nil {
			return err
		}
		if seen[name] {
			return fmt.Errorf("%w: two files are named %q once normalised", ErrInvalidPath, name)
		}
		seen[name] = true
		sum, size, err := hashFile(fsys, p)
		if err != nil {
			return err
		}
		f := File{Path: name, Size: size, SHA256: sum}
		if name != slash {
			f.src = rel
		}
		m.Files = append(m.Files, f)
		return nil
	})
	if err != nil {
		return Manifest{}, err
	}
	slices.SortFunc(m.Files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })
	return m, nil
}

func hashFile(fsys savefs.FS, p string) (string, int64, error) {
	f, err := fsys.Open(p)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// ValidPath checks a manifest path: relative, '/'-separated, without empty,
// "." or ".." segment, without backslash nor NUL, without drive, valid
// UTF-8 in NFC.
func ValidPath(p string) error {
	switch {
	case p == "" || len(p) > maxPathBytes:
		return fmt.Errorf("%w: %q has an invalid length", ErrInvalidPath, p)
	case !utf8.ValidString(p):
		return fmt.Errorf("%w: %q is not UTF-8", ErrInvalidPath, p)
	case strings.ContainsAny(p, "\\\x00"):
		return fmt.Errorf("%w: %q holds a backslash or NUL", ErrInvalidPath, p)
	case strings.HasPrefix(p, "/"):
		return fmt.Errorf("%w: %q is absolute", ErrInvalidPath, p)
	case !norm.NFC.IsNormalString(p):
		return fmt.Errorf("%w: %q is not in Unicode NFC", ErrInvalidPath, p)
	}
	for i, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("%w: %q has an invalid segment", ErrInvalidPath, p)
		}
		if i == 0 && len(seg) >= 2 && seg[1] == ':' && isASCIILetter(seg[0]) {
			return fmt.Errorf("%w: %q starts with a drive", ErrInvalidPath, p)
		}
	}
	return nil
}

func isASCIILetter(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }

// sortedFiles returns a checked copy of the files, sorted by path bytes.
func (m Manifest) sortedFiles() ([]File, error) {
	if m.Format != Format {
		return nil, fmt.Errorf("unknown manifest format %q", m.Format)
	}
	files := slices.Clone(m.Files)
	if files == nil {
		files = []File{}
	}
	slices.SortFunc(files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })
	paths := make(map[string]bool, len(files))
	for i, f := range files {
		if err := ValidPath(f.Path); err != nil {
			return nil, err
		}
		if f.Size < 0 {
			return nil, fmt.Errorf("%w: %q has a negative size", ErrInvalidPath, f.Path)
		}
		if !hexSHA256.MatchString(f.SHA256) {
			return nil, fmt.Errorf("%w: %q has an invalid sha256", ErrInvalidPath, f.Path)
		}
		if i > 0 && files[i-1].Path == f.Path {
			return nil, fmt.Errorf("%w: %q is listed twice", ErrInvalidPath, f.Path)
		}
		paths[f.Path] = true
	}
	// A file cannot also be a folder of another file.
	for p := range paths {
		for dir := p; ; {
			i := strings.LastIndexByte(dir, '/')
			if i < 0 {
				break
			}
			dir = dir[:i]
			if paths[dir] {
				return nil, fmt.Errorf("%w: %q is both a file and a folder", ErrInvalidPath, dir)
			}
		}
	}
	return files, nil
}

// Canonical returns the canonical JSON of the manifest: files sorted by path
// bytes, no space, no HTML escaping, no date field.
func (m Manifest) Canonical() ([]byte, error) {
	files, err := m.sortedFiles()
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(Manifest{Format: Format, Files: files}); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// ID returns the Version id: "sha256:" and the hex digest of the canonical
// manifest.
func (m Manifest) ID() (string, error) {
	c, err := m.Canonical()
	if err != nil {
		return "", err
	}
	return idOf(c), nil
}

func idOf(canonical []byte) string {
	sum := sha256.Sum256(canonical)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// BlobKey returns the key of the archive of a Version in a blob store:
// syncsave/<player>/v/<2 hex>/<64 hex>.tar.zst, the same in every store.
func BlobKey(player, id string) (string, error) {
	if !protocol.ValidVersionID(id) {
		return "", ErrInvalidID
	}
	if !uuidText.MatchString(player) {
		return "", fmt.Errorf("invalid player id %q", player)
	}
	digest := strings.TrimPrefix(id, "sha256:")
	return "syncsave/" + player + "/v/" + digest[:2] + "/" + digest + ".tar.zst", nil
}

// memberHeader returns the canonical header of a member: a USTAR header,
// with a PAX extended header holding only the path when USTAR cannot hold
// the name (see contracts/archive/version-format.md).
func memberHeader(name string, size int64) *tar.Header {
	format := tar.FormatUSTAR
	if !fitsUSTAR(name) {
		format = tar.FormatPAX
	}
	return &tar.Header{
		Typeflag: tar.TypeReg,
		Name:     name,
		Size:     size,
		Mode:     0o644,
		ModTime:  time.Unix(0, 0),
		Format:   format,
	}
}

// fitsUSTAR reports whether the name and prefix fields of a USTAR header
// hold name, by the rule archive/tar applies: ASCII without NUL, and at
// most 100 bytes or split at the last '/' among the first 156 bytes into a
// prefix of at most 155 bytes and a name of 1 to 100 bytes.
func fitsUSTAR(name string) bool {
	for i := 0; i < len(name); i++ {
		if name[i] == 0 || name[i] >= 0x80 {
			return false
		}
	}
	if len(name) <= 100 {
		return true
	}
	i := strings.LastIndexByte(name[:min(len(name), 156)], '/')
	rest := len(name) - i - 1
	return i > 0 && rest > 0 && rest <= 100
}

// checkHeader checks that a member header is canonical: a regular file of
// the expected name and size, mode 0644, modification time 0, uid and gid 0,
// no user or group name, no link, no device number, no other date; a USTAR
// header, or a PAX one whose only record is the path when USTAR cannot hold
// the name. GNU, STAR and V7 headers, PAX records other than that path
// (sparse files among them) and every other member type are refused.
func checkHeader(hdr *tar.Header, name string, size int64) error {
	switch {
	case hdr.Name != name:
		return fmt.Errorf("member %q where %q is expected", hdr.Name, name)
	case hdr.Typeflag != tar.TypeReg:
		return fmt.Errorf("member %q is not a regular file", name)
	case hdr.Size != size:
		return fmt.Errorf("member %q has size %d, not %d", name, hdr.Size, size)
	case hdr.Mode != 0o644 || hdr.Uid != 0 || hdr.Gid != 0 || hdr.Uname != "" || hdr.Gname != "" ||
		hdr.Linkname != "" || hdr.Devmajor != 0 || hdr.Devminor != 0:
		return fmt.Errorf("member %q has non-canonical attributes", name)
	case !hdr.ModTime.Equal(time.Unix(0, 0)) || !hdr.AccessTime.IsZero() || !hdr.ChangeTime.IsZero():
		return fmt.Errorf("member %q carries a date", name)
	}
	switch hdr.Format {
	case tar.FormatUSTAR:
		if len(hdr.PAXRecords) != 0 {
			return fmt.Errorf("member %q has PAX records", name)
		}
	case tar.FormatPAX:
		if fitsUSTAR(name) || len(hdr.PAXRecords) != 1 || hdr.PAXRecords["path"] != name {
			return fmt.Errorf("member %q has a non-canonical PAX header", name)
		}
	default:
		return fmt.Errorf("member %q is not a USTAR or PAX header", name)
	}
	return nil
}

// WriteArchive writes the archive of a Version: zstd(tar) with the
// canonical manifest first, then files/<path> in manifest order, each with
// mode 0644, mtime 0 and uid/gid 0. It hashes each file again while copying
// and fails with ErrChanged if a file no longer matches the manifest.
func WriteArchive(w io.Writer, dir string, m Manifest) error {
	return WriteArchiveOn(savefs.Host{}, w, dir, m)
}

// WriteArchiveOn is WriteArchive for a save folder of fsys.
func WriteArchiveOn(fsys savefs.FS, w io.Writer, dir string, m Manifest) error {
	canonical, err := m.Canonical()
	if err != nil {
		return err
	}
	files, err := m.sortedFiles()
	if err != nil {
		return err
	}
	zw, err := zstd.NewWriter(w, zstd.WithEncoderConcurrency(1), zstd.WithWindowSize(maxWindow))
	if err != nil {
		return err
	}
	tw := tar.NewWriter(zw)
	if err := writeArchive(fsys, tw, dir, canonical, files); err != nil {
		_ = zw.Close()
		return err
	}
	if err := tw.Close(); err != nil {
		_ = zw.Close()
		return err
	}
	return zw.Close()
}

func writeArchive(fsys savefs.FS, tw *tar.Writer, dir string, canonical []byte, files []File) error {
	if err := tw.WriteHeader(memberHeader(ManifestName, int64(len(canonical)))); err != nil {
		return err
	}
	if _, err := tw.Write(canonical); err != nil {
		return err
	}
	for _, f := range files {
		if err := archiveFile(fsys, tw, dir, f); err != nil {
			return err
		}
	}
	return nil
}

func archiveFile(fsys savefs.FS, tw *tar.Writer, dir string, f File) error {
	src := f.src
	if src == "" {
		src = filepath.FromSlash(f.Path)
	}
	fh, err := fsys.Open(filepath.Join(dir, src))
	if err != nil {
		return err
	}
	defer fh.Close()
	if err := tw.WriteHeader(memberHeader(FilesPrefix+f.Path, f.Size)); err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tw, h), io.LimitReader(fh, f.Size))
	if err != nil {
		return err
	}
	var extra [1]byte
	if k, _ := fh.Read(extra[:]); n != f.Size || k > 0 {
		return fmt.Errorf("%w: %q changed size", ErrChanged, f.Path)
	}
	if hex.EncodeToString(h.Sum(nil)) != f.SHA256 {
		return fmt.Errorf("%w: %q changed content", ErrChanged, f.Path)
	}
	return nil
}

// Info sums up a checked archive.
type Info struct {
	FileCount int
	SizeBytes int64
}

// VerifyArchive checks that r is the archive of Version id, and nothing
// more (contracts/archive/version-format.md): the zstd stream holds
// standard frames only, no skippable frame; the first member is the
// canonical manifest whose digest is id; every path is valid and not denied
// (INV-1, INV-2); there is at least one file; the sizes add up to maxSize at
// most; each member has the canonical header of its manifest entry and its
// content, none is missing or extra; only zero bytes follow the end of the
// tar archive, and the zstd stream is read to its end.
//
// The work is bounded by the manifest: each header may take maxHeaderBytes
// of the tar stream, each member its declared size, the end
// maxTrailingBytes; and the compressed bytes read stay in proportion to the
// tar bytes produced.
//
// Every path must also be portable (CheckPortable): an archive that one
// system of the Player could not write as it is fails with ErrNotPortable.
func VerifyArchive(r io.Reader, id string, maxSize int64) (Info, error) {
	return verify(r, id, maxSize, nil)
}

// Extract checks r exactly as VerifyArchive does and writes the files of
// the Version under dst, a folder it creates and that must not exist yet.
// On any error dst is removed: it holds the whole Version or nothing. The
// files are synced to disk before Extract returns.
func Extract(r io.Reader, id string, maxSize int64, dst string) (Info, error) {
	return ExtractOn(savefs.Host{}, r, id, maxSize, dst)
}

// ExtractOn is Extract for a folder of fsys. When fsys is not Native, the
// caller still has to read the folder again: only the bytes sent are checked
// here.
func ExtractOn(fsys savefs.FS, r io.Reader, id string, maxSize int64, dst string) (Info, error) {
	if err := fsys.Mkdir(dst, 0o755); err != nil {
		return Info{}, err
	}
	info, err := verify(r, id, maxSize, func(f File) (io.WriteCloser, error) {
		local := filepath.FromSlash(f.Path)
		if !filepath.IsLocal(local) {
			return nil, fmt.Errorf("%w: %q leaves the folder", ErrInvalidPath, f.Path)
		}
		target := filepath.Join(dst, local)
		if err := fsys.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return nil, err
		}
		fh, err := fsys.Create(target, 0o644)
		if err != nil {
			return nil, err
		}
		return syncedFile{fh}, nil
	})
	if err != nil {
		_ = fsys.RemoveAll(dst)
		return Info{}, err
	}
	return info, nil
}

// Walk checks r exactly as VerifyArchive does and copies the content of each
// file of the manifest, in manifest order, to the writer open returns for
// it, which Walk closes. The content is hashed on the way: when Walk fails,
// a writer may already hold bytes that do not match, and the caller must
// drop everything it wrote (the web export cuts its answer).
func Walk(r io.Reader, id string, maxSize int64, open func(File) (io.WriteCloser, error)) (Info, error) {
	if open == nil {
		return Info{}, errors.New("version: Walk needs an open function")
	}
	return verify(r, id, maxSize, open)
}

// syncedFile flushes the file to disk before closing it.
type syncedFile struct{ f savefs.File }

func (s syncedFile) Write(p []byte) (int, error) { return s.f.Write(p) }

func (s syncedFile) Close() error {
	if err := s.f.Sync(); err != nil {
		_ = s.f.Close()
		return err
	}
	return s.f.Close()
}

// verify checks the archive; for each file of the manifest, when open is
// not nil, the content is also copied to what open returns, which verify
// closes. The content is hashed on the way: a writer may hold bytes that
// turn out not to match, and the caller must then drop them.
func verify(r io.Reader, id string, maxSize int64, open func(File) (io.WriteCloser, error)) (Info, error) {
	if !protocol.ValidVersionID(id) {
		return Info{}, ErrInvalidID
	}
	stream := &budgetReader{}
	guard := &zstdGuard{r: r, produced: func() int64 { return stream.total }}
	zr, err := zstd.NewReader(guard, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxWindow(maxWindow))
	if err != nil {
		return Info{}, fmt.Errorf("%w: %w", ErrMismatch, err)
	}
	defer zr.Close()
	stream.r = zr
	tr := tar.NewReader(stream)

	stream.left = maxHeaderBytes
	hdr, err := tr.Next()
	if err != nil {
		return Info{}, fmt.Errorf("%w: no manifest: %w", ErrMismatch, err)
	}
	if hdr.Name != ManifestName || hdr.Size < 0 || hdr.Size > MaxManifestBytes {
		return Info{}, fmt.Errorf("%w: the first member must be %s of at most %d bytes", ErrMismatch, ManifestName, MaxManifestBytes)
	}
	if err := checkHeader(hdr, ManifestName, hdr.Size); err != nil {
		return Info{}, fmt.Errorf("%w: %w", ErrMismatch, err)
	}
	stream.left = hdr.Size
	raw, err := io.ReadAll(tr)
	if err != nil {
		return Info{}, fmt.Errorf("%w: read manifest: %w", ErrMismatch, err)
	}
	if idOf(raw) != id {
		return Info{}, fmt.Errorf("%w: the manifest digest is not the version id", ErrMismatch)
	}
	m, err := decodeManifest(raw)
	if err != nil {
		return Info{}, err
	}
	files := m.Files

	for _, f := range files {
		if scope.Denied(f.Path) {
			return Info{}, fmt.Errorf("%w: %q", ErrForbidden, f.Path)
		}
	}
	if len(files) == 0 {
		return Info{}, ErrEmpty
	}
	var total int64
	for _, f := range files {
		if f.Size > math.MaxInt64-total {
			return Info{}, ErrTooLarge
		}
		total += f.Size
	}
	if total > maxSize {
		return Info{}, fmt.Errorf("%w: %d bytes, at most %d", ErrTooLarge, total, maxSize)
	}

	for i, f := range files {
		stream.left = maxHeaderBytes
		hdr, err := tr.Next()
		if err != nil {
			return Info{}, fmt.Errorf("%w: member %d (%q) is missing: %w", ErrMismatch, i+1, f.Path, err)
		}
		if err := checkHeader(hdr, FilesPrefix+f.Path, f.Size); err != nil {
			return Info{}, fmt.Errorf("%w: member %d: %w", ErrMismatch, i+1, err)
		}
		stream.left = f.Size
		h := sha256.New()
		n, err := copyMember(h, tr, f, open)
		if err != nil {
			return Info{}, err
		}
		if n != f.Size || hex.EncodeToString(h.Sum(nil)) != f.SHA256 {
			return Info{}, fmt.Errorf("%w: content of %q does not match", ErrMismatch, f.Path)
		}
	}
	stream.left = maxHeaderBytes
	if _, err := tr.Next(); !errors.Is(err, io.EOF) {
		if err == nil {
			return Info{}, fmt.Errorf("%w: unexpected extra member", ErrMismatch)
		}
		return Info{}, fmt.Errorf("%w: after the last member: %w", ErrMismatch, err)
	}
	stream.left = maxTrailingBytes
	if _, err := io.Copy(zeroOnly{}, stream); err != nil {
		return Info{}, fmt.Errorf("%w: end of stream: %w", ErrMismatch, err)
	}
	if !guard.ended() {
		return Info{}, errUnfinished
	}
	return Info{FileCount: len(files), SizeBytes: total}, nil
}

// copyMember hashes the content of one member into h and, when open is not
// nil, copies it to the writer open returns.
func copyMember(h io.Writer, tr io.Reader, f File, open func(File) (io.WriteCloser, error)) (int64, error) {
	if open == nil {
		n, err := io.Copy(h, tr)
		if err != nil {
			return n, fmt.Errorf("%w: read %q: %w", ErrMismatch, f.Path, err)
		}
		return n, nil
	}
	w, err := open(f)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(io.MultiWriter(h, w), tr)
	cerr := w.Close()
	if err != nil {
		return n, fmt.Errorf("%w: read %q: %w", ErrMismatch, f.Path, err)
	}
	return n, cerr
}

// decodeManifest parses a manifest and checks that it is portable, then
// canonical. Portability comes first so that a path such as "a:b", which
// ValidPath also refuses as a drive, is reported as not portable.
func decodeManifest(raw []byte) (Manifest, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		return Manifest{}, fmt.Errorf("%w: manifest: %w", ErrMismatch, err)
	}
	if dec.More() {
		return Manifest{}, fmt.Errorf("%w: data after the manifest", ErrMismatch)
	}
	ps := make([]string, len(m.Files))
	for i, f := range m.Files {
		ps[i] = f.Path
	}
	if err := CheckPortable(ps); err != nil {
		return Manifest{}, err
	}
	canonical, err := m.Canonical()
	if err != nil {
		return Manifest{}, fmt.Errorf("%w: %w", ErrMismatch, err)
	}
	if !bytes.Equal(canonical, raw) {
		return Manifest{}, fmt.Errorf("%w: the manifest is not canonical", ErrMismatch)
	}
	return m, nil
}
