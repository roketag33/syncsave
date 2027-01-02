//go:build !windows && !linux && !darwin

package procs

import (
	"errors"
	"fmt"
)

func running() (map[string]bool, error) {
	return nil, fmt.Errorf("procs: %w", errors.ErrUnsupported)
}

func folder(string) string { return "" }
