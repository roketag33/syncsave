package store

import "time"

// SetClock replaces the Service clock of s, for tests.
func SetClock(s *Store, now func() time.Time) { s.now = now }
