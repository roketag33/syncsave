package fsx

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Attributes of getattrlist(2), <sys/attr.h>.
const (
	attrBitMapCount = 5
	attrVolInfo     = 0x80000000
	attrVolUUID     = 0x00040000
)

// attrList is struct attrlist.
type attrList struct {
	bitmapCount, reserved         uint16
	common, vol, dir, file, forks uint32
}

// volume is the id of the disk that holds dir: the UUID of its volume, which
// stays when the disk is plugged in again, or the kind of a share of the
// network, which has none.
func volume(dir string) string {
	var fs unix.Statfs_t
	if unix.Statfs(dir, &fs) != nil {
		return ""
	}
	if id, ok := volumeUUID(unix.ByteSliceToString(fs.Mntonname[:])); ok {
		return fmt.Sprintf("%s%x", volumeNamed, id)
	}
	if fs.Flags&unix.MNT_LOCAL != 0 {
		return ""
	}
	return "type-" + unix.ByteSliceToString(fs.Fstypename[:])
}

// volumeUUID asks for the UUID of the volume mounted at mount.
func volumeUUID(mount string) ([16]byte, bool) {
	name, err := unix.BytePtrFromString(mount)
	if err != nil {
		return [16]byte{}, false
	}
	list := attrList{bitmapCount: attrBitMapCount, vol: attrVolInfo | attrVolUUID}
	var answer struct {
		length uint32
		id     [16]byte
	}
	_, _, errno := syscall.Syscall6(unix.SYS_GETATTRLIST, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&list)),
		uintptr(unsafe.Pointer(&answer)), unsafe.Sizeof(answer), 0, 0)
	return answer.id, errno == 0 && answer.length == uint32(unsafe.Sizeof(answer)) && answer.id != [16]byte{}
}
