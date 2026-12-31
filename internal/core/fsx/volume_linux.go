package fsx

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// byUUID is where udev links the disks by the id given when they were
// formatted; the firmware of a handheld may not have it.
const byUUID = "/dev/disk/by-uuid"

// volume is the id of the disk that holds dir, the most lasting there is: the
// one of an ext or btrfs file system, the one of udev for another disk, else
// the number of its device, or the kind of a file system that has none (the
// network, a memory).
func volume(dir string) string {
	var fs unix.Statfs_t
	var st unix.Stat_t
	if unix.Statfs(dir, &fs) != nil || unix.Stat(dir, &st) != nil {
		return ""
	}
	kind, dev := uint32(fs.Type), uint64(st.Dev)
	switch {
	case (kind == unix.EXT4_SUPER_MAGIC || kind == unix.BTRFS_SUPER_MAGIC) && fs.Fsid.Val != [2]int32{}:
		return fmt.Sprintf("fs-%x-%x", uint32(fs.Fsid.Val[0]), uint32(fs.Fsid.Val[1]))
	case unix.Major(dev) == 0:
		return fmt.Sprintf("type-%x", kind)
	}
	links, _ := os.ReadDir(byUUID)
	for _, l := range links {
		var disk unix.Stat_t
		if unix.Stat(filepath.Join(byUUID, l.Name()), &disk) == nil && uint64(disk.Rdev) == dev {
			return volumeNamed + l.Name()
		}
	}
	return fmt.Sprintf("%s%x", volumeNumbered, dev)
}
