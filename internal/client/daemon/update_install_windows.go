//go:build windows

package daemon

import (
	"os/exec"
	"syscall"
)

// detachedProcess is DETACHED_PROCESS: the installer has no console and
// outlives the Daemon, which stops after the update.
const detachedProcess = 0x00000008

// launchDetached starts the verified installer in its own process group,
// detached from the Daemon, and does not wait for it.
func launchDetached(path string, args ...string) error {
	cmd := exec.Command(path, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP | detachedProcess,
		HideWindow:    true,
	}
	if err := cmd.Start(); err != nil {
		return pathless(err)
	}
	return cmd.Process.Release()
}
