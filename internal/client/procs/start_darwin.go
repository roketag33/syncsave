//go:build darwin

package procs

import (
	"context"
	"errors"
	"os/exec"
	"path"
	"strings"
	"syscall"
	"time"
)

func program(name string) string {
	list, err := processes()
	if err != nil {
		return ""
	}
	for _, p := range list {
		if p.exe == "" || !strings.EqualFold(path.Base(p.exe), name) || !path.IsAbs(p.exe) || bundleFolder(p.exe) == "" {
			continue
		}
		if app, inside := strings.CutSuffix(path.Dir(p.exe), "/Contents/MacOS"); inside && strings.HasSuffix(strings.ToLower(app), ".app") {
			return app
		}
		return p.exe
	}
	return ""
}

// start opens an application through macOS, which then answers for itself to
// the questions of the system; a bare executable is started as it is.
func start(program string, args []string) (<-chan struct{}, error) {
	if !path.IsAbs(program) {
		return nil, errors.New("procs: not an executable")
	}
	if strings.HasSuffix(strings.ToLower(program), ".app") {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		all := []string{"-a", program}
		if len(args) > 0 {
			all = append(append(all, "--args"), args...)
		}
		return nil, exec.CommandContext(ctx, "/usr/bin/open", all...).Run()
	}
	cmd := exec.Command(program, args...)
	cmd.Dir = path.Dir(program)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return wait(cmd), nil
}
