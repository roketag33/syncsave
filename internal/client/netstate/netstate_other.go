//go:build !linux

package netstate

// WifiUp is false outside Linux: the handhelds that need it run Linux.
func WifiUp() bool { return false }
