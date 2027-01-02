//go:build darwin

package daemon

import (
	"time"

	"golang.org/x/sys/unix"
)

// newCatalogClock returns the clock of the rhythm of the catalogue check on
// macOS: CLOCK_MONOTONIC_RAW, monotonic and counting the time asleep, or the
// monotonic clock of the process, which stops then.
func newCatalogClock() Clock { return newBootClock(readBootTime, newProcessClock()) }

// readBootTime reads CLOCK_MONOTONIC_RAW: the time since the system started,
// sleep included. It is not a date.
func readBootTime() (time.Duration, error) {
	var ts unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_MONOTONIC_RAW, &ts); err != nil {
		return 0, err
	}
	return time.Duration(ts.Nano()), nil
}
