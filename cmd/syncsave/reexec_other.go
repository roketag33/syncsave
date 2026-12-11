//go:build !unix

package main

import "errors"

// execBinary is for the muOS package only: no other system replaces a
// running Daemon by exec (story 6.4).
func execBinary(string, []string) error {
	return errors.New("this system cannot run the installed update by exec")
}
