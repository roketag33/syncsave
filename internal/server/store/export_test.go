package store

import "time"

// SetClock replaces the Service clock of s, for tests.
func SetClock(s *Store, now func() time.Time) { s.now = now }

// PruneLockKey is the advisory lock key of PruneHistory, for tests that
// hold it as another Service instance would.
const PruneLockKey = pruneLockKey
