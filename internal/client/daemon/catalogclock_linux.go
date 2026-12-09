//go:build linux

package daemon

import (
	"time"

	"golang.org/x/sys/unix"
)

// newCatalogClock returns the clock of the rhythm of the catalogue check on
// Linux (Steam Deck, handhelds, then Android): CLOCK_BOOTTIME, monotonic
// and counting the time asleep, or the monotonic clock of the process when
// the kernel does not give it.
// Delegated decision of the user: CLOCK_BOOTTIME on Linux.
func newCatalogClock() Clock { return newBootClock(readBootTime, newProcessClock()) }

// readBootTime reads CLOCK_BOOTTIME: the time since the system started,
// suspension included. It is not a date.
func readBootTime() (time.Duration, error) {
	var ts unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &ts); err != nil {
		return 0, err
	}
	return time.Duration(ts.Nano()), nil
}
