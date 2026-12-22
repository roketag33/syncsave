package mobile

import (
	"errors"
	"strings"

	"github.com/roketag33/syncsave/internal/core/fsx"
	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/core/version"
)

// Reasons of a write that did not happen (WriteResult.Reason).
const (
	ReasonLocalChanged    = "local_changed"
	ReasonEmulatorRunning = "emulator_running"
	ReasonAbsent          = "absent"
	ReasonDeniedInside    = "denied_inside"
	ReasonFailed          = "failed"
)

// Saves reads and writes the saves of one authorised folder.
type Saves struct{ fsys savefs.FS }

// NewSaves returns the saves of d.
func NewSaves(d Documents) *Saves { return &Saves{fsys: FS(d)} }

// Emulator tells the Core whether the emulator of a save runs.
type Emulator interface {
	// MayRun returns false only when the emulator is known to be closed; an
	// error counts as running (E10-REQ-37).
	MayRun() (bool, error)
}

// Save names a save: a folder, or one file when File is not "".
type Save struct {
	Dir  string
	File string
	// Patterns are the save patterns of a folder, one per line.
	Patterns string
}

func (s *Save) patterns() []string {
	return strings.FieldsFunc(s.Patterns, func(r rune) bool { return r == '\n' })
}

// VersionID returns the id of the Version a save holds, "" when it holds no
// file in scope.
func (s *Saves) VersionID(save *Save) (string, error) {
	var m version.Manifest
	var err error
	if save.File != "" {
		m, err = version.BuildFileOn(s.fsys, save.Dir, save.File, version.FileName)
	} else {
		m, err = version.BuildOn(s.fsys, save.Dir, save.patterns())
	}
	if err != nil || len(m.Files) == 0 {
		return "", err
	}
	return m.ID()
}

// WriteRequest describes the write of a received Version.
type WriteRequest struct {
	ArchivePath string
	TargetID    string
	// ExpectID is the base of the save, "" for none.
	ExpectID string
	VaultDir string
	MaxSize  int64
}

// WriteResult reports a write.
type WriteResult struct {
	Written bool
	Vaulted string
	// Reason is "" when the save holds the Version, else why it was not
	// written; Detail explains.
	Reason string
	Detail string
}

// Write writes a received Version into a save (AD-07). emulator must not be
// nil: a write needs a closed emulator.
func (s *Saves) Write(save *Save, r *WriteRequest, emulator Emulator) (*WriteResult, error) {
	if emulator == nil {
		return nil, errors.New("mobile: a write needs the state of the emulator")
	}
	var expect *string
	if r.ExpectID != "" {
		expect = &r.ExpectID
	}
	var res fsx.Result
	var err error
	if save.File != "" {
		res, err = fsx.ApplyFile(fsx.FileParams{FS: s.fsys, Dir: save.Dir, File: save.File, Name: version.FileName,
			ArchivePath: r.ArchivePath, TargetID: r.TargetID, ExpectID: expect, VaultDir: r.VaultDir, MaxSize: r.MaxSize, IsRunning: emulator.MayRun})
	} else {
		res, err = fsx.Apply(fsx.Params{FS: s.fsys, Dir: save.Dir, Patterns: save.patterns(),
			ArchivePath: r.ArchivePath, TargetID: r.TargetID, ExpectID: expect, VaultDir: r.VaultDir, MaxSize: r.MaxSize, IsRunning: emulator.MayRun})
	}
	out := &WriteResult{Written: res.Written, Vaulted: res.Vaulted}
	if err != nil {
		out.Reason, out.Detail = reason(err), err.Error()
	}
	return out, nil
}

func reason(err error) string {
	for _, r := range []struct {
		err    error
		reason string
	}{
		{fsx.ErrLocalChanged, ReasonLocalChanged},
		{fsx.ErrEmulatorRunning, ReasonEmulatorRunning},
		{fsx.ErrAbsent, ReasonAbsent},
		{fsx.ErrDeniedInside, ReasonDeniedInside},
	} {
		if errors.Is(err, r.err) {
			return r.reason
		}
	}
	return ReasonFailed
}

// Recover undoes what a write cut short left beside a save. target is the id
// of the Version that write brought, "" when unknown.
func (s *Saves) Recover(save *Save, target string) error {
	var err error
	if save.File != "" {
		_, err = fsx.RecoverFileOn(s.fsys, save.Dir, save.File, version.FileName, target)
	} else {
		_, err = fsx.RecoverOn(s.fsys, save.Dir, save.patterns(), target)
	}
	return err
}
