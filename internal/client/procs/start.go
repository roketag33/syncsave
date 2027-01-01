package procs

import (
	"path"
	"strings"
)

// FlatpakPrefix starts a program installed by Flatpak: its id follows.
const FlatpakPrefix = "flatpak:"

// Program returns what starts again the program of a running process, by its
// name: the path of its executable, of its application on macOS, of its AppImage
// on Linux, or FlatpakPrefix and its id. "" when it is not known.
func Program(name string) string { return program(name) }

// Start starts a program that Program gave, with its arguments, in the folder
// of its executable, as a double click does. No shell reads them. The program
// does not end with this one. ended is closed when the program ends, or sooner
// when the system starts it by another one.
func Start(program string, args []string) (ended <-chan struct{}, err error) {
	return start(program, args)
}

// withoutAppImage returns the environment env without what an AppImage added to
// it for itself, which this program passes on: another program would load the
// libraries of ours.
func withoutAppImage(env []string) []string {
	dir := ""
	for _, e := range env {
		if v, ok := strings.CutPrefix(e, "APPDIR="); ok {
			dir = strings.TrimSuffix(v, "/")
		}
	}
	if !path.IsAbs(dir) || dir == "/" {
		return env
	}
	inside := func(p string) bool { return p == dir || strings.HasPrefix(p, dir+"/") }
	var out []string
	for _, e := range env {
		k, v, _ := strings.Cut(e, "=")
		switch k {
		case "APPDIR", "APPIMAGE", "ARGV0", "OWD":
			continue
		}
		if !strings.Contains(v, dir) {
			out = append(out, e)
			continue
		}
		var kept []string
		for p := range strings.SplitSeq(v, ":") {
			if !inside(p) {
				kept = append(kept, p)
			}
		}
		if v = strings.Join(kept, ":"); v != "" {
			out = append(out, k+"="+v)
		}
	}
	return out
}
