//go:build !linux && !darwin

package daemon

import "os"

// changeTime is 0 outside Linux and macOS: the cache of ROM hashes judges a file by
// its size, its modification time and os.SameFile (the file index of
// Windows).
func changeTime(os.FileInfo) int64 { return 0 }
