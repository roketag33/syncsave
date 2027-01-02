//go:build !darwin

package macapp

import "errors"

func (i *Install) system() {}

// Launch is for macOS only.
func Launch(Install) error { return errors.New("no application to install on this system") }
