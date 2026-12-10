package daemon

import "os"

// SetCreateTemp replaces the creation of the temporary file of a download,
// for tests; the returned function puts the default back.
func SetCreateTemp(f func(dir, pattern string) (*os.File, error)) func() {
	createTemp = f
	return func() { createTemp = os.CreateTemp }
}

// MaxSessionAge is maxSessionAge, for tests.
const MaxSessionAge = maxSessionAge

// Unlocked reports whether no operation holds the lock of o now, without
// waiting for it.
func Unlocked(o *Ops) bool {
	if !o.mu.TryLock() {
		return false
	}
	o.mu.Unlock()
	return true
}

// LockOps holds the lock of the operations of o, as a synchronisation that
// uploads or writes a Save does, until the returned function is called.
func LockOps(o *Ops) func() {
	o.mu.Lock()
	return o.mu.Unlock
}

// SetProposeOnly makes the identity of the Saves for which f answers true
// only proposed, as a key family without an internal id would (story 3.3).
func SetProposeOnly(o *Ops, f func(adapter, ref string) bool) { o.proposeOnly = f }
