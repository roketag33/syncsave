package state

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/protocol"
)

func TestLoadMissingIsEmpty(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if s.Enrolled() || len(s.Bindings) != 0 || s.Profiles == nil || s.ManualRoots == nil || s.Detections == nil {
		t.Errorf("unexpected empty state %+v", s)
	}
}

func TestSaveRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "SyncSave")
	base := "sha256:" + "ab"
	in := &State{
		ServerURL:   "http://127.0.0.1:8080",
		DeviceToken: "ssd_test",
		DeviceID:    "d",
		PlayerID:    "p",
		Profiles:    map[string]string{"eden": "6A0F3C2E9B1D4E7F8A5C3B2D1E0F9A8B"},
		ManualRoots: map[string]string{"lichii": "/games/lichii"},
		Bindings: []Binding{
			{Adapter: "lichii", ProfileID: "P", TitleID: "B"},
			{Adapter: "eden", ProfileID: "P", TitleID: "A", BaseVersionID: &base},
		},
		Detections: map[string]string{"eden": "auto", "lichii": "manual"},
	}
	if err := Save(dir, in); err != nil {
		t.Fatal(err)
	}
	out, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Enrolled() || out.ManualRoots["lichii"] != "/games/lichii" || out.Detections["lichii"] != "manual" {
		t.Errorf("round trip lost data: %+v", out)
	}
	if len(out.Bindings) != 2 || out.Bindings[0].TitleID != "A" || out.Bindings[0].BaseVersionID == nil || *out.Bindings[0].BaseVersionID != base {
		t.Errorf("bindings: %+v", out.Bindings)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != FileName {
		t.Errorf("state folder holds %v, want only %s", entries, FileName)
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(filepath.Join(dir, FileName))
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("state.json mode %v, want 0600", fi.Mode().Perm())
		}
	}
}

// Save writes sorted copies and leaves the caller's slices in their order:
// the Daemon holds pointers into Bindings across a save.
func TestSaveKeepsTheCallersOrder(t *testing.T) {
	dir := t.TempDir()
	in := &State{Bindings: []Binding{
		{Adapter: "lichii", ProfileID: "P", TitleID: "B"},
		{Adapter: "eden", ProfileID: "P", TitleID: "A"},
	}}
	held := &in.Bindings[0]
	if err := Save(dir, in); err != nil {
		t.Fatal(err)
	}
	if in.Bindings[0].TitleID != "B" || held.Adapter != "lichii" {
		t.Errorf("Save reordered the caller's bindings: %+v", in.Bindings)
	}
	out, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Bindings) != 2 || out.Bindings[0].TitleID != "A" {
		t.Errorf("state.json bindings not sorted: %+v", out.Bindings)
	}
}

