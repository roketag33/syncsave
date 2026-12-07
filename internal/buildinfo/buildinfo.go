// Package buildinfo holds the version of the SyncSave binaries.
package buildinfo

import "fmt"

// Version is the version of the Daemon. Release builds set it with
// -ldflags "-X github.com/roketag33/syncsave/internal/buildinfo.Version=...".
var Version = "0.1.0-dev"

// Client returns the value of the SyncSave-Client header:
// "syncsave/<version> (<goos>/<goarch>)".
func Client(goos, goarch string) string {
	return fmt.Sprintf("syncsave/%s (%s/%s)", Version, goos, goarch)
}
