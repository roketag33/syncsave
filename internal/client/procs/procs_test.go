package procs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// E02-REQ-26: the list holds the executable of this very process, in lower
// case and without folder.
func TestRunningListsThisProcess(t *testing.T) {
	set, err := Running()
	if errors.Is(err, errors.ErrUnsupported) {
		t.Skip("no process list on this system")
	}
	if err != nil {
		t.Fatalf("Running: %v", err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	name := strings.ToLower(filepath.Base(exe))
	if !set[name] {
		t.Errorf("%q not in the %d running executables", name, len(set))
	}
	for n := range set {
		if n != strings.ToLower(n) || strings.ContainsAny(n, `/\`) {
			t.Errorf("name %q is not a lower-case base name", n)
		}
	}
}
