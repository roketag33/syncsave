// Package mobiletest binds the conformance suite of the drivers for the
// instrumented tests of the Android application (story 10.1). It is never
// part of the application of the players.
package mobiletest

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/core/savefs/conform"
	"github.com/roketag33/syncsave/mobile"
)

// Kinds of saves.
const (
	KindFolder = conform.KindFolder
	KindFile   = conform.KindFile
)

// Outside writes a file as the emulator would, without the driver.
type Outside interface {
	Write(path string, data []byte) error
}

// Suite runs the checks on one driver.
type Suite struct {
	target *conform.Target
	log    []string
}

// NewSuite returns the suite of the driver d, or of the file system when d
// is nil, in the folder root; local is a private folder.
func NewSuite(d mobile.Documents, root, local string, outside Outside) *Suite {
	s := &Suite{}
	fsys := savefs.FS(savefs.Host{})
	if d != nil {
		fsys = mobile.FS(d)
	}
	s.target = &conform.Target{FS: fsys, Root: root, Local: local, Outside: outside.Write,
		Logf: func(format string, args ...any) { s.log = append(s.log, fmt.Sprintf(format, args...)) }}
	return s
}

// Cases returns the names of the checks, one per line.
func (s *Suite) Cases() string {
	var names []string
	for _, c := range conform.Cases() {
		names = append(names, c.Name)
	}
	return strings.Join(names, "\n")
}

// Run runs one check by its name.
func (s *Suite) Run(name string) error {
	for _, c := range conform.Cases() {
		if c.Name == name {
			return c.Run(s.target)
		}
	}
	return errors.New("mobiletest: no such check: " + name)
}

// Random plays random writes and cuts; the seed is in the log.
func (s *Suite) Random(kind string, seed int64, steps int) error {
	return conform.Random(s.target, kind, uint64(seed), steps)
}

// Log returns and empties what the checks logged, one line each.
func (s *Suite) Log() string {
	out := strings.Join(s.log, "\n")
	s.log = nil
	return out
}

// Measure returns the durations, in milliseconds, to measure and to write a
// folder: "<measure> <write>".
func (s *Suite) Measure(files int, size int64) (string, error) {
	measured, written, err := conform.Measure(s.target, files, size)
	return fmt.Sprintf("%d %d", measured.Milliseconds(), written.Milliseconds()), err
}

// Cut is a write done by a process that kills itself at one event.
type Cut struct{ c *conform.Cut }

// NewCut returns the write of a kind of save to cut.
func (s *Suite) NewCut(kind string) *Cut { return &Cut{conform.NewCut(s.target, kind)} }

// Events returns the number of events of the write.
func (c *Cut) Events() (int, error) { return c.c.Events() }

// Prepare puts the old version on the device.
func (c *Cut) Prepare() error { return c.c.Prepare() }

// WriteAndDie writes the new version; the process receives SIGKILL at event
// n, so nothing after it runs.
func (c *Cut) WriteAndDie(n int) error {
	return c.c.Write(n, func() {
		if self, err := os.FindProcess(os.Getpid()); err == nil {
			_ = self.Kill()
		}
		select {}
	})
}

// Check recovers in another process and returns the version that was whole.
func (c *Cut) Check() (string, error) { return c.c.Check() }
