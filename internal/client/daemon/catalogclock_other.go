//go:build !linux

package daemon

// newCatalogClock returns the clock of the rhythm of the catalogue check
// outside Linux: the monotonic clock of the process (INV-16).
func newCatalogClock() Clock { return newProcessClock() }
