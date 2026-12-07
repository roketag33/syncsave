//go:build windows

package procs

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// running walks a snapshot of the processes (CreateToolhelp32Snapshot).
func running() (map[string]bool, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("procs: snapshot: %w", err)
	}
	defer windows.CloseHandle(snap)
	set := map[string]bool{}
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	err = windows.Process32First(snap, &e)
	for err == nil {
		add(set, windows.UTF16ToString(e.ExeFile[:]))
		err = windows.Process32Next(snap, &e)
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, fmt.Errorf("procs: walk the snapshot: %w", err)
	}
	return set, nil
}
