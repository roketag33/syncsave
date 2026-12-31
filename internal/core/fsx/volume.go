package fsx

import (
	"os"
	"path/filepath"
)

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
