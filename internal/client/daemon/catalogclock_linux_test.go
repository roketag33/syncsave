//go:build linux

package daemon

import "testing"

// E03-REQ-07, INV-16: on Linux the clock of the catalogue reads
// CLOCK_BOOTTIME, which never moves back.
func TestCatalogClockReadsBootTimeOnLinux(t *testing.T) {
	if _, err := readBootTime(); err != nil {
		t.Skipf("CLOCK_BOOTTIME is not available here: %v", err)
	}
	c := newCatalogClock()
	if _, ok := c.(*bootClock); !ok {
		t.Fatalf("newCatalogClock = %T, want a *bootClock on CLOCK_BOOTTIME", c)
	}
	a := c.Now()
	b := c.Now()
	if a < 0 || b < a {
		t.Errorf("Now = %v then %v: the clock moved back", a, b)
	}
}
