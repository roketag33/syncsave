//go:build linux

package procs

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// running reads /proc: the target of /proc/<pid>/exe, or the first word of
// /proc/<pid>/cmdline when the link cannot be read (another user's
// process, a kernel thread).
func running() (map[string]bool, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, fmt.Errorf("procs: read /proc: %w", err)
	}
	set := map[string]bool{}
	for _, e := range entries {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		dir := filepath.Join("/proc", e.Name())
		if exe, err := os.Readlink(filepath.Join(dir, "exe")); err == nil {
			add(set, filepath.Base(trimDeleted(exe)))
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, "cmdline"))
		if err != nil || len(raw) == 0 {
			continue // the process ended, or it is a kernel thread
		}
		if i := bytes.IndexByte(raw, 0); i >= 0 {
			raw = raw[:i]
		}
		add(set, filepath.Base(string(raw)))
	}
	return set, nil
}

// trimDeleted drops the " (deleted)" the kernel appends to the link of an
// executable replaced on disk.
func trimDeleted(p string) string {
	const suffix = " (deleted)"
	if len(p) > len(suffix) && p[len(p)-len(suffix):] == suffix {
		return p[:len(p)-len(suffix)]
	}
	return p
}
