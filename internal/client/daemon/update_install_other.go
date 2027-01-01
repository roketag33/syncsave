//go:build !windows

package daemon

import "errors"

// launchDetached is used for the NSIS installer of Windows only: elsewhere a
// desktop file replaces the AppImage instead.
func launchDetached(func(error), string, ...string) error {
	return errors.New("no installer to launch on this system")
}
