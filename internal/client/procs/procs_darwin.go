//go:build darwin

package procs

import (
	"bytes"
	"errors"
	"fmt"
	"path"
	"strings"
	"sync"

	"golang.org/x/sys/unix"
)

// zombie is SZOMB: a process that ended and that its parent did not wait for.
const zombie = 5

// process is a running process: its pid, its name cut by the system, and the
// path of its executable, "" when macOS does not give it.
type process struct {
	pid  int
	comm string
	exe  string
}

// started identifies one run of a program: a pid is given again later, and a
// process may become another program.
type started struct {
	pid       int
	sec, usec int64
	comm      string
}

// paths keeps the executables already read: the Daemon looks every few
// seconds, at hundreds of processes that do not change.
var (
	pathsMu sync.Mutex
	paths   = map[started]string{}
)

// processes lists the processes of this Mac (sysctl kern.proc.all), which any
// user may do.
func processes() ([]process, error) {
	list, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, fmt.Errorf("procs: list the processes: %w", err)
	}
	if len(list) == 0 {
		return nil, errors.New("procs: the list of the processes is empty")
	}
	pathsMu.Lock()
	defer pathsMu.Unlock()
	known := make(map[started]string, len(paths))
	out := make([]process, 0, len(list))
	for i := range list {
		p := &list[i].Proc
		if p.P_stat == zombie || p.P_pid <= 0 {
			continue
		}
		comm := unix.ByteSliceToString(p.P_comm[:])
		id := started{pid: int(p.P_pid), sec: int64(p.P_starttime.Sec), usec: int64(p.P_starttime.Usec), comm: comm}
		exe, ok := paths[id]
		if !ok {
			exe = executable(id.pid)
		}
		if exe != "" {
			known[id] = exe
		}
		out = append(out, process{pid: id.pid, comm: comm, exe: exe})
	}
	paths = known
	return out, nil
}

// executable reads the path of the executable of a process of this user
// (sysctl kern.procargs2: the number of arguments, then that path). "" for a
// process of another user, or that ended.
func executable(pid int) string {
	raw, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil || len(raw) <= 4 {
		return ""
	}
	exe, _, _ := bytes.Cut(raw[4:], []byte{0})
	return string(exe)
}

func running() (map[string]bool, error) {
	list, err := processes()
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, p := range list {
		if p.exe != "" {
			add(set, path.Base(p.exe))
		} else if len(p.comm) >= shortName {
			set[strings.ToLower(p.comm[:shortName])+cutName] = true
		}
		add(set, p.comm)
	}
	return set, nil
}

// folder is the one where a portable emulator keeps its data (bundleFolder).
func folder(name string) string {
	list, err := processes()
	if err != nil {
		return ""
	}
	for _, p := range list {
		if p.exe != "" && strings.EqualFold(path.Base(p.exe), name) {
			if dir := bundleFolder(p.exe); path.IsAbs(dir) {
				return dir
			}
		}
	}
	return ""
}

// Under returns the processes of this user whose executable is in the folder
// dir, this one left out: their pid and the name of their executable.
func Under(dir string) (map[int]string, error) {
	list, err := processes()
	if err != nil {
		return nil, err
	}
	prefix := strings.TrimSuffix(dir, "/") + "/"
	out := map[int]string{}
	for _, p := range list {
		if strings.HasPrefix(p.exe, prefix) && p.pid != unix.Getpid() {
			out[p.pid] = path.Base(p.exe)
		}
	}
	return out, nil
}
