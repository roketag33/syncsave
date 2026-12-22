// Package releases reads the published client binaries (AD-24, story 4.1)
// from a folder mounted read-only on the Service (SYNCSAVE_RELEASES_DIR).
// The founder fills it with the output of `release-tool sign`:
// manifest.json, the signed envelope, and the binaries it names.
//
// The Service serves the files WITHOUT checking the signature of the
// manifest, which it reads only to know their names: the Daemon checks the
// signature, then the size and the SHA-256 of a binary, itself. The
// download page (story 4.7) shows only what Published returns, whose
// signature is checked. Nothing is rewritten and no
// date is used. Every file is opened through an os.Root, so that neither a
// name nor a symbolic link leads out of the folder. Errors hold no path.
package releases

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/roketag33/syncsave/internal/core/releasesign"
)

// ErrNotFound reports that nothing is published, or that the published
// manifest names no file of that name, or that this file is missing.
var ErrNotFound = errors.New("releases: not found")

// errTooLarge reports a manifest.json larger than
// releasesign.MaxEnvelopeBytes: a broken publication, not an absent one.
var errTooLarge = fmt.Errorf("releases: %s is larger than %d bytes", releasesign.ManifestFileName, releasesign.MaxEnvelopeBytes)

// Dir is a release folder. It is read again at each call: the founder may
// replace its content at any time.
type Dir struct {
	dir string
}

// New returns the release folder dir, an absolute path.
func New(dir string) *Dir { return &Dir{dir: dir} }

// Manifest returns the exact bytes of manifest.json, at most
// releasesign.MaxEnvelopeBytes; ErrNotFound when the folder or the file is
// absent, or when manifest.json is not a regular file.
func (d *Dir) Manifest(ctx context.Context) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	root, err := d.openRoot()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return readManifest(root)
}

// Open opens the file name and returns it with its size. The name must be
// a valid file name of a manifest (releasesign.ValidFileName) and be named
// by the published manifest, which is read without checking its signature;
// otherwise, or when the file is absent or not a regular file, Open returns
// ErrNotFound. The caller closes the file.
func (d *Dir) Open(ctx context.Context, name string) (io.ReadSeekCloser, int64, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	if !releasesign.ValidFileName(name) {
		return nil, 0, ErrNotFound
	}
	root, err := d.openRoot()
	if err != nil {
		return nil, 0, err
	}
	// Files opened through the root stay open once it is closed.
	defer root.Close()
	env, err := readManifest(root)
	if err != nil {
		return nil, 0, err
	}
	// A manifest that does not read names no file.
	m, err := releasesign.PeekManifest(env)
	if err != nil {
		return nil, 0, ErrNotFound
	}
	if _, ok := m.Named(name); !ok {
		return nil, 0, ErrNotFound
	}
	f, fi, err := openRegular(root, name)
	if err != nil {
		return nil, 0, err
	}
	return f, fi.Size(), nil
}

// Published is a release whose manifest is signed by a trusted key.
type Published struct {
	// Version is the version of the manifest.
	Version string
	// Files are the files of the manifest found in the folder with the size
	// it gives, in the order of the manifest.
	Files []releasesign.File
	// Missing are the names of the files that are absent, not regular, or of
	// another size: a publication under way, or a broken one.
	Missing []string
}

// Published reads the published manifest, checks its signature with keys,
// then keeps the files it names that the folder holds with the size it
// gives (E04-REQ-113). It never reads the content of a binary: a page calls
// it at each visit, and a binary may weigh hundreds of megabytes. The error
// is ErrNotFound when nothing is published, a *releasesign.Error when the
// manifest is refused.
func (d *Dir) Published(ctx context.Context, keys *releasesign.KeySet) (Published, error) {
	if err := ctx.Err(); err != nil {
		return Published{}, err
	}
	root, err := d.openRoot()
	if err != nil {
		return Published{}, err
	}
	defer root.Close()
	env, err := readManifest(root)
	if err != nil {
		return Published{}, err
	}
	checked, err := releasesign.Check(env, keys)
	if err != nil {
		return Published{}, err
	}
	p := Published{Version: checked.Manifest.Version}
	for _, f := range checked.Manifest.Files {
		// Root.Stat follows links inside the folder only, as Open does.
		fi, err := root.Stat(f.Name)
		if err != nil || !fi.Mode().IsRegular() || fi.Size() != f.Size {
			p.Missing = append(p.Missing, f.Name)
			continue
		}
		p.Files = append(p.Files, f)
	}
	return p, nil
}

// openRoot opens the folder; ErrNotFound when it does not exist.
func (d *Dir) openRoot() (*os.Root, error) {
	root, err := os.OpenRoot(d.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, withoutPath(err)
	}
	return root, nil
}

// readManifest reads manifest.json in root.
func readManifest(root *os.Root) ([]byte, error) {
	f, fi, err := openRegular(root, releasesign.ManifestFileName)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if fi.Size() > releasesign.MaxEnvelopeBytes {
		return nil, errTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(f, releasesign.MaxEnvelopeBytes+1))
	if err != nil {
		return nil, withoutPath(err)
	}
	if len(data) > releasesign.MaxEnvelopeBytes {
		return nil, errTooLarge
	}
	return data, nil
}

// openRegular opens name in root when it is a regular file, or a symbolic
// link to a regular file inside the folder. Anything else is ErrNotFound: a
// missing file, a link that leads out of the folder or nowhere, a folder, a
// device or a named pipe, which is never opened.
func openRegular(root *os.Root, name string) (*os.File, fs.FileInfo, error) {
	// Root.Stat follows links inside the folder only.
	fi, err := root.Stat(name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || isLink(root, name) {
			return nil, nil, ErrNotFound
		}
		return nil, nil, withoutPath(err)
	}
	if !fi.Mode().IsRegular() {
		return nil, nil, ErrNotFound
	}
	f, err := root.Open(name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || isLink(root, name) {
			return nil, nil, ErrNotFound
		}
		return nil, nil, withoutPath(err)
	}
	// The file may have been replaced between the two calls.
	fi, err = f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, nil, withoutPath(err)
	}
	if !fi.Mode().IsRegular() {
		_ = f.Close()
		return nil, nil, ErrNotFound
	}
	return f, fi, nil
}

// isLink reports whether name in root is a symbolic link.
func isLink(root *os.Root, name string) bool {
	fi, err := root.Lstat(name)
	return err == nil && fi.Mode()&fs.ModeSymlink != 0
}

// withoutPath drops the path that an *fs.PathError or an *os.LinkError
// repeats, so that no log of the Service holds one.
func withoutPath(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return fmt.Errorf("releases: %s: %w", pe.Op, pe.Err)
	}
	var le *os.LinkError
	if errors.As(err, &le) {
		return fmt.Errorf("releases: %s: %w", le.Op, le.Err)
	}
	return fmt.Errorf("releases: %w", err)
}
