package daemon

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/roketag33/syncsave/internal/client/macapp"
	"github.com/roketag33/syncsave/internal/core/releasesign"
	"github.com/roketag33/syncsave/packaging/cfw/muos"
)

// SystemInstaller installs a verified file on this device (story 4.1):
//
//   - a daemon file replaces the executable of this Daemon: the file is
//     copied to <exe>.new, then <exe> becomes <exe>.old and <exe>.new
//     becomes <exe>; if the second rename fails, <exe>.old goes back in
//     place. The old executable is removed when it can be (on Windows, a
//     running executable can be renamed but not removed: it goes at the
//     next update). systemd (Restart=always) or the application starts
//     the new one after Config.Restart stops this process;
//   - a desktop file on Windows is the verified NSIS installer, launched
//     detached and silent (/S, then /R to start the application again, with
//     /ARGS when it had no window). It waits for a file another program
//     holds, and puts the version in place back when it gives up
//     (packaging/windows/installer-hooks.nsh).
//     Assumption, to be confirmed by the user: the installer replaces the
//     application and the Daemon in place, for the current user;
//   - a desktop file on Linux is the verified AppImage, which replaces the
//     file named by $APPIMAGE the same way as the executable above.
//     Assumption, to be confirmed by the user: the AppImage the application
//     runs from is writable by the player;
//   - a desktop file on macOS is the verified disk image: its application is
//     copied beside the one in place and checked, then a copy of this Daemon
//     stops the application, exchanges both and starts the new one, or puts
//     the one before back when the new one does not start (package macapp);
//   - a muos file (story 6.4) is the verified package of the console,
//     whose content muos.Install checks before it replaces the files of
//     the application folder; the Daemon then runs the new binary.
//
// It never touches the state folder nor any save folder (INV-3).
type SystemInstaller struct {
	// GOOS is the system; empty means runtime.GOOS.
	GOOS string
	// Executable returns the path of this Daemon; nil means os.Executable.
	Executable func() (string, error)
	// Getenv reads $APPIMAGE; nil means os.Getenv.
	Getenv func(string) string
	// Launch starts the installer detached; nil means the launcher of the
	// system.
	Launch func(path string, args ...string) error
	// AppDir is the application folder of a muOS package (story 6.4): a
	// muos file is the verified .muxzip, installed there by muos.Install,
	// a transaction of renames that a power cut leaves old or new, whole.
	AppDir string
	// StateDir is the state folder, where the install of macOS works.
	StateDir string
	// Replace prepares and launches the install of macOS; nil means the one of
	// package macapp.
	Replace func(ctx context.Context, image string, i macapp.Install) error
}

func (s SystemInstaller) goos() string {
	if s.GOOS == "" {
		return runtime.GOOS
	}
	return s.GOOS
}

// app is the application of macOS that holds this Daemon, "" for none.
func (s SystemInstaller) app() string {
	executable := s.Executable
	if executable == nil {
		executable = os.Executable
	}
	exe, err := executable()
	if err != nil {
		return ""
	}
	return macapp.Bundle(exe)
}

// Misplaced reports whether the application of macOS runs from a place where
// it is not installed, and is not replaced.
func (s SystemInstaller) Misplaced() bool {
	if s.goos() != "darwin" {
		return false
	}
	getenv := s.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	return !macapp.Placed(s.app(), getenv("HOME"))
}

// replaceApp is the Replace of macOS.
func replaceApp(ctx context.Context, image string, i macapp.Install) error {
	next, err := macapp.Stage(ctx, image, i.App, i.Version)
	if err != nil {
		return err
	}
	i.Next = next
	if err := macapp.Launch(i); err != nil {
		_ = os.RemoveAll(next)
		return err
	}
	// The application is out of the image: nothing reads it any more.
	_ = os.Remove(image)
	return nil
}

