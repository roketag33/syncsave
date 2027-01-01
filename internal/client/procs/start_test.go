package procs

import (
	"slices"
	"testing"
)

// Another program never gets the libraries of our AppImage.
func TestWithoutAppImage(t *testing.T) {
	got := withoutAppImage([]string{
		"HOME=/home/p", "APPDIR=/tmp/.mount_Sync", "APPIMAGE=/home/p/SyncSave.AppImage", "ARGV0=SyncSave", "OWD=/home/p",
		"PATH=/tmp/.mount_Sync/usr/bin:/usr/bin", "LD_LIBRARY_PATH=/tmp/.mount_Sync/usr/lib:/tmp/.mount_Sync/lib",
		"XDG_DATA_DIRS=/tmp/.mount_Sync/usr/share:/usr/share:/tmp/.mount_SyncOther", "EMPTY=",
	})
	want := []string{"HOME=/home/p", "PATH=/usr/bin", "XDG_DATA_DIRS=/usr/share:/tmp/.mount_SyncOther", "EMPTY="}
	if !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
	plain := []string{"PATH=/usr/bin", "LD_LIBRARY_PATH=/opt/x"}
	if got := withoutAppImage(plain); !slices.Equal(got, plain) {
		t.Errorf("%q", got)
	}
}
