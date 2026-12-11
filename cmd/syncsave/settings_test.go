package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/client/console"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Story 6.3, E06-REQ-64: "Get my saves" writes under <app>/exports/<n>,
// the first free n, unless export_dir names another folder; a relative
// export_dir is read from the application folder, since the Daemon
// refuses a relative folder.
func TestConsoleExportFolder(t *testing.T) {
	app := t.TempDir()
	d := deps{Getenv: func(k string) string {
		if k == EnvAppDir {
			return app
		}
		return ""
	}}
	state := filepath.Join(app, "state")
	cfg, _ := consoleSettings(console.Config{}, state, d)
	if want := filepath.Join(app, "exports"); cfg.ExportDir != want {
		t.Fatalf("export folder %q, want %q", cfg.ExportDir, want)
	}
	first, err := console.NextExportDir(cfg.ExportDir)
	if err != nil || first != filepath.Join(app, "exports", "1") {
		t.Fatalf("first export %q, %v", first, err)
	}
	if err := os.MkdirAll(first, 0o700); err != nil {
		t.Fatal(err)
	}
	if next, err := console.NextExportDir(cfg.ExportDir); err != nil || next != filepath.Join(app, "exports", "2") {
		t.Fatalf("next export %q, %v", next, err)
	}

	cfg, _ = consoleSettings(console.Config{ExportDir: filepath.Join("saves", "out")}, state, d)
	if want := filepath.Join(app, "saves", "out"); cfg.ExportDir != want || !filepath.IsAbs(cfg.ExportDir) {
		t.Fatalf("relative export folder %q, want %q", cfg.ExportDir, want)
	}
	abs := filepath.Join(t.TempDir(), "mine")
	if cfg, _ = consoleSettings(console.Config{ExportDir: abs}, state, d); cfg.ExportDir != abs {
		t.Fatalf("absolute export folder %q, want %q", cfg.ExportDir, abs)
	}
}

// pausedExec is a handheld whose licence suspends the upload.
type pausedExec struct{ *handheldExec }

func (p pausedExec) Status(ctx context.Context) (daemon.StatusResult, error) {
	st, err := p.handheldExec.Status(ctx)
	st.Licence.UploadSuspended, st.Licence.Cause = true, protocol.CodeLicenceTrialEnded
	return st, err
}

// E06-REQ-64, INV-15: a licence that suspends the upload never keeps a
// game from starting: the gate still prepares the saves and exits 0.
func TestGateWithALicenceCause(t *testing.T) {
	h := newHandheld(t, "")
	f := pausedExec{&handheldExec{}}
	r := h.run("linux", deps{Executor: f, Clock: stillClock{}}, "console", "gate", "retroarch")
	if r.code != 0 {
		t.Fatalf("exit code %d: %s", r.code, r.stderr)
	}
	if got := f.recorded(); !slices.ContainsFunc(got, func(c string) bool { return strings.HasPrefix(c, "prepare ") }) {
		t.Errorf("calls %q, want the saves prepared", got)
	}
}