// Install installs req.
func (s SystemInstaller) Install(ctx context.Context, req InstallRequest) error {
	goos := s.goos()
	switch req.Kind {
	case releasesign.KindDaemon:
		executable := s.Executable
		if executable == nil {
			executable = os.Executable
		}
		exe, err := executable()
		if err != nil {
			return fmt.Errorf("the executable of the Daemon cannot be found: %w", err)
		}
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		return ReplaceExecutable(exe, req.Path)
	case releasesign.KindDesktop:
		switch goos {
		case "windows":
			launch := s.Launch
			if launch == nil {
				launch = func(path string, args ...string) error { return launchDetached(req.Ended, path, args...) }
			}
			args := []string{"/S", "/R"}
			if req.Background {
				// The argument of a start with the session (rest.rs).
				args = append(args, "/ARGS", "--background")
			}
			return launch(req.Path, args...)
		case "linux":
			getenv := s.Getenv
			if getenv == nil {
				getenv = os.Getenv
			}
			appimage := getenv("APPIMAGE")
			if appimage == "" || !filepath.IsAbs(appimage) {
				return errors.New("the application does not run from an AppImage: nothing to replace")
			}
			return ReplaceExecutable(appimage, req.Path)
		case "darwin":
			if s.Misplaced() {
				return errors.New("the application does not run from an Applications folder: nothing to replace")
			}
			replace := s.Replace
			if replace == nil {
				replace = replaceApp
			}
			return replace(ctx, req.Path, macapp.Install{App: s.app(), Version: req.Version, StateDir: s.StateDir, Background: req.Background})
		}
	case releasesign.KindMuOS:
		if s.AppDir == "" {
			return errors.New("no application folder: nothing to replace")
		}
		if err := muos.Install(s.AppDir, req.Path, req.Version); err != nil {
			return err
		}
		_ = os.Remove(req.Path)
		return nil
	}
	return errUnsupportedInstall(req.Kind, goos)
}

// ReplaceExecutable replaces the file target by a copy of src, keeping the
// permissions of target (0755 when it has none to read): src is copied to
// <target>.new, target is renamed to <target>.old, <target>.new to target.
// When a step fails, target is left as it was, byte for byte. src is
// removed once target is replaced.
func ReplaceExecutable(target, src string) error {
	mode := os.FileMode(0o755)
	if fi, err := os.Stat(target); err == nil {
		if !fi.Mode().IsRegular() {
			return errors.New("the file to replace is not a regular file")
		}
		mode = fi.Mode().Perm() | 0o100
	} else {
		return fmt.Errorf("the file to replace cannot be read: %w", pathless(err))
	}
	next, old := target+".new", target+".old"
	_ = os.Remove(next)
	if err := copyFile(next, src, mode); err != nil {
		_ = os.Remove(next)
		return err
	}
	// An .old file left by an earlier update: its process ended since.
	_ = os.Remove(old)
	if err := os.Rename(target, old); err != nil {
		_ = os.Remove(next)
		return fmt.Errorf("the file in place cannot be set aside: %w", pathless(err))
	}
	if err := os.Rename(next, target); err != nil {
		if rerr := os.Rename(old, target); rerr != nil {
			return fmt.Errorf("the new file cannot take its place (%v) and the old one cannot go back (%v)", pathless(err), pathless(rerr))
		}
		_ = os.Remove(next)
		return fmt.Errorf("the new file cannot take its place: %w", pathless(err))
	}
	// Fails on Windows while the old executable runs: removed next time.
	_ = os.Remove(old)
	_ = os.Remove(src)
	return nil
}

// copyFile copies src to a new file dst with mode, synced to disk.
func copyFile(dst, src string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("the verified file cannot be read: %w", pathless(err))
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return fmt.Errorf("the new file cannot be created: %w", pathless(err))
	}
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("the new file cannot be written: %w", pathless(err))
	}
	// The umask may have removed the execute bits.
	_ = os.Chmod(dst, mode)
	return nil
}

// pathless drops the paths that an *os.PathError or an *os.LinkError repeats:
// the errors of an update never hold a path.
func pathless(err error) error {
	var pe *os.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	var le *os.LinkError
	if errors.As(err, &le) {
		return le.Err
	}
	return err
}
