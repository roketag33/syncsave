//go:build !linux

package console

// WifiUp is false outside Linux: the console application runs on Linux
// handhelds only.
func WifiUp() bool { return false }
