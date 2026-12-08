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
