//go:build darwin

package daemon

import (
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// defaultBootTime reads CLOCK_MONOTONIC_RAW: the time since the system
// started, sleep included; not a date (INV-16).
func defaultBootTime() func() (time.Duration, error) { return readBootTime }

// defaultBootID reads the id macOS draws at each start, else an id drawn when
// the process starts.
func defaultBootID() func() string {
	fallback := processBootID()
	return func() string {
		id, err := unix.Sysctl("kern.bootsessionuuid")
		if id = strings.TrimSpace(id); err == nil && id != "" {
			return id
		}
		return fallback
	}
}
