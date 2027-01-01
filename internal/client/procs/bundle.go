package procs

import (
	"path"
	"strings"
)

// bundleFolder is the folder that stands for the one of the executable of an
// application of macOS: the one that holds the application, where a portable
// emulator keeps its data, and not the inside of the application. An
// application that macOS runs from a temporary copy (App Translocation) has
// nothing beside it: "".
func bundleFolder(exe string) string {
	if strings.Contains(exe, "/AppTranslocation/") {
		return ""
	}
	dir := path.Dir(exe)
	if app, inside := strings.CutSuffix(dir, "/Contents/MacOS"); inside && strings.HasSuffix(strings.ToLower(app), ".app") {
		return path.Dir(app)
	}
	return dir
}

// shortName is the length at which macOS cuts the name of a process
// (MAXCOMLEN), and cutName ends such a name in the set: the whole one could
// not be read.
const (
	shortName = 16
	cutName   = "\x00"
)

// Has reports whether the executable name is in a set given by Running. A
// name that the system cut, of a process that says no more, counts for every
// longer name it begins: an emulator that may run does run.
func Has(set map[string]bool, name string) bool {
	name = strings.ToLower(name)
	return set[name] || len(name) > shortName && set[name[:shortName]+cutName]
}
