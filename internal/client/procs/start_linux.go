//go:build linux

package procs

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

var flatpakID = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*(\.[A-Za-z0-9_-]+){2,}$`)

func program(name string) string {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		dir := filepath.Join("/proc", e.Name())
		exe, err := os.Readlink(filepath.Join(dir, "exe"))
		if exe = trimDeleted(exe); err != nil || !strings.EqualFold(filepath.Base(exe), name) {
			continue
		}
		if info, err := os.ReadFile(filepath.Join(dir, "root", ".flatpak-info")); err == nil {
			return flatpakOf(string(info))
		}
		env, _ := os.ReadFile(filepath.Join(dir, "environ"))
		return appImageOf(exe, strings.Split(string(env), "\x00"))
	}
	return ""
}

// flatpakOf reads the id of the application in its .flatpak-info.
func flatpakOf(info string) string {
	section := ""
	for line := range strings.Lines(info) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			section = line
		}
		if id, ok := strings.CutPrefix(line, "name="); ok && section == "[Application]" && flatpakID.MatchString(id) {
			return FlatpakPrefix + id
		}
	}
	return ""
}

// appImageOf returns the AppImage that holds the executable exe, by the
// environment of its process, else exe itself.
func appImageOf(exe string, env []string) string {
	var image, dir string
	for _, e := range env {
		if v, ok := strings.CutPrefix(e, "APPIMAGE="); ok {
			image = v
		}
		if v, ok := strings.CutPrefix(e, "APPDIR="); ok {
			dir = v
		}
	}
	if filepath.IsAbs(image) && dir != "" && strings.HasPrefix(exe, strings.TrimSuffix(dir, "/")+"/") {
		return filepath.Clean(image)
	}
	return exe
}

// start starts an executable or an AppImage in a session of its own, or an
// application through Flatpak.
func start(program string, args []string) (<-chan struct{}, error) {
	dir := ""
	if id, ok := strings.CutPrefix(program, FlatpakPrefix); ok {
		if !flatpakID.MatchString(id) {
			return nil, errors.New("procs: not an application of Flatpak")
		}
		tool := "/usr/bin/flatpak"
		if _, err := os.Stat(tool); err != nil {
			return nil, err
		}
		program, args = tool, append([]string{"run", id}, args...)
	} else if !filepath.IsAbs(program) {
		return nil, errors.New("procs: not an executable")
	} else {
		dir = filepath.Dir(program)
	}
	cmd := exec.Command(program, args...)
	cmd.Dir, cmd.Env = dir, withoutAppImage(os.Environ())
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return wait(cmd), nil
}
