//go:build !linux

package console

import "errors"

// OpenDisplay fails outside Linux.
func OpenDisplay() (Display, error) {
	return nil, errors.New("the console display needs Linux")
}
