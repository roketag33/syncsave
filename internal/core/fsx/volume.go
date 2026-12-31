package fsx

import (
	"os"
	"path/filepath"
	"strings"
)

// The two names a disk may have on one system, whether udev knows it yet.
const (
	volumeNamed    = "uuid-"
	volumeNumbered = "dev-"
)

// OtherVolume reports whether two names given by Volume are those of two
// disks. It is false when nothing tells.
func OtherVolume(a, b string) bool {
	if a == "" || b == "" || a == b {
		return false
	}
	named := func(a, b string) bool {
		return strings.HasPrefix(a, volumeNamed) && strings.HasPrefix(b, volumeNumbered)
	}
	return !named(a, b) && !named(b, a)
}

// Volume names the disk that holds dir, or its nearest parent when dir does
// not exist: a mount point whose disk was taken away is on another one. It is
// "" when the system does not tell. It is only ever compared with another one
// of the same device.
func Volume(dir string) string {
	for {
		if _, err := os.Stat(dir); err == nil {
			return volume(dir)
		}
		up := filepath.Dir(dir)
		if up == dir {
			return ""
		}
		dir = up
	}
}
