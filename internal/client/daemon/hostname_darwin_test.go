package daemon

import (
	"os/exec"
	"strings"
	"testing"
)

func TestTheNameOfThisMac(t *testing.T) {
	out, err := exec.Command("/usr/sbin/scutil", "--get", "ComputerName").Output()
	want := strings.TrimSpace(string(out))
	if err != nil || want == "" {
		t.Skip("this Mac has no name")
	}
	if got, err := defaultHostname(); err != nil || got != want {
		t.Errorf("defaultHostname() = %q, %v, want %q", got, err, want)
	}
}
