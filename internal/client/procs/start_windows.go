//go:build windows

package procs

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

func program(name string) string {
	dir := folder(name)
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, name)
}

// start starts an executable, out of the job of this process when it has one
// that allows it: a job may end what it holds.
func start(program string, args []string) (<-chan struct{}, error) {
	if !filepath.IsAbs(program) || !strings.EqualFold(filepath.Ext(program), ".exe") {
		return nil, errors.New("procs: not an executable")
	}
	const detached = windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS
	var err error
	for _, flags := range []uint32{detached | windows.CREATE_BREAKAWAY_FROM_JOB, detached} {
		cmd := exec.Command(program, args...)
		cmd.Dir = filepath.Dir(program)
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags}
		if err = cmd.Start(); err == nil {
			return wait(cmd), nil
		}
		if !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			break
		}
	}
	return nil, err
}
