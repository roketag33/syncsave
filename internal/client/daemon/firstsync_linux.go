//go:build linux

package daemon

import (
	"os"
	"strings"
	"time"
)

// defaultBootTime reads CLOCK_BOOTTIME: the time since the system started,
// suspension included; not a date (INV-16).
func defaultBootTime() func() (time.Duration, error) { return readBootTime }

// defaultBootID reads the id the kernel draws at each boot, else an id
// drawn when the process starts.
func defaultBootID() func() string {
	fallback := processBootID()
	return func() string {
		raw, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
		if id := strings.TrimSpace(string(raw)); err == nil && id != "" {
			return id
		}
		return fallback
	}
}
