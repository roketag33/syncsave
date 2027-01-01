//go:build !linux && !darwin

package daemon

// newCatalogClock returns the clock of the rhythm of the catalogue check
// outside Linux and macOS: the monotonic clock of the process (INV-16).
func newCatalogClock() Clock { return newProcessClock() }
