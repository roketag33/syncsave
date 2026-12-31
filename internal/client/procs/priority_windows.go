//go:build windows

package procs

import "golang.org/x/sys/windows"

func yield() error {
	return windows.SetPriorityClass(windows.CurrentProcess(), windows.BELOW_NORMAL_PRIORITY_CLASS)
}
