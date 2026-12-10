// Package buildinfo holds the version of the SyncSave binaries.
package buildinfo

import (
	"fmt"
	"time"
)

// Version is the version of the Daemon. Release builds set it with
// -ldflags "-X github.com/roketag33/syncsave/internal/buildinfo.Version=...".
var Version = "0.1.0-dev"

// BuildDate is the build time of the binary, RFC 3339. Release builds set it
// with -ldflags "-X github.com/roketag33/syncsave/internal/buildinfo.BuildDate=...".
var BuildDate = ""

// sourceDate is a lower bound of the build time of any binary built from
// this source: the date of the story that added BuildTime. It stands in when
// BuildDate is not set.
var sourceDate = time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)

// Packaging tells how this Daemon was delivered (story 4.1): "desktop" when
// it ships inside the installer of the desktop application (NSIS on
// Windows, AppImage on Linux), "" for the Daemon alone. The CI sets it with
// -ldflags "-X github.com/roketag33/syncsave/internal/buildinfo.Packaging=desktop";
// the Daemon updates itself with the file of the same kind.
var Packaging = ""

// ServiceURL is the address of the Service this build talks to by default
// (story 4.5): the desktop application creates or joins an account without
// asking for it. Packaging sets it with
// -ldflags "-X github.com/roketag33/syncsave/internal/buildinfo.ServiceURL=https://...";
// SYNCSAVE_SERVER_URL overrides it, and "" leaves the Daemon without one.
var ServiceURL = ""

// Client returns the value of the SyncSave-Client header:
// "syncsave/<version> (<goos>/<goarch>)".
func Client(goos, goarch string) string {
	return fmt.Sprintf("syncsave/%s (%s/%s)", Version, goos, goarch)
}

// BuildTime returns the build time of the binary: BuildDate when it reads
// as RFC 3339 and is not before the source date, else the source date. It
// is one of the three floors of the bounded wall clock of AD-16, which
// serves TLS and the offline licence only (INV-16).
func BuildTime() time.Time { return buildTime(BuildDate) }

func buildTime(date string) time.Time {
	t, err := time.Parse(time.RFC3339, date)
	if err != nil || t.Before(sourceDate) {
		return sourceDate
	}
	return t.UTC()
}
