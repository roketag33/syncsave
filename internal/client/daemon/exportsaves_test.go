package daemon_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// idOfFolder is the Version id of the files of a folder.
func idOfFolder(t *testing.T, dir string) string {
	t.Helper()
	m, err := version.Build(dir, []string{"**"})
	if err != nil {
		t.Fatal(err)
	}
	id, err := m.ID()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// E07-REQ-39: export writes the Head of every Save of the account into
// <out>/<system>/<format_family>/<title_id>--<slot>, verified, into a
// folder that did not exist or is empty; it writes nothing into the
// emulator folders nor the state folder.
func TestExportWritesEveryHead(t *testing.T) {
	f, svc := synced(t)
	v := f.play("eden", synthtest.TitleA, "progress to export")
	if it := f.sync()["eden/"+synthtest.TitleA]; !sent(it) {
		t.Fatalf("test setup: %+v", it)
	}
	ctx := context.Background()
	stateBefore := snapshot(t, f.stateDir)
	edenBefore := snapshot(t, f.dir("eden", synthtest.TitleA))
	out := filepath.Join(t.TempDir(), "export")
	res, err := f.ops.Export(ctx, out)
	if err != nil {
		t.Fatal(err)
	}
	if res.Out != out || len(res.Saves) != 2 {
		t.Fatalf("export %+v", res)
	}
	for _, s := range res.Saves {
		head, ok := svc.Head(s.Key)
		want := filepath.Join(out, s.Key.System, s.Key.FormatFamily, s.Key.TitleID+"--"+s.Key.Slot)
		if !ok || s.VersionID != head || s.Folder != want {
			t.Errorf("exported %+v, want the Head %s in %s", s, head, want)
		}
		if got := idOfFolder(t, s.Folder); got != head {
			t.Errorf("%s holds %s, want %s", s.Folder, got, head)
		}
	}
	if res.Saves[0].Key.TitleID != synthtest.TitleA || res.Saves[0].VersionID != v {
		t.Errorf("first exported Save %+v, want %s at %s", res.Saves[0], synthtest.TitleA, v)
	}
	if b, err := os.ReadFile(filepath.Join(res.Saves[0].Folder, "save.bin")); err != nil || string(b) != "progress to export" {
		t.Errorf("exported save.bin = %q, %v", b, err)
	}
	sameTree(t, stateBefore, snapshot(t, f.stateDir))
	sameTree(t, edenBefore, snapshot(t, f.dir("eden", synthtest.TitleA)))

	// An existing empty folder is a valid target.
	empty := t.TempDir()
	if res, err := f.ops.Export(ctx, empty); err != nil || len(res.Saves) != 2 {
		t.Errorf("export into an empty folder: %+v, %v", res, err)
	}
}

// E07-REQ-39: export refuses a folder that holds something
// (export_target_not_empty, nothing written), a relative path
// (invalid_path) and a Device that is not linked (not_enrolled); offline
// it creates nothing. No message holds the path.
func TestExportRefusesNonEmptyTarget(t *testing.T) {
	f, svc := synced(t)
	ctx := context.Background()

	full := t.TempDir()
	keep := filepath.Join(full, "keep.txt")
	if err := os.WriteFile(keep, []byte("the player's file"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := f.ops.Export(ctx, full)
	if codeOf(err) != daemon.CodeExportTargetNotEmpty || strings.Contains(err.Error(), full) {
		t.Errorf("non-empty folder: %v", err)
	}
	entries, _ := os.ReadDir(full)
	if len(entries) != 1 {
		t.Errorf("the export wrote into a non-empty folder: %d entries", len(entries))
	}
	if b, err := os.ReadFile(keep); err != nil || string(b) != "the player's file" {
		t.Errorf("the file of the player changed: %q, %v", b, err)
	}

	file := filepath.Join(t.TempDir(), "a-file")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.ops.Export(ctx, file); codeOf(err) != daemon.CodeExportTargetNotEmpty {
		t.Errorf("a file as the target: %v", err)
	}
	for _, rel := range []string{"", filepath.Join("relative", "export")} {
		if _, err := f.ops.Export(ctx, rel); codeOf(err) != daemon.CodeInvalidPath {
			t.Errorf("export into %q: %v", rel, err)
		}
	}

	g := newFixture(t)
	if _, err := g.ops.Export(ctx, filepath.Join(t.TempDir(), "export")); codeOf(err) != daemon.CodeNotEnrolled {
		t.Errorf("export before enrolment: %v", err)
	}

	svc.Down()
	missing := filepath.Join(t.TempDir(), "export")
	if _, err := f.ops.Export(ctx, missing); codeOf(err) != daemon.CodeServiceUnreachable {
		t.Errorf("export offline: %v", err)
	}
	if _, err := os.Stat(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("export offline created the folder: %v", err)
	}
}
