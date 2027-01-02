//go:build !linux && !darwin

package daemon

import "time"

// defaultBootTime is the monotonic clock of the process outside Linux and macOS: the
// first synchronisation is then measured within one process (INV-16).
func defaultBootTime() func() (time.Duration, error) {
	c := newProcessClock()
	return func() (time.Duration, error) { return c.Now(), nil }
}

// defaultBootID is an id drawn when the process starts.
func defaultBootID() func() string {
	id := processBootID()
	return func() string { return id }
}
