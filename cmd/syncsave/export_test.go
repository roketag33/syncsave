package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// exportExec answers Export with a canned result and records the folder
// the command passed. The other operations are not called.
type exportExec struct {
	daemon.Executor

	mu    sync.Mutex
	calls []string
	res   daemon.ExportResult
	err   error
}

func (f *exportExec) Export(_ context.Context, out string) (daemon.ExportResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, out)
	return f.res, f.err
}

func (f *exportExec) recorded() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// E07-REQ-39: syncsave export --out DIR passes DIR, absolute, to the
// Daemon and lists the Saves written; --out is required and takes no other
// argument; a refusal of the Daemon exits 1 with its message.
func TestExportCommand(t *testing.T) {
	dv := newDevice(t)
	out := filepath.Join(t.TempDir(), "export")
	folder := filepath.Join(out, "switch", "switch-save-fs", synthtest.TitleA+"--account")
	f := &exportExec{res: daemon.ExportResult{Out: out, Saves: []daemon.ExportedSave{
		{Key: keyA, VersionID: "sha256:" + strings.Repeat("1a", 32), Folder: folder},
	}}}
	r := dv.runWith(f, "export", "--out", out)
	wantRel := filepath.Join("switch", "switch-save-fs", synthtest.TitleA+"--account")
	if r.code != 0 || !strings.Contains(r.stdout, "1 save exported into "+out+":") ||
		!strings.Contains(r.stdout, synthtest.TitleA+" (switch, switch-save-fs, account): Version sha256:1a1a1a1a1a1a in "+wantRel) {
		t.Errorf("export (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	if got := f.recorded(); !slices.Equal(got, []string{out}) {
		t.Errorf("folders passed: %q", got)
	}

	for _, args := range [][]string{{"export"}, {"export", "--out", out, "extra"}, {"export", "--nope"}} {
		if r := dv.runWith(f, args...); r.code != 2 {
			t.Errorf("%v: exit code %d, want 2 (stderr %q)", args, r.code, r.stderr)
		}
	}
	if got := f.recorded(); len(got) != 1 {
		t.Errorf("a refused command reached the Daemon: %q", got)
	}

	f.err = &daemon.OpError{Code: daemon.CodeExportTargetNotEmpty, Message: "the export folder is not empty: choose an empty or new folder"}
	if r := dv.runWith(f, "export", "--out", out); r.code != 1 || !strings.Contains(r.stderr, "not empty") {
		t.Errorf("non-empty target (code %d): %q", r.code, r.stderr)
	}
	if !strings.Contains(usage, "syncsave export --out DIR") {
		t.Errorf("the help lacks syncsave export")
	}
}

// E08-REQ-34, E08-REQ-35: syncsave export says it ran offline from the last
// Heads known to this device, read in the storage of the player, and names
// each Save whose Head could not be read with its code; a partial export
// exits 1, a whole offline one 0.
func TestExportCommandOfflineAndPartial(t *testing.T) {
	dv := newDevice(t)
	out := filepath.Join(t.TempDir(), "export")
	folder := filepath.Join(out, "switch", "switch-save-fs", synthtest.TitleA+"--account")
	idA, idB := "sha256:"+strings.Repeat("1a", 32), "sha256:"+strings.Repeat("2b", 32)
	f := &exportExec{res: daemon.ExportResult{Out: out, Offline: true, Missing: []daemon.ExportMissing{},
		Saves: []daemon.ExportedSave{{Key: keyA, VersionID: idA, Folder: folder}}}}
	r := dv.runWith(f, "export", "--out", out)
	if r.code != 0 || !strings.Contains(r.stdout, "exported offline, the last Heads known to this device, read from your storage; the account may hold more recent ones") ||
		!strings.Contains(r.stdout, "1 save exported into "+out+":") || strings.Contains(r.stdout, "could not be exported") {
		t.Errorf("offline export (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}

	f.res.Missing = []daemon.ExportMissing{{Key: keyB, VersionID: idB, Code: daemon.CodeStorageBlobMissing,
		Message: "the archive of the Head sha256:2b2b2b2b2b2b is missing from the storage of the player"}}
	r = dv.runWith(f, "export", "--out", out)
	if r.code != 1 || !strings.Contains(r.stdout, "1 save could not be exported:") ||
		!strings.Contains(r.stdout, synthtest.TitleB+" (switch, switch-save-fs, account): Version sha256:2b2b2b2b2b2b (storage_blob_missing): the archive of the Head") ||
		!strings.Contains(r.stdout, "1 save exported into") {
		t.Errorf("partial export (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}

	f.res = daemon.ExportResult{Out: out, Saves: []daemon.ExportedSave{}, Missing: f.res.Missing}
	if r := dv.runWith(f, "export", "--out", out); r.code != 1 || !strings.Contains(r.stdout, "No save could be exported") {
		t.Errorf("export with every Head missing (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// E07-REQ-39, INV-15: on a real state folder, export writes the Head of
// both Saves of the account under <out>/<system>/<format_family>/
// <title_id>--<slot>, byte for byte, into a folder that did not exist.
func TestExportWritesTheSaves(t *testing.T) {
	svc := servicetest.New(t)
	dv := newDevice(t)
	synthtest.EdenAndLichii(t, dv.appdata)
	dv.enroll(svc)
	dv.run("", "scan")
	if r := dv.run("", "sync"); r.code != 0 {
		t.Fatalf("first sync (code %d): %s %s", r.code, r.stdout, r.stderr)
	}
	out := filepath.Join(t.TempDir(), "export")
	r := dv.run("", "export", "--out", out)
	if r.code != 0 || !strings.Contains(r.stdout, "2 saves exported into") {
		t.Fatalf("export (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	for _, title := range []string{synthtest.TitleA, synthtest.TitleB} {
		key := protocol.SaveKey{System: "switch", TitleID: title, FormatFamily: "switch-save-fs", Slot: "account"}
		head, ok := svc.Head(key)
		if !ok {
			t.Fatalf("no Head for %s", title)
		}
		folder := filepath.Join(out, "switch", "switch-save-fs", title+"--account")
		m, err := version.Build(folder, []string{"**"})
		if err != nil {
			t.Fatalf("%s: %v", title, err)
		}
		if id, err := m.ID(); err != nil || id != head {
			t.Errorf("%s: exported Version %s, want the Head %s (%v)", title, id, head, err)
		}
	}
	if b, err := os.ReadFile(filepath.Join(out, "switch", "switch-save-fs", synthtest.TitleA+"--account", "save.bin")); err != nil || string(b) != "progress of game A" {
		t.Errorf("exported save.bin = %q, %v", b, err)
	}
	if r := dv.run("", "export", "--out", out); r.code != 1 || !strings.Contains(r.stderr, "not empty") {
		t.Errorf("second export into the same folder (code %d): %q", r.code, r.stderr)
	}
}

// E07-REQ-34: syncsave status says why the licence suspends the upload and
// that nothing else is suspended; a Daemon that checks the licence shows
// what its token allows; otherwise status says nothing of the licence.
func TestStatusShowsTheLicence(t *testing.T) {
	var out bytes.Buffer
	printStatus(&out, daemon.StatusResult{Licence: daemon.LicenceStatus{UploadSuspended: true, Cause: protocol.CodeLicenceExpired}})
	if s := out.String(); !strings.HasSuffix(s, "Upload suspended by the licence (licence_expired): your saves stay on this device and in the queue. Fetching, prepare, restore and export still work; a conflict with a version that waits on this device cannot be decided until the upload is allowed again: run syncsave export --out DIR to get the saves of the account.\n") ||
		strings.Contains(s, "conflicts and export still work") {
		t.Errorf("status with a suspended upload:\n%s", s)
	}
	out.Reset()
	until := "2026-12-15T12:00:00Z"
	printStatus(&out, daemon.StatusResult{Licence: daemon.LicenceStatus{Checked: true, LicenceState: protocol.LicenceTrial, UploadUntil: &until}})
	if s := out.String(); !strings.HasSuffix(s, "Licence: trial, upload allowed until 2026-12-15T12:00:00Z.\n") {
		t.Errorf("status with a checked licence:\n%s", s)
	}
	out.Reset()
	printStatus(&out, daemon.StatusResult{})
	if s := strings.ToLower(out.String()); strings.Contains(s, "licence") {
		t.Errorf("status without a licence check:\n%s", out.String())
	}
}
