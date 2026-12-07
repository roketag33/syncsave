//go:build !windows

package state

import (
	"fmt"
	"os"
)

// Protect keeps the state folder for its owner only (AD-03): it holds the
// device token. Outside Windows the folder gets mode 0700, wherever it is;
// profileDir is not used.
func Protect(dir, profileDir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create state folder: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return fmt.Errorf("protect the state folder: %w", err)
	}
	return nil
}
