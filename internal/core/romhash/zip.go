package romhash

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/roketag33/syncsave/internal/core/savefs"
)

// A ROM in a .zip archive (follow-up review of story 3.5) is hashed when the
// archive holds exactly one entry of an extension its Adapter accepts: the
// hash is the one of that entry, read at most MaxBytes after its header, as
// the hash of the same ROM out of the archive. A .7z archive stays a ROM
// that is not found. Its path, for File and the cache of the Daemon, is the
// path of the archive, '#', then the name of the entry, as a playlist of
// RetroArch names it.

// Errors of a ROM in an archive.
var (
	// ErrNoEntry: the archive holds no entry of an accepted extension, or
	// not the named one.
	ErrNoEntry = errors.New("romhash: no ROM in the archive")
	// ErrAmbiguous: the archive holds several entries of an accepted
	// extension: which one is the ROM is unknown.
	ErrAmbiguous = errors.New("romhash: several ROMs in the archive")
	// ErrUnsafeEntry: the name of an entry is not a plain relative path.
	ErrUnsafeEntry = errors.New("romhash: unsafe name of an entry of the archive")
	// ErrEmpty: less than MinBytes is left of the ROM after its header.
	ErrEmpty = errors.New("romhash: ROM empty or too small")
)

// archiveSep separates the archive and its entry in the path of a ROM in an
// archive.
const archiveSep = "#"

// IsZip reports whether p names a .zip archive, by its extension.
func IsZip(p string) bool {
	return strings.EqualFold(filepath.Ext(p), ".zip")
}

// ArchivePath returns the path of the entry of a .zip archive, as File
// reads it.
func ArchivePath(archive, entry string) string {
	return archive + archiveSep + entry
}

// SplitArchive returns the archive and the entry of a path of ArchivePath;
// ok is false for any other path.
func SplitArchive(p string) (archive, entry string, ok bool) {
	i := strings.LastIndex(p, archiveSep)
	if i <= 0 || !IsZip(p[:i]) || !safeEntry(p[i+1:]) {
		return "", "", false
	}
	return p[:i], p[i+1:], true
}

// safeEntry reports whether the name of an entry is a plain relative path:
// '/'-separated, no "." or ".." segment, not absolute, no backslash nor
// drive. The entry is only read, never written: this keeps the name of an
// entry from ever naming a path out of the archive.
func safeEntry(name string) bool {
	return name != "" && fs.ValidPath(name) && !strings.ContainsAny(name, `\:`)
}

// ZipEntry returns the only entry of the archive whose extension is one of
// exts (lower case, with the dot). want, when not empty, is the entry a
// playlist names: it must be that only entry.
func ZipEntry(archive string, exts []string, want string) (string, error) {
	return ZipEntryOn(savefs.Host{}, archive, exts, want)
}

// ZipEntryOn is ZipEntry through a driver.
func ZipEntryOn(fsys savefs.FS, archive string, exts []string, want string) (string, error) {
	zr, err := openZip(fsys, archive)
	if err != nil {
		return "", err
	}
	defer zr.Close()
	var found []string
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || !slices.Contains(exts, strings.ToLower(path.Ext(f.Name))) {
			continue
		}
		if !safeEntry(f.Name) {
			return "", fmt.Errorf("%w: %q", ErrUnsafeEntry, f.Name)
		}
		found = append(found, f.Name)
	}
	switch {
	case len(found) == 0:
		return "", ErrNoEntry
	case len(found) > 1:
		return "", ErrAmbiguous
	case want != "" && found[0] != want:
		return "", ErrNoEntry
	}
	return found[0], nil
}

// hashZip hashes the entry of a .zip archive by rule.
func hashZip(fsys savefs.FS, rule, archive, entry string) (string, error) {
	zr, err := openZip(fsys, archive)
	if err != nil {
		return "", err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name != entry || f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		defer rc.Close()
		// hashReader reads a header and MaxBytes at most: a large or
		// forged entry is never read whole.
		size := int64(f.UncompressedSize64)
		if size < 0 {
			size = 0
		}
		return hashFile(rule, rc, size)
	}
	return "", ErrNoEntry
}

// zipArchive is an open .zip archive.
type zipArchive struct {
	*zip.Reader
	io.Closer
}

// openZip opens a .zip archive, which must be a regular file read in any
// order. An archive whose entry names are not local paths opens anyway
// (zip.ErrInsecurePath, under GODEBUG zipinsecurepath=0): ZipEntry judges
// each name itself, and no entry is ever extracted.
func openZip(fsys savefs.FS, archive string) (*zipArchive, error) {
	info, err := fsys.Stat(archive)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("romhash: %s is not a regular file", info.Name())
	}
	f, err := fsys.Open(archive)
	if err != nil {
		return nil, err
	}
	r, ok := f.(io.ReaderAt)
	if !ok {
		_ = f.Close()
		return nil, errors.New("romhash: the archive can only be read forwards")
	}
	if info, err = statOf(fsys, f, archive); err != nil {
		_ = f.Close()
		return nil, err
	}
	zr, err := zip.NewReader(r, info.Size())
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) || zr == nil {
		_ = f.Close()
		return nil, err
	}
	return &zipArchive{zr, f}, nil
}
