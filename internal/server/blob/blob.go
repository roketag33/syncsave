// Package blob is the portable storage interface of the Service (AD-12,
// INV-11): the Service reaches the archives of Versions only through Store.
// The file driver (fsblob) serves the MVP on a Docker volume
// (delegated decision of 2026-12-07, OQ-29: no MinIO); an S3 driver may come later. Every
// driver must pass the conformance suite of package blobtest.
package blob

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Errors returned by every driver.
var (
	ErrNotFound   = errors.New("blob: not found")
	ErrInvalidKey = errors.New("blob: invalid key")
)

// Store keeps immutable blobs under '/'-separated keys.
type Store interface {
	// Put reads r to its end, stores its content under key and returns the
	// size of the blob under key. Keys are immutable (AD-12): when key
	// already holds a blob, Put leaves it unchanged and returns its size
	// with no error; a key names one Version, so the stored blob is an
	// archive of that Version. Put is atomic: readers see no blob or a
	// whole one, never a partial one, and an error (from r or the driver)
	// leaves no trace of the new content.
	Put(ctx context.Context, key string, r io.Reader) (int64, error)
	// Get opens the content of key, or returns ErrNotFound.
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	// Stat returns the size of key, or ErrNotFound.
	Stat(ctx context.Context, key string) (int64, error)
	// Delete removes key. Deleting a missing key is not an error.
	Delete(ctx context.Context, key string) error
}

// ValidateKey checks a key: non-empty segments of [a-z0-9._-] separated by
// '/', none starting with a dot (no "." nor ".."), at most 1024 bytes.
func ValidateKey(key string) error {
	if key == "" || len(key) > 1024 {
		return fmt.Errorf("%w: %q", ErrInvalidKey, key)
	}
	for _, seg := range strings.Split(key, "/") {
		if seg == "" || seg[0] == '.' {
			return fmt.Errorf("%w: %q", ErrInvalidKey, key)
		}
		for i := 0; i < len(seg); i++ {
			c := seg[i]
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-') {
				return fmt.Errorf("%w: %q", ErrInvalidKey, key)
			}
		}
	}
	return nil
}
