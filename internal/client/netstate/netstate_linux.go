//go:build linux

package netstate

// WifiUp reports whether a wireless interface of this device is up.
func WifiUp() bool { return WifiUpIn(SysfsRoot) }
