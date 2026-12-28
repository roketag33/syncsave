package version

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"

	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/core/scope"
)

// FileName is the path, in a Version, of the only file of a Save of one
// file (story 3.5): a RetroArch save is named after its ROM on each Device,
// so its Version names it canonically, and each Device writes it back
// under its own name.
const FileName = "save.srm"

// BuildFile returns the manifest of a Save of one file: dir/file, listed
// under name. The manifest is empty when the file is absent or holds no byte
// (melonDS for Android creates an empty file before the first save, and an
// emulator that truncates its file before it writes leaves one for a moment:
// neither is a progress to send, story 3.7), or when the deny list of the
// Core refuses it (counted in Excluded, never opened). A
// file that is not regular, a symbolic link among them, fails with
// ErrInvalidPath. Only the bytes of the file count: they are hashed as they
// are, compressed or not (AD-10).
func BuildFile(dir, file, name string) (Manifest, error) {
	return BuildFileOn(savefs.Host{}, dir, file, name)
}

// BuildFileOn is BuildFile for a save folder of fsys.
func BuildFileOn(fsys savefs.FS, dir, file, name string) (Manifest, error) {
	m := Manifest{Format: Format, Files: []File{}}
	if file == "" || file != filepath.Base(file) || file == "." || file == ".." {
		return Manifest{}, fmt.Errorf("%w: %q is not a file name", ErrInvalidPath, file)
	}
	if err := ValidPath(name); err != nil {
		return Manifest{}, err
	}
	p := filepath.Join(dir, file)
	info, err := fsys.Lstat(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		// The folder itself must exist: a missing folder is not an empty Save.
		if _, derr := fsys.Stat(dir); derr != nil {
			return Manifest{}, derr
		}
		return m, nil
	case err != nil:
		return Manifest{}, err
	case !info.Mode().IsRegular():
		return Manifest{}, fmt.Errorf("%w: %q is not a regular file", ErrInvalidPath, file)
	}
	if scope.Denied(file) {
		m.excluded++
		return m, nil
	}
	sum, size, err := hashSameFile(fsys, p, info)
	if err != nil {
		return Manifest{}, err
	}
	if size == 0 {
		return m, nil
	}
	f := File{Path: name, Size: size, SHA256: sum}
	if name != file {
		f.src = file
	}
	m.Files = append(m.Files, f)
	return m, nil
}

// hashSameFile hashes the file at p, which must be the regular file seen as
// info (os.Lstat): a file replaced by a link, or by another file, between
// the two (follow-up review of story 3.5) fails with ErrInvalidPath, so
// that a Version never holds the bytes of a file the link points to.
func hashSameFile(fsys savefs.FS, p string, info fs.FileInfo) (string, int64, error) {
	fh, err := fsys.OpenSame(p, info)
	if errors.Is(err, savefs.ErrReplaced) {
		return "", 0, fmt.Errorf("%w: %q changed while it was read", ErrInvalidPath, filepath.Base(p))
	}
	if err != nil {
		return "", 0, err
	}
	defer fh.Close()
	h := sha256.New()
	n, err := io.Copy(h, fh)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}
