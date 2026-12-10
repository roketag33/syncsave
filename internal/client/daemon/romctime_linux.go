//go:build linux

package daemon

import (
	"os"
	"syscall"
)

// changeTime returns the change time of a file (st_ctim) in nanoseconds:
// every write and every rename onto the path moves it, and no program sets
// it back, unlike the modification time. It only spares hashing a ROM again
// (romHashes), never decides between two Versions (INV-6).
func changeTime(info os.FileInfo) int64 {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0
	}
	return int64(st.Ctim.Sec)*1e9 + int64(st.Ctim.Nsec)
}
