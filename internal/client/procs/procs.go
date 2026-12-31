// Package procs lists the executables that run on this computer, so that
// the Daemon never writes a save folder while its emulator runs
// (E02-REQ-26) and notices when an emulator closes (E02-REQ-36).
package procs

import "strings"

// Running returns the set of the executable names of the running
// processes, in lower case, without folder ("eden.exe", "lichii"). An error
// means the list cannot be read: callers then assume that an emulator runs.
func Running() (map[string]bool, error) { return running() }

// Folder returns the folder of the executable of a running process, by its
// name, "" when it is not known.
func Folder(name string) string { return folder(name) }

func add(set map[string]bool, name string) {
	if name = strings.ToLower(strings.TrimSpace(name)); name != "" {
		set[name] = true
	}
}
