// Package blobtest is the conformance suite of blob.Store. Every driver,
// present (fsblob) or future (S3, Garage), must pass it:
//
//	func TestConformance(t *testing.T) {
//		blobtest.Run(t, func(t *testing.T) blob.Store { return newDriver(t) })
//	}
package blobtest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"testing"

	"github.com/roketag33/syncsave/internal/server/blob"
)

const key = "syncsave/0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b/v/ab/ab12.tar.zst"

// Run runs the suite; newStore returns an empty store for each subtest.
func Run(t *testing.T, newStore func(t *testing.T) blob.Store) {
	ctx := context.Background()

	t.Run("RoundTrip", func(t *testing.T) {
		s := newStore(t)
		content := bytes.Repeat([]byte("save data "), 1000)
		n, err := s.Put(ctx, key, bytes.NewReader(content))
		if err != nil || n != int64(len(content)) {
			t.Fatalf("Put = %d, %v; want %d, nil", n, err, len(content))
		}
		if size, err := s.Stat(ctx, key); err != nil || size != int64(len(content)) {
			t.Errorf("Stat = %d, %v; want %d", size, err, len(content))
		}
		if got := read(t, s, key); !bytes.Equal(got, content) {
			t.Errorf("Get returned %d bytes, want the %d written", len(got), len(content))
		}
	})

	t.Run("EmptyBlob", func(t *testing.T) {
		s := newStore(t)
		if n, err := s.Put(ctx, key, bytes.NewReader(nil)); err != nil || n != 0 {
			t.Fatalf("Put = %d, %v", n, err)
		}
		if got := read(t, s, key); len(got) != 0 {
			t.Errorf("Get = %q, want empty", got)
		}
	})

	t.Run("RewriteIsIdempotent", func(t *testing.T) {
		s := newStore(t)
		for i := 0; i < 3; i++ {
			if _, err := s.Put(ctx, key, bytes.NewReader([]byte("same"))); err != nil {
				t.Fatalf("Put %d: %v", i, err)
			}
		}
		if got := read(t, s, key); string(got) != "same" {
			t.Errorf("Get = %q, want %q", got, "same")
		}
	})

	t.Run("ReaderFailureLeavesNoTrace", func(t *testing.T) {
		s := newStore(t)
		boom := errors.New("connection lost")
		if _, err := s.Put(ctx, key, &failingReader{data: []byte("partial"), err: boom}); !errors.Is(err, boom) {
			t.Fatalf("Put = %v, want the reader error", err)
		}
		if _, err := s.Stat(ctx, key); !errors.Is(err, blob.ErrNotFound) {
			t.Errorf("Stat after failed Put = %v, want ErrNotFound", err)
		}
		if _, err := s.Get(ctx, key); !errors.Is(err, blob.ErrNotFound) {
			t.Errorf("Get after failed Put = %v, want ErrNotFound", err)
		}

		// A failed rewrite keeps the old content.
		if _, err := s.Put(ctx, key, bytes.NewReader([]byte("old"))); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Put(ctx, key, &failingReader{data: []byte("new"), err: boom}); !errors.Is(err, boom) {
			t.Fatalf("Put = %v, want the reader error", err)
		}
		if got := read(t, s, key); string(got) != "old" {
			t.Errorf("Get after failed rewrite = %q, want %q", got, "old")
		}
	})

	t.Run("CanceledContextLeavesNoTrace", func(t *testing.T) {
		s := newStore(t)
		cctx, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := s.Put(cctx, key, bytes.NewReader([]byte("x"))); err == nil {
			t.Fatal("Put with a canceled context: expected an error")
		}
		if _, err := s.Stat(ctx, key); !errors.Is(err, blob.ErrNotFound) {
			t.Errorf("Stat = %v, want ErrNotFound", err)
		}
	})

	t.Run("MissingKey", func(t *testing.T) {
		s := newStore(t)
		if _, err := s.Get(ctx, key); !errors.Is(err, blob.ErrNotFound) {
			t.Errorf("Get = %v, want ErrNotFound", err)
		}
		if _, err := s.Stat(ctx, key); !errors.Is(err, blob.ErrNotFound) {
			t.Errorf("Stat = %v, want ErrNotFound", err)
		}
		if err := s.Delete(ctx, key); err != nil {
			t.Errorf("Delete of a missing key = %v, want nil", err)
		}
	})

	t.Run("Delete", func(t *testing.T) {
		s := newStore(t)
		if _, err := s.Put(ctx, key, bytes.NewReader([]byte("x"))); err != nil {
			t.Fatal(err)
		}
		if err := s.Delete(ctx, key); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		if _, err := s.Get(ctx, key); !errors.Is(err, blob.ErrNotFound) {
			t.Errorf("Get after Delete = %v, want ErrNotFound", err)
		}
	})

	t.Run("InvalidKeys", func(t *testing.T) {
		s := newStore(t)
		for _, k := range []string{
			"", "/a", "a/", "a//b", "../a", "a/../b", "a/./b", ".hidden", "a/.tmp-x",
			"A/b", "a b", `a\b`, "a/b\x00", "é",
		} {
			if _, err := s.Put(ctx, k, bytes.NewReader([]byte("x"))); !errors.Is(err, blob.ErrInvalidKey) {
				t.Errorf("Put(%q) = %v, want ErrInvalidKey", k, err)
			}
			if _, err := s.Get(ctx, k); !errors.Is(err, blob.ErrInvalidKey) {
				t.Errorf("Get(%q) = %v, want ErrInvalidKey", k, err)
			}
			if _, err := s.Stat(ctx, k); !errors.Is(err, blob.ErrInvalidKey) {
				t.Errorf("Stat(%q) = %v, want ErrInvalidKey", k, err)
			}
			if err := s.Delete(ctx, k); !errors.Is(err, blob.ErrInvalidKey) {
				t.Errorf("Delete(%q) = %v, want ErrInvalidKey", k, err)
			}
		}
	})

	t.Run("ConcurrentPutsOnTheSameKey", func(t *testing.T) {
		s := newStore(t)
		const writers = 8
		contents := make([][]byte, writers)
		for i := range contents {
			contents[i] = bytes.Repeat([]byte(fmt.Sprintf("writer %d ", i)), 5000)
		}
		var wg sync.WaitGroup
		errs := make(chan error, writers)
		for i := 0; i < writers; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				if _, err := s.Put(ctx, key, bytes.NewReader(contents[i])); err != nil {
					errs <- err
				}
			}(i)
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Errorf("concurrent Put: %v", err)
		}
		got := read(t, s, key)
		for _, c := range contents {
			if bytes.Equal(got, c) {
				return
			}
		}
		t.Errorf("Get returned %d bytes that match no single writer", len(got))
	})
}

func read(t *testing.T, s blob.Store, k string) []byte {
	t.Helper()
	rc, err := s.Get(context.Background(), k)
	if err != nil {
		t.Fatalf("Get(%q): %v", k, err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("read %q: %v", k, err)
	}
	return b
}

// failingReader returns data, then err.
type failingReader struct {
	data []byte
	err  error
}

func (f *failingReader) Read(p []byte) (int, error) {
	if len(f.data) == 0 {
		return 0, f.err
	}
	n := copy(p, f.data)
	f.data = f.data[n:]
	return n, nil
}
