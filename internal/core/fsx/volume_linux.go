package fsx

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// volume is the id the file system gives itself, kept across a restart by most
// of them, else the number of its device.
func volume(dir string) string {
	var fs unix.Statfs_t
	if err := unix.Statfs(dir, &fs); err == nil && fs.Fsid.Val != [2]int32{} {
		return fmt.Sprintf("fs-%x-%x", uint32(fs.Fsid.Val[0]), uint32(fs.Fsid.Val[1]))
	}
	var st unix.Stat_t
	if err := unix.Stat(dir, &st); err != nil {
		return ""
	}
	return fmt.Sprintf("dev-%x", st.Dev)
}
