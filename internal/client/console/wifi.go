package console

import "github.com/roketag33/syncsave/internal/client/netstate"

// sysfsRoot is the root of sysfs; tests point it at a directory of theirs.
var sysfsRoot = netstate.SysfsRoot

// wifiUpIn reports whether a wireless interface (wl*) of the sysfs at root
// is up; the rule is shared with the Daemon (package netstate, story 6.2).
func wifiUpIn(root string) bool { return netstate.WifiUpIn(root) }
