package conform

import (
	"os"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/core/savefs"
)

// targets are the file system itself, and the file system seen as a driver
// that is not Native: the path of the Core on a documents provider.
func targets(t *testing.T) map[string]*Target {
	t.Helper()
	outside := func(name string, data []byte) error { return os.WriteFile(name, data, 0o644) }
	emulated := NewProbe(savefs.Host{})
	emulated.Emulated = true
	return map[string]*Target{
		"file system":     {FS: savefs.Host{}, Root: t.TempDir(), Local: t.TempDir(), Outside: outside, Logf: t.Logf},
		"emulated driver": {FS: strict{emulated}, Root: t.TempDir(), Local: t.TempDir(), Outside: outside, Logf: t.Logf},
	}
}

// strict refuses to rename onto a name in use, as savefs.FS asks of a driver
// that is not Native.
type strict struct{ *Probe }

func (s strict) Rename(oldName, newName string) error {
	if _, err := s.Lstat(newName); err == nil {
		return os.ErrExist
	}
	return s.Probe.Rename(oldName, newName)
}

func TestCases(t *testing.T) {
	for name, target := range targets(t) {
		for _, c := range Cases() {
			t.Run(name+"/"+c.Name, func(t *testing.T) {
				t.Parallel()
				if err := c.Run(target); err != nil {
					t.Error(err)
				}
			})
		}
	}
}

// INV-3, INV-7: a write that dies anywhere leaves the old or the new version
// whole once recovered, and the old one in the vault with the new one.
func TestNoOverwriteCrashAnywhere(t *testing.T) {
	for name, target := range targets(t) {
		for _, kind := range []string{KindFolder, KindFile} {
			t.Run(name+"/"+kind, func(t *testing.T) {
				t.Parallel()
				if err := Crash(target, kind); err != nil {
					t.Error(err)
				}
			})
		}
	}
}

func TestNoOverwriteRandom(t *testing.T) {
	seed := uint64(time.Now().UnixNano())
	t.Logf("seed %d", seed)
	for name, target := range targets(t) {
		for _, kind := range []string{KindFolder, KindFile} {
			t.Run(name+"/"+kind, func(t *testing.T) {
				t.Parallel()
				if err := Random(target, kind, seed, 120); err != nil {
					t.Error(err)
				}
			})
		}
	}
}

func TestMeasure(t *testing.T) {
	for name, target := range targets(t) {
		measured, written, err := Measure(target, 200, 20<<20)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		t.Logf("%s: measured in %v, written in %v", name, measured, written)
	}
}
