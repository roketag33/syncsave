package console

import (
	"os"
	"path/filepath"
	"strings"
)

// sysfsRoot is the root of sysfs; tests point it at a directory of theirs.
var sysfsRoot = "/sys"

// wifiUpIn reports whether a wireless interface (wl*) of the sysfs at root
// is up.
func wifiUpIn(root string) bool {
	paths, err := filepath.Glob(filepath.Join(root, "class", "net", "wl*", "operstate"))
	if err != nil {
		return false
	}
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err == nil && strings.TrimSpace(string(data)) == "up" {
			return true
		}
	}
	return false
}
