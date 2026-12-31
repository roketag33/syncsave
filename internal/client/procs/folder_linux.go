//go:build linux

package procs

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// folder reads the link of the executable of the process. The one of an
// AppImage is in the place where it is mounted, which holds no save.
func folder(name string) string {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		exe, err := os.Readlink(filepath.Join("/proc", e.Name(), "exe"))
		if exe = trimDeleted(exe); err == nil && strings.EqualFold(filepath.Base(exe), name) {
			return filepath.Dir(exe)
		}
	}
	return ""
}
