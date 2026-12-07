package lock

import (
	"errors"
	"path/filepath"
	"testing"
)

// E02-REQ-21: a second holder is refused without waiting; the lock can be
// taken again once released.
func TestAcquireIsExclusive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "syncsave.lock")
	first, err := Acquire(path)
	if err != nil {
		t.Fatal(err)
	}
	if second, err := Acquire(path); !errors.Is(err, ErrLocked) {
		_ = second.Release()
		t.Fatalf("second Acquire: %v, want ErrLocked", err)
	}
	if err := first.Release(); err != nil {
		t.Fatal(err)
	}
	again, err := Acquire(path)
	if err != nil {
		t.Fatalf("Acquire after Release: %v", err)
	}
	if err := again.Release(); err != nil {
		t.Fatal(err)
	}
	if err := again.Release(); err != nil {
		t.Errorf("second Release: %v", err)
	}
}

func TestAcquireMissingFolder(t *testing.T) {
	if _, err := Acquire(filepath.Join(t.TempDir(), "missing", "syncsave.lock")); err == nil || errors.Is(err, ErrLocked) {
		t.Errorf("Acquire in a missing folder: %v", err)
	}
}
