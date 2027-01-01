//go:build !windows && !linux && !darwin

package procs

import "errors"

func program(string) string { return "" }

func start(string, []string) (<-chan struct{}, error) {
	return nil, errors.New("procs: no program is started on this system")
}
