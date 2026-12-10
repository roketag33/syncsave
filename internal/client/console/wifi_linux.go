//go:build linux

package console

// WifiUp reports whether a wireless interface of this device is up.
func WifiUp() bool { return wifiUpIn(sysfsRoot) }
