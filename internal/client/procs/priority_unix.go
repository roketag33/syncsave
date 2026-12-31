//go:build unix

package procs

import "golang.org/x/sys/unix"

// yieldNice is the nice value of a background program.
const yieldNice = 10

func yield() error { return unix.Setpriority(unix.PRIO_PROCESS, 0, yieldNice) }
