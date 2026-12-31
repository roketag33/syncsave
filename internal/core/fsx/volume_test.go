package fsx

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestVolume(t *testing.T) {
	dir := t.TempDir()
	here := Volume(dir)
	if here == "" && (runtime.GOOS == "linux" || runtime.GOOS == "windows") {
		t.Fatal("the system does not tell the disk of a folder")
	}
	if got := Volume(filepath.Join(dir, "not", "there")); got != here {
		t.Errorf("a folder that does not exist: %q, its parent %q", got, here)
	}
	if got := Volume(dir); got != here {
		t.Errorf("%q, then %q", here, got)
	}
	if runtime.GOOS == "linux" {
		if proc := Volume("/proc"); proc == here {
			t.Errorf("two file systems have the same name %q", proc)
		}
	}
}
