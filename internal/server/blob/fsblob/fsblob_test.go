package fsblob

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/roketag33/syncsave/internal/server/blob"
	"github.com/roketag33/syncsave/internal/server/blob/blobtest"
)

// E02-REQ-13, INV-11: the file driver passes the common suite.
func TestFSBlobConformance(t *testing.T) {
	blobtest.Run(t, func(t *testing.T) blob.Store {
		s, err := New(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		return s
	})
}

// E02-REQ-13: a key is a file under the root; a failed write leaves no
// temporary file.
func TestFSBlobLayout(t *testing.T) {
	root := t.TempDir()
	s, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	key := "syncsave/0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b/v/ab/abcd.tar.zst"
	if _, err := s.Put(context.Background(), key, bytes.NewReader([]byte("x"))); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(key)))
	if err != nil || string(got) != "x" {
		t.Fatalf("file under the root = %q, %v", got, err)
	}

	boom := errors.New("boom")
	if _, err := s.Put(context.Background(), key+".2", &errReader{err: boom}); !errors.Is(err, boom) {
		t.Fatalf("Put = %v", err)
	}
	temps, err := s.TempFiles()
	if err != nil {
		t.Fatal(err)
	}
	if len(temps) != 0 {
		t.Errorf("temporary files left: %v", temps)
	}
}

func TestNewRejectsAFile(t *testing.T) {
	f := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(f, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(f); err == nil {
		t.Error("New on a file: expected an error")
	}
	if _, err := New(""); err == nil {
		t.Error("New with an empty root: expected an error")
	}
}

type errReader struct{ err error }

func (e *errReader) Read([]byte) (int, error) { return 0, e.err }