// A version that came back after an update that did not start reads the state the
// newer one wrote: what it does not know is left out, and nothing else.
func TestLoadAfterANewerVersion(t *testing.T) {
	dir := t.TempDir()
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, FileName), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"surprise":1,"device_id":"d","bindings":[{"adapter":"eden","title_id":"A","surprise":{"x":[1]}}]}`)
	s, err := Load(dir)
	if err != nil || s.DeviceID != "d" || len(s.Bindings) != 1 || s.Bindings[0].TitleID != "A" {
		t.Errorf("Load = %+v, %v", s, err)
	}
	// What it must know is refused, and so is what is no state.
	for _, text := range []string{fmt.Sprintf(`{"format":%d}`, Format+1), `{"device_id":`, `{"device_id":"d"} {}`, `[]`, ``} {
		write(text)
		if _, err := Load(dir); err == nil {
			t.Errorf("%q: expected an error", text)
		}
	}
}

func TestDefaultDir(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	cases := []struct {
		goos string
		env  map[string]string
		want string
	}{
		{"windows", map[string]string{"LOCALAPPDATA": "/u/local"}, filepath.Join("/u/local", "SyncSave")},
		{"linux", map[string]string{"XDG_STATE_HOME": "/x/state", "HOME": "/h"}, filepath.Join("/x/state", "syncsave")},
		{"linux", map[string]string{"XDG_STATE_HOME": "relative", "HOME": "/h"}, filepath.Join("/h", ".local", "state", "syncsave")},
		{"linux", map[string]string{"HOME": "/h"}, filepath.Join("/h", ".local", "state", "syncsave")},
		{"darwin", map[string]string{"XDG_STATE_HOME": "/x/state", "HOME": "/h"}, filepath.Join("/h", "Library", "Application Support", "SyncSave")},
	}
	for _, c := range cases {
		got, err := DefaultDir(c.goos, env(c.env))
		if err != nil || got != c.want {
			t.Errorf("DefaultDir(%s, %v) = %q, %v; want %q", c.goos, c.env, got, err, c.want)
		}
	}
	if _, err := DefaultDir("windows", env(nil)); err == nil {
		t.Error("windows without LOCALAPPDATA: expected an error")
	}
	if _, err := DefaultDir("linux", env(nil)); err == nil {
		t.Error("linux without HOME: expected an error")
	}

	flagDir := t.TempDir()
	envDir := t.TempDir()
	if got, _ := Dir(flagDir, "linux", env(map[string]string{EnvStateDir: envDir})); got != flagDir {
		t.Errorf("flag first: %q", got)
	}
	if got, _ := Dir("", "linux", env(map[string]string{EnvStateDir: envDir})); got != envDir {
		t.Errorf("then SYNCSAVE_STATE_DIR: %q", got)
	}
}

// A state.json written by the Daemon of story 2.1 reads without error: the
// fields of story 2.2 are optional.
func TestLoadReadsAStateOfStory21(t *testing.T) {
	dir := t.TempDir()
	const v21 = `{
  "server_url": "http://127.0.0.1:8080",
  "device_token": "ssd_FAKEfakeFAKEfakeFAKEfakeFAKEfakeFAKEfake123",
  "device_id": "0190a1b2-c3d4-7e5f-8a9b-000000000002",
  "player_id": "0190a1b2-c3d4-7e5f-8a9b-000000000001",
  "profiles": {},
  "manual_roots": {
    "lichii": "D:\\Games\\lichii"
  },
  "bindings": [
    {
      "adapter": "eden",
      "profile_id": "6A0F3C2E9B1D4E7F8A5C3B2D1E0F9A8B",
      "title_id": "0400000000AB1000",
      "base_version_id": "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
    },
    {
      "adapter": "lichii",
      "profile_id": "6A0F3C2E9B1D4E7F8A5C3B2D1E0F9A8B",
      "title_id": "0400000000AB1000",
      "base_version_id": null
    }
  ],
  "kept_bases": [],
  "detections": {
    "eden": "auto",
    "lichii": "manual"
  }
}
`
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(v21), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load of a 2.1 state: %v", err)
	}
	if !s.Enrolled() || len(s.Bindings) != 2 || s.Bindings[0].BaseVersionID == nil || s.Bindings[1].BaseVersionID != nil {
		t.Fatalf("state = %+v", s)
	}
	if s.Bindings[0].State != "" || len(s.Queue) != 0 || len(s.Saves) != 0 || len(s.UploadDelays) != 0 {
		t.Errorf("new fields not empty: %+v", s)
	}
	// Saved again, it reads back with its new fields.
	s.Queue = []QueueEntry{{Adapter: "eden", VersionID: "sha256:" + strings.Repeat("a", 64), FromFinish: true}}
	s.Bindings[0].State, s.Bindings[0].Cause = "failed", "save_absent"
	for i := 0; i < MaxUploadDelays+5; i++ {
		s.UploadDelays = append(s.UploadDelays, UploadDelay{VersionID: "v", DelayMS: int64(i)})
	}
	if err := Save(dir, s); err != nil {
		t.Fatal(err)
	}
	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Queue) != 1 || !again.Queue[0].FromFinish || again.Bindings[0].Cause != "save_absent" {
		t.Errorf("round trip lost the new fields: %+v", again)
	}
	if len(again.UploadDelays) != MaxUploadDelays || again.UploadDelays[0].DelayMS != 5 {
		t.Errorf("%d delays kept, first %d; want the last %d", len(again.UploadDelays), again.UploadDelays[0].DelayMS, MaxUploadDelays)
	}
}

// A queue entry written before base_size_bytes existed reads without it;
// one written with it keeps it.
func TestQueueEntryBaseSizeIsOptional(t *testing.T) {
	dir := t.TempDir()
	const before = `{
  "profiles": {}, "manual_roots": {}, "bindings": [], "kept_bases": [], "detections": {},
  "queue": [
    {
      "key": {"system": "switch", "title_id": "0400000000AB1000", "format_family": "switch-save-fs", "slot": "account"},
      "adapter": "eden", "profile_id": "6A0F3C2E9B1D4E7F8A5C3B2D1E0F9A8B", "title_id": "0400000000AB1000",
      "version_id": "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
      "base_version_id": null, "size_bytes": 12
    }
  ]
}
`
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(s.Queue) != 1 || s.Queue[0].BaseSizeBytes != nil || s.Queue[0].SizeBytes != 12 {
		t.Fatalf("queue %+v", s.Queue)
	}
	size := int64(4096)
	s.Queue[0].BaseSizeBytes = &size
	if err := Save(dir, s); err != nil {
		t.Fatal(err)
	}
	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.Queue[0].BaseSizeBytes; got == nil || *got != size {
		t.Errorf("base size after a round trip: %v", got)
	}
}

// A state.json written by the Daemon of story 2.2 reads without error: the
// fields of story 2.3 are optional, and they survive a round trip.
func TestLoadReadsAStateOfStory22(t *testing.T) {
	dir := t.TempDir()
	const v22 = `{
  "server_url": "http://127.0.0.1:8080",
  "device_token": "ssd_FAKEfakeFAKEfakeFAKEfakeFAKEfakeFAKEfake123",
  "device_id": "0190a1b2-c3d4-7e5f-8a9b-000000000002",
  "player_id": "0190a1b2-c3d4-7e5f-8a9b-000000000001",
  "profiles": {},
  "manual_roots": {},
  "bindings": [
    {
      "adapter": "eden",
      "profile_id": "6A0F3C2E9B1D4E7F8A5C3B2D1E0F9A8B",
      "title_id": "0400000000AB1000",
      "base_version_id": "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
      "state": "conflict",
      "local_version_id": "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
      "base_size_bytes": 12,
      "conflict_id": "0190a1b2-c3d4-7e5f-8a9b-000000000009",
      "conflict_version_id": "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
      "vault": ["vault/eden/0400000000AB1000/1.tar.zst"]
    }
  ],
  "kept_bases": [],
  "detections": {"eden": "auto"},
  "saves": [
    {
      "key": {"system": "switch", "title_id": "0400000000AB1000", "format_family": "switch-save-fs", "slot": "account"},
      "service_head": "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
      "service_conflict_id": "0190a1b2-c3d4-7e5f-8a9b-000000000009"
    }
  ],
  "queue": [
    {
      "key": {"system": "switch", "title_id": "0400000000AB1000", "format_family": "switch-save-fs", "slot": "account"},
      "adapter": "eden", "profile_id": "6A0F3C2E9B1D4E7F8A5C3B2D1E0F9A8B", "title_id": "0400000000AB1000",
      "version_id": "sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
      "base_version_id": null, "base_size_bytes": 12, "size_bytes": 14, "from_finish": true
    }
  ],
  "upload_delays": [{"version_id": "sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd", "delay_ms": 1200}]
}
`
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(v22), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load of a 2.2 state: %v", err)
	}
	if len(s.Saves) != 1 || s.Saves[0].ServiceConflictID == "" || len(s.Queue) != 1 || s.Bindings[0].ConflictID == "" {
		t.Fatalf("state = %+v", s)
	}
	if s.ChangesCursor != "" || len(s.OpenSessions) != 0 || len(s.Sessions) != 0 || s.Saves[0].SaveID != "" ||
		s.Saves[0].Postponed || s.Queue[0].SessionDurationMS != nil {
		t.Errorf("fields of story 2.3 not empty: %+v", s)
	}

	d := int64(7_200_000)
	s.ChangesCursor = "42"
	s.OpenSessions = map[string]string{"eden": FetchOK}
	s.Saves[0].SaveID, s.Saves[0].Postponed = "0190a1b2-c3d4-7e5f-8a9b-100000000001", true
	s.Queue[0].SessionDurationMS = &d
	for i := 0; i < MaxSessions+3; i++ {
		s.Sessions = append(s.Sessions, Session{Adapter: "eden", Fetch: FetchNone, Upload: UploadNothing, DurationMS: nil})
	}
	s.Sessions[len(s.Sessions)-1] = Session{Adapter: "eden", Fetch: FetchOK, Upload: UploadSent, DurationMS: &d, Unattended: true}
	if err := Save(dir, s); err != nil {
		t.Fatal(err)
	}
	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	last := again.Sessions[len(again.Sessions)-1]
	if again.ChangesCursor != "42" || again.OpenSessions["eden"] != FetchOK || again.Saves[0].SaveID == "" || !again.Saves[0].Postponed ||
		again.Queue[0].SessionDurationMS == nil || *again.Queue[0].SessionDurationMS != d {
		t.Errorf("round trip lost the fields of story 2.3: %+v", again)
	}
	if len(again.Sessions) != MaxSessions || last.DurationMS == nil || *last.DurationMS != d || !last.Unattended {
		t.Errorf("%d sessions kept, last %+v; want the last %d", len(again.Sessions), last, MaxSessions)
	}
}

// A state.json written by the Daemon of story 2.3 reads without error: the
// pairing duration of story 7.1 is optional, absent from the file until it
// is known, and survives a round trip.
func TestLoadReadsAStateOfStory23(t *testing.T) {
	dir := t.TempDir()
	const v23 = `{
  "server_url": "http://127.0.0.1:8080",
  "device_token": "ssd_FAKEfakeFAKEfakeFAKEfakeFAKEfakeFAKEfake123",
  "device_id": "0190a1b2-c3d4-7e5f-8a9b-000000000002",
  "player_id": "0190a1b2-c3d4-7e5f-8a9b-000000000001",
  "profiles": {},
  "manual_roots": {},
  "bindings": [],
  "kept_bases": [],
  "detections": {"eden": "auto"},
  "changes_cursor": "42",
  "open_sessions": {"eden": "ok"},
  "sessions": [{"adapter": "eden", "fetch": "ok", "upload": "sent", "duration_ms": 1000, "unattended": true}]
}
`
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(v23), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load of a 2.3 state: %v", err)
	}
	if s.ChangesCursor != "42" || len(s.Sessions) != 1 || s.PairingDurationMS != nil {
		t.Fatalf("state = %+v", s)
	}
	if err := Save(dir, s); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "pairing_duration_ms") {
		t.Errorf("an unknown pairing duration is written: %s", raw)
	}
	d := int64(40_000)
	s.PairingDurationMS = &d
	if err := Save(dir, s); err != nil {
		t.Fatal(err)
	}
	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if again.PairingDurationMS == nil || *again.PairingDurationMS != d || again.ChangesCursor != "42" {
		t.Errorf("round trip: pairing duration %v, cursor %q", again.PairingDurationMS, again.ChangesCursor)
	}
}

// A state.json written by the Daemon of story 2.3 reads without error: the
// fields of story 3.1 are optional, and they survive a round trip.
func TestLoadReadsAStateOfStory23WithTheCatalog(t *testing.T) {
	dir := t.TempDir()
	const v23 = `{
  "server_url": "http://127.0.0.1:8080",
  "device_token": "ssd_FAKEfakeFAKEfakeFAKEfakeFAKEfakeFAKEfake123",
  "profiles": {"eden": "6A0F3C2E9B1D4E7F8A5C3B2D1E0F9A8B"},
  "manual_roots": {},
  "bindings": [],
  "kept_bases": [],
  "detections": {"eden": "auto", "lichii": "manual"},
  "changes_cursor": "7",
  "sessions": [{"adapter": "eden", "fetch": "none", "upload": "nothing"}]
}
`
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(v23), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load of a 2.3 state: %v", err)
	}
	if s.Catalog != nil || s.DetectionCatalogs == nil || len(s.DetectionCatalogs) != 0 || s.Detections["lichii"] != "manual" {
		t.Fatalf("fields of story 3.1 not empty: catalog %+v, detection catalogs %v", s.Catalog, s.DetectionCatalogs)
	}

	s.DetectionCatalogs["eden"] = 2
	s.Catalog = &CatalogState{
		LastCheck:    &CatalogCheck{Outcome: CatalogRefused, Code: "invalid_signature", CatalogVersion: 3},
		NewEmulators: []NewEmulator{{Adapter: "sample-fork", CatalogVersion: 2}},
	}
	if err := Save(dir, s); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"detection_catalogs"`, `"last_check"`, `"new_emulators"`, `"outcome": "refused"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("state.json lacks %s:\n%s", want, raw)
		}
	}
	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	c := again.Catalog
	if again.DetectionCatalogs["eden"] != 2 || c == nil || c.LastCheck == nil || *c.LastCheck != *s.Catalog.LastCheck ||
		len(c.NewEmulators) != 1 || c.NewEmulators[0] != s.Catalog.NewEmulators[0] {
		t.Errorf("round trip lost the fields of story 3.1: %+v %+v", again.DetectionCatalogs, c)
	}
}

// A state.json written by the Daemon of story 7.1 reads without error: the
// licence fields of story 7.2 are optional, absent from the file until they
// are known, and survive a round trip.
func TestLoadReadsAStateOfStory71(t *testing.T) {
	dir := t.TempDir()
	const v71 = `{
  "server_url": "http://127.0.0.1:8080",
  "device_token": "ssd_FAKEfakeFAKEfakeFAKEfakeFAKEfakeFAKEfake123",
  "device_id": "0190a1b2-c3d4-7e5f-8a9b-000000000002",
  "player_id": "0190a1b2-c3d4-7e5f-8a9b-000000000001",
  "profiles": {},
  "manual_roots": {},
  "bindings": [],
  "kept_bases": [],
  "detections": {"eden": "auto"},
  "pairing_duration_ms": 40000,
  "detection_catalogs": {"eden": 1}
}
`
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(v71), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load of a 7.1 state: %v", err)
	}
	if s.LicenceToken != "" || s.LastServiceTime != "" || s.LicenceRefusal != "" || s.PairingDurationMS == nil {
		t.Fatalf("state = %+v", s)
	}
	if err := Save(dir, s); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"licence_token", "last_service_time", "licence_refusal"} {
		if strings.Contains(string(raw), field) {
			t.Errorf("an unknown %s is written: %s", field, raw)
		}
	}
	s.LicenceToken = "sslt1.cGF5bG9hZA.c2ln"
	s.LastServiceTime = "2026-12-20T08:30:00Z"
	s.LicenceRefusal = "licence_refunded"
	if err := Save(dir, s); err != nil {
		t.Fatal(err)
	}
	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if again.LicenceToken != s.LicenceToken || again.LastServiceTime != s.LastServiceTime || again.LicenceRefusal != s.LicenceRefusal {
		t.Errorf("round trip lost the licence fields: %+v", again)
	}
}

// E08-REQ-34, INV-16: the last known Heads of the Saves are kept by key,
// replaced by the next one the Service gives, forgotten with nil, and
// survive a round trip; a state without them does not write the field.
func TestKnownHeads(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	keyA := protocol.SaveKey{System: "switch", TitleID: "0100000000010000", FormatFamily: "switch-save-fs", Slot: "account"}
	keyB := keyA
	keyB.TitleID = "0100000000020000"
	h1, h2, h3 := "sha256:"+strings.Repeat("1", 64), "sha256:"+strings.Repeat("2", 64), "sha256:"+strings.Repeat("3", 64)
	if _, ok := s.KnownHeadOf(keyA); ok {
		t.Fatal("an empty state knows a Head")
	}
	s.SetKnownHead(keyA, &h1, nil)
	s.SetKnownHead(keyB, &h2, nil)
	s.SetKnownHead(keyA, &h3, nil)
	if got, ok := s.KnownHeadOf(keyA); !ok || got != h3 {
		t.Errorf("Head of A = %q, %v; want %q", got, ok, h3)
	}
	if len(s.KnownHeads) != 2 {
		t.Errorf("known Heads = %+v, want two", s.KnownHeads)
	}
	s.KnownHeadsComplete = true
	if err := Save(dir, s); err != nil {
		t.Fatal(err)
	}
	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !again.KnownHeadsComplete {
		t.Error("after a round trip, the known Heads are no longer complete")
	}
	if got, ok := again.KnownHeadOf(keyB); !ok || got != h2 {
		t.Errorf("after a round trip, Head of B = %q, %v; want %q", got, ok, h2)
	}
	again.SetKnownHead(keyB, nil, nil)
	again.SetKnownHead(keyB, nil, nil)
	if _, ok := again.KnownHeadOf(keyB); ok || len(again.KnownHeads) != 1 {
		t.Errorf("after forgetting B: %+v", again.KnownHeads)
	}

	empty := t.TempDir()
	if err := Save(empty, &State{}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(empty, FileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "known_heads") {
		t.Errorf("a state without known Heads writes the field:\n%s", raw)
	}
}

// AD-25: the origin of a Head goes with that Head only, and an answer without
// it does not erase the one of the same Head.
func TestKnownHeadOrigin(t *testing.T) {
	key := protocol.SaveKey{System: "nds", TitleID: "x", FormatFamily: "nds-save", Slot: "main"}
	h1, h2 := "sha256:"+strings.Repeat("1", 64), "sha256:"+strings.Repeat("2", 64)
	info := &protocol.HeadInfo{DeviceID: "d", DeviceName: "PC"}
	var s State
	s.SetKnownHead(key, &h1, info)
	s.SetKnownHead(key, &h1, nil)
	if got := s.HeadInfoOf(key); got == nil || *got != *info {
		t.Errorf("the same Head lost its origin: %+v", got)
	}
	s.SetKnownHead(key, &h2, nil)
	if got := s.HeadInfoOf(key); got != nil {
		t.Errorf("another Head took the origin of the first: %+v", got)
	}
}
