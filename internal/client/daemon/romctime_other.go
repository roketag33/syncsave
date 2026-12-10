//go:build !linux

package daemon

import "os"

// changeTime is 0 outside Linux: the cache of ROM hashes judges a file by
// its size, its modification time and os.SameFile (the file index of
// Windows).
func changeTime(os.FileInfo) int64 { return 0 }
