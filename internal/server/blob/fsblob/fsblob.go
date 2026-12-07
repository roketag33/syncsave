// Package fsblob is the file driver of blob.Store: each key is a file under
// a root folder, written to a temporary sibling, synced, then hard-linked
// into place, so that a reader never sees a partial blob and a key, once
// written, is never written again (AD-12).
package fsblob

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/roketag33/syncsave/internal/server/blob"
)

// tempPrefix starts the name of temporary files; keys never start with a
// dot, so a temporary file never shadows a blob.
const tempPrefix = ".tmp-"

// Store keeps blobs under a root folder.
type Store struct {
	root string
}

var _ blob.Store = (*Store)(nil)

// New returns a store rooted at root, created if missing (mode 0700).
func New(root string) (*Store, error) {
	if root == "" {
		return nil, errors.New("fsblob: empty root")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("fsblob: %w", err)
	}
	if err := os.MkdirAll(abs, 0o700); err != nil {
		return nil, fmt.Errorf("fsblob: create root: %w", err)
	}
	fi, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("fsblob: %w", err)
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("fsblob: root %q is not a folder", abs)
	}
	return &Store{root: abs}, nil
}

func (s *Store) path(key string) (string, error) {
	if err := blob.ValidateKey(key); err != nil {
		return "", err
	}
	return filepath.Join(s.root, filepath.FromSlash(key)), nil
}

// Put reads r to its end into a temporary file next to the blob, syncs it
// and links it under key with a hard link, then removes the temporary
// name. A hard link never replaces an existing file, unlike a rename
// (os.Rename replaces on every OS): when key already holds a blob, the
// link fails, Put keeps the stored blob (AD-12) and returns its size.
// Hard links work on the file systems of the Service: ext4 and the other
// Linux file systems of a Docker volume, and NTFS for development.
func (s *Store) Put(ctx context.Context, key string, r io.Reader) (int64, error) {
	p, err := s.path(key)
	if err != nil {
		return 0, err
	}
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return 0, fmt.Errorf("fsblob: create folder: %w", err)
	}
	tmp, err := os.CreateTemp(dir, tempPrefix+"*")
	if err != nil {
		return 0, fmt.Errorf("fsblob: create temporary file: %w", err)
	}
	closed := false
	defer func() {
		if !closed {
			_ = tmp.Close()
		}
		// The blob, when linked, keeps its content under key.
		_ = os.Remove(tmp.Name())
	}()
	n, err := io.Copy(tmp, &ctxReader{ctx: ctx, r: r})
	if err != nil {
		return 0, err
	}
	if err := tmp.Sync(); err != nil {
		return 0, fmt.Errorf("fsblob: sync: %w", err)
	}
	closed = true
	if err := tmp.Close(); err != nil {
		return 0, fmt.Errorf("fsblob: close: %w", err)
	}
	err = os.Link(tmp.Name(), p)
	switch {
	case err == nil:
		syncDir(dir)
		return n, nil
	case errors.Is(err, fs.ErrExist):
		fi, err := os.Stat(p)
		if err != nil {
			return 0, fmt.Errorf("fsblob: %w", err)
		}
		return fi.Size(), nil
	default:
		return 0, fmt.Errorf("fsblob: link the blob (the blob folder must support hard links): %w", err)
	}
}

// syncDir makes the rename durable where the OS allows it.
func syncDir(dir string) {
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	_ = d.Sync() // not supported on every OS; the rename is done anyway
	_ = d.Close()
}

// Get opens the blob.
func (s *Store) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	p, err := s.path(key)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f, err := os.Open(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, blob.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("fsblob: %w", err)
	}
	return f, nil
}

// Stat returns the size of the blob.
func (s *Store) Stat(ctx context.Context, key string) (int64, error) {
	p, err := s.path(key)
	if err != nil {
		return 0, err
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	fi, err := os.Stat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, blob.ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("fsblob: %w", err)
	}
	if !fi.Mode().IsRegular() {
		return 0, blob.ErrNotFound
	}
	return fi.Size(), nil
}

// Delete removes the blob.
func (s *Store) Delete(ctx context.Context, key string) error {
	p, err := s.path(key)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("fsblob: %w", err)
	}
	return nil
}

// TempFiles lists the temporary files left under the root. Tests use it to
// check that a failed Put leaves nothing behind.
func (s *Store) TempFiles() ([]string, error) {
	var out []string
	err := filepath.WalkDir(s.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasPrefix(d.Name(), tempPrefix) {
			out = append(out, p)
		}
		return nil
	})
	return out, err
}

// ctxReader stops reading once the context is done.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}
