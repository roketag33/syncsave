// Package netstate tells whether the Wi-Fi of a Linux handheld is up, from
// the state of its network interfaces in sysfs (story 6.2). It reads the
// kernel's view of the links only: it never probes the storage of the
// player nor the Service to detect the network (AD-17).
package netstate

import (
	"os"
	"path/filepath"
	"strings"
)

// SysfsRoot is the root of sysfs.
const SysfsRoot = "/sys"

// WifiUpIn reports whether a wireless interface (wl*) of the sysfs at root
// is up: its operstate reads "up", or "unknown", which the kernel gives for
// an interface in service whose driver does not report its link. Such a
// console would otherwise never look for an update (story 6.4), which it has
// no other way to get; a try without network only fails.
func WifiUpIn(root string) bool {
	paths, err := filepath.Glob(filepath.Join(root, "class", "net", "wl*", "operstate"))
	if err != nil {
		return false
	}
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if s := strings.TrimSpace(string(data)); s == "up" || s == "unknown" {
			return true
		}
	}
	return false
}
