//go:build unix

package main

import (
	"os"
	"syscall"
)

// execBinary replaces this process by the binary at path, with argv and
// the environment of this process (story 6.4).
func execBinary(path string, argv []string) error {
	return syscall.Exec(path, argv, os.Environ())
}
