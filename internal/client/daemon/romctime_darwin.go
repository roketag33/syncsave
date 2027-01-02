//go:build darwin

package daemon

import (
	"os"
	"syscall"
)

// changeTime returns the change time of a file (st_ctime) in nanoseconds: see
// romctime_linux.go.
func changeTime(info os.FileInfo) int64 {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0
	}
	return st.Ctimespec.Sec*1e9 + st.Ctimespec.Nsec
}
