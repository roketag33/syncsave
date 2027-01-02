package macapp

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/roketag33/syncsave/internal/client/procs"
	"golang.org/x/sys/unix"
)

// system fills what Install does to this Mac.
func (i *Install) system() {
	i.Under = procs.Under
	i.Signal = func(pid int, hard bool) error {
		sig := syscall.SIGTERM
		if hard {
			sig = syscall.SIGKILL
		}
		return syscall.Kill(pid, sig)
	}
	i.Open = func(app string, background bool) error {
		args := []string{app}
		if background {
			// Neither in front nor shown, as with the session (rest.rs).
			args = []string{"-g", "-j", app, "--args", "--background"}
		}
		return exec.Command("/usr/bin/open", args...).Run()
	}
	i.Swap = func(a, b string) error { return unix.RenamexNp(a, b, unix.RENAME_SWAP) }
}

// Launch starts the install outside the application, which it stops: a copy of
// this Daemon, in a session of its own.
func Launch(i Install) error {
	dir := filepath.Join(i.StateDir, WorkDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return errors.New("no folder for the install")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(exe)
	if err != nil {
		return errors.New("the Daemon cannot be read")
	}
	helper := filepath.Join(dir, "syncsave-install")
	// A file of its own each time: macOS remembers the signature of a file.
	_ = os.Remove(helper)
	if err := os.WriteFile(helper, raw, 0o700); err != nil {
		return errors.New("the copy of the Daemon cannot be written")
	}
	log, err := os.OpenFile(filepath.Join(dir, "install.log"), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return errors.New("the log of the install cannot be written")
	}
	defer log.Close()
	args := []string{"install-app", "--app", i.App, "--next", i.Next, "--version", i.Version, "--state-dir", i.StateDir}
	if i.Background {
		args = append(args, "--background")
	}
	cmd := exec.Command(helper, args...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = "/", log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return errors.New("the install cannot start")
	}
	return cmd.Process.Release()
}
