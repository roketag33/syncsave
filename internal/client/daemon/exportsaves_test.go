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
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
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

// E08-REQ-34, E08-REQ-35, INV-15, INV-16: a synchronisation keeps the Head
// the Service gave for every Save; with the Service down and a storage
// credential on the Device, the export runs offline from those Heads and
// reads the storage only. A storage that refused the credential is not
// asked: each Head is missing with storage_auth_failed; a storage out of
// reach gives storage_unavailable. The export never fails for a missing
// Head and writes nothing into the state folder.
func TestExportOfflineFromKnownHeads(t *testing.T) {
	f, svc := synced(t)
	ctx := context.Background()
	// The first sync read the changes feed before its commits: the next one
	// learns their Heads.
	f.sync()
	st, err := state.Load(f.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	var keys []protocol.SaveKey
	for _, h := range st.KnownHeads {
		head, ok := svc.Head(h.Key)
		if !ok || head != h.VersionID {
			t.Errorf("known Head %+v, the Service has %s", h, head)
		}
		keys = append(keys, h.Key)
	}
	if len(keys) != 2 {
		t.Fatalf("known Heads after a sync: %+v, want both Saves", st.KnownHeads)
	}
	// A storage credential that points nowhere reachable.
	st.Storage = &state.StorageState{Kind: protocol.StorageKindWebDAV, URL: "https://127.0.0.1:9/dav/", Username: "u", Password: "p", Error: daemon.CauseStorageAuthFailed}
	if err := state.Save(f.stateDir, st); err != nil {
		t.Fatal(err)
	}
	svc.Down()
	for _, tc := range []struct {
		errState, want string
	}{
		{daemon.CauseStorageAuthFailed, daemon.CodeStorageAuthFailed},
		{"", daemon.CodeStorageUnavailable},
	} {
		st.Storage.Error = tc.errState
		if err := state.Save(f.stateDir, st); err != nil {
			t.Fatal(err)
		}
		before := snapshot(t, f.stateDir)
		out := filepath.Join(t.TempDir(), "export")
		res, err := f.ops.Export(ctx, out)
		if err != nil {
			t.Fatalf("offline export (%q): %v", tc.errState, err)
		}
		if !res.Offline || len(res.Saves) != 0 || len(res.Missing) != 2 {
			t.Fatalf("offline export (%q): %+v", tc.errState, res)
		}
		for i, m := range res.Missing {
			head, _ := svc.Head(m.Key)
			if m.Code != tc.want || m.VersionID != head || m.Message == "" {
				t.Errorf("offline export (%q): missing %d = %+v, want %s for the Head %s", tc.errState, i, m, tc.want, head)
			}
			if strings.Contains(m.Message, "127.0.0.1") || strings.Contains(m.Message, "dav") {
				t.Errorf("the message names the storage: %s", m.Message)
			}
		}
		sameTree(t, before, snapshot(t, f.stateDir))
	}
}

// E08-REQ-34: a state written before story 8.3 keeps its changes cursor
// and knows no Head of the Saves; the next synchronisation asks for the
// full list once, learns every Head and marks them complete.
func TestKnownHeadsLearnedAfterAnUpgrade(t *testing.T) {
	f, svc := synced(t)
	f.sync()
	st, err := state.Load(f.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if !st.KnownHeadsComplete || st.ChangesCursor == "" {
		t.Fatalf("after a sync: complete %v, cursor %q", st.KnownHeadsComplete, st.ChangesCursor)
	}
	// As a Daemon of story 8.2 left it: a cursor, no known Head.
	st.KnownHeads, st.KnownHeadsComplete = nil, false
	if err := state.Save(f.stateDir, st); err != nil {
		t.Fatal(err)
	}
	f.sync()
	st, err = state.Load(f.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if !st.KnownHeadsComplete || len(st.KnownHeads) != 2 {
		t.Fatalf("after the upgrade sync: complete %v, known Heads %+v", st.KnownHeadsComplete, st.KnownHeads)
	}
	for _, h := range st.KnownHeads {
		if head, ok := svc.Head(h.Key); !ok || head != h.VersionID {
			t.Errorf("known Head %+v, the Service has %s", h, head)
		}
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
