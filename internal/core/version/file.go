package version

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/roketag33/syncsave/internal/core/scope"
)

// FileName is the path, in a Version, of the only file of a Save of one
// file (story 3.5): a RetroArch save is named after its ROM on each Device,
// so its Version names it canonically, and each Device writes it back
// under its own name.
const FileName = "save.srm"

// BuildFile returns the manifest of a Save of one file: dir/file, listed
// under name. The manifest is empty when the file is absent, or when the
// deny list of the Core refuses it (counted in Excluded, never opened). A
// file that is not regular, a symbolic link among them, fails with
// ErrInvalidPath. Only the bytes of the file count: they are hashed as they
// are, compressed or not (AD-10).
func BuildFile(dir, file, name string) (Manifest, error) {
	m := Manifest{Format: Format, Files: []File{}}
	if file == "" || file != filepath.Base(file) || file == "." || file == ".." {
		return Manifest{}, fmt.Errorf("%w: %q is not a file name", ErrInvalidPath, file)
	}
	if err := ValidPath(name); err != nil {
		return Manifest{}, err
	}
	p := filepath.Join(dir, file)
	info, err := os.Lstat(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		// The folder itself must exist: a missing folder is not an empty Save.
		if _, derr := os.Stat(dir); derr != nil {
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
	sum, size, err := hashFile(p)
	if err != nil {
		return Manifest{}, err
	}
	f := File{Path: name, Size: size, SHA256: sum}
	if name != file {
		f.src = file
	}
	m.Files = append(m.Files, f)
	return m, nil
}
