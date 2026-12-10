//go:build !linux

package console

import "errors"

// OpenInput fails outside Linux.
func OpenInput(keys map[string]uint16) (Input, error) {
	return nil, errors.New("the console buttons need Linux")
}
