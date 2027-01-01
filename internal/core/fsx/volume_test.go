package fsx

import (
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestVolume(t *testing.T) {
	dir := t.TempDir()
	here := Volume(dir)
	if here == "" && (slices.Contains([]string{"linux", "windows", "darwin"}, runtime.GOOS)) {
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

func TestOtherVolume(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"fs-1-2", "fs-1-2", false},
		{"fs-1-2", "uuid-6438-3532", true},
		{"uuid-6438-3532", "uuid-A1B2-0001", true},
		{"fs-1-2", "type-6969", true},
		{"dev-b301", "dev-b309", true},
		{"vol-1", "vol-2", true},
		// udev was not ready, or is since: the same disk may have both names.
		{"uuid-6438-3532", "dev-b301", false},
		{"dev-b301", "uuid-6438-3532", false},
		{"", "fs-1-2", false},
		{"fs-1-2", "", false},
	} {
		if got := OtherVolume(tc.a, tc.b); got != tc.want {
			t.Errorf("OtherVolume(%q, %q) = %v", tc.a, tc.b, got)
		}
	}
}
