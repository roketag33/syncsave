//go:build darwin

package procs

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

// TestMain: started again by a test under the name of an emulator, this
// program only waits for the end of its input.
func TestMain(m *testing.M) {
	if os.Getenv("SYNCSAVE_TEST_EMULATOR") == "1" {
		os.Stdout.WriteString("ready\n")
		_, _ = io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// INV-3: an emulator of macOS that runs is seen under its whole name, longer
// than the 16 characters macOS keeps in its list, with the folder that holds
// its application; once closed, it is not.
func TestRunningSeesAnApplication(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const name = "Zelda64Recompiled"
	exe := filepath.Join(dir, "Any name.app", "Contents", "MacOS", name)
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, raw, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), "SYNCSAVE_TEST_EMULATOR=1")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(out).ReadString('\n'); err != nil {
		t.Fatalf("the program did not start: %q, %v", line, err)
	}
	set, err := Running()
	if err != nil || !set["zelda64recompiled"] || !Has(set, name) {
		t.Errorf("%s is not seen running (%v)", name, err)
	}
	if got := Folder(name); got != dir {
		t.Errorf("folder = %q, want %q", got, dir)
	}
	if pids, err := Under(filepath.Join(dir, "Any name.app")); err != nil || !slices.Equal(pids, []int{cmd.Process.Pid}) {
		t.Errorf("Under = %v, %v, want %d", pids, err, cmd.Process.Pid)
	}
	in.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if set, err := Running(); err != nil || Has(set, name) {
		t.Errorf("%s is still seen running (%v)", name, err)
	}
}
