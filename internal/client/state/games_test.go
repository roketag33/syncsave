package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A state.json written before story 3.3 reads without error: the game
// bindings and the ignored Saves are optional, absent when empty, and they
// survive a round trip.
func TestLoadReadsAStateWithoutGameBindings(t *testing.T) {
	dir := t.TempDir()
	const v31 = `{
  "server_url": "http://127.0.0.1:8080",
  "device_token": "ssd_FAKEfakeFAKEfakeFAKEfakeFAKEfakeFAKEfake123",
  "profiles": {},
  "manual_roots": {},
  "bindings": [],
  "kept_bases": [],
  "detections": {"eden": "auto"},
  "detection_catalogs": {"eden": 1},
  "catalog": {"last_check": {"outcome": "ignored"}}
}
`
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(v31), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load of a 3.1 state: %v", err)
	}
	if len(s.GameBindings) != 0 || len(s.IgnoredGames) != 0 {
		t.Fatalf("fields of story 3.3 not empty: %+v, %+v", s.GameBindings, s.IgnoredGames)
	}
	if err := Save(dir, s); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "game_bindings") || strings.Contains(string(raw), "ignored_games") {
		t.Errorf("empty fields of story 3.3 are written: %s", raw)
	}

	s.GameBindings = []GameBinding{
		{System: "switch", Ref: "0400000000CD2000", GameID: "0400000000CD2000", Name: "Synthetic Kart", Pending: true},
		{System: "switch", Ref: "0400000000AB1000", GameID: "0400000000AB1000"},
	}
	s.IgnoredGames = []GameRef{{System: "switch", Ref: "0400000000EF3000"}}
	if err := Save(dir, s); err != nil {
		t.Fatal(err)
	}
	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.GameBindings) != 2 || again.GameBindings[0] != s.GameBindings[0] || again.GameBindings[1] != s.GameBindings[1] {
		t.Errorf("game bindings after a round trip: %+v", again.GameBindings)
	}
	if len(again.IgnoredGames) != 1 || again.IgnoredGames[0] != s.IgnoredGames[0] {
		t.Errorf("ignored games after a round trip: %+v", again.IgnoredGames)
	}
	if b := again.GameBindingOf("switch", "0400000000cd2000"); b == nil || b.Name != "Synthetic Kart" {
		t.Errorf("GameBindingOf without case = %+v", b)
	}
	if b := again.GameBindingOf("other", "0400000000CD2000"); b != nil {
		t.Errorf("GameBindingOf of another system = %+v", b)
	}
	if !again.Ignored("switch", "0400000000ef3000") || again.Ignored("switch", "0400000000CD2000") {
		t.Error("Ignored does not behave")
	}
}

// A queued entry and a confirmed game written before the follow-up review
// of story 3.3 read without Ref nor Refused; both survive a round trip and
// are not written when empty.
func TestQueueRefAndRefusalAreOptional(t *testing.T) {
	dir := t.TempDir()
	const before = `{
  "server_url": "http://127.0.0.1:8080",
  "device_token": "ssd_FAKEfakeFAKEfakeFAKEfakeFAKEfakeFAKEfake123",
  "profiles": {},
  "manual_roots": {},
  "bindings": [],
  "kept_bases": [],
  "detections": {},
  "detection_catalogs": {},
  "queue": [{"key": {"system": "switch", "title_id": "0400000000CD2000", "format_family": "switch-save-fs", "slot": "account"},
    "adapter": "eden", "profile_id": "p", "title_id": "0400000000CD2000",
    "version_id": "sha256:0000000000000000000000000000000000000000000000000000000000000001",
    "base_version_id": null, "size_bytes": 3}],
  "game_bindings": [{"system": "switch", "ref": "0400000000CD2000", "game_id": "0400000000CD2000", "pending": true}]
}
`
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(s.Queue) != 1 || s.Queue[0].Ref != "" || len(s.GameBindings) != 1 || s.GameBindings[0].Refused != "" {
		t.Fatalf("state read = %+v, %+v", s.Queue, s.GameBindings)
	}
	if err := Save(dir, s); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"ref": ""`) || strings.Contains(string(raw), `"refused"`) {
		t.Errorf("empty Ref or Refused written: %s", raw)
	}

	s.Queue[0].Ref = "0400000000AB1000"
	s.GameBindings[0].Pending, s.GameBindings[0].Refused = false, "too_many_game_bindings"
	if err := Save(dir, s); err != nil {
		t.Fatal(err)
	}
	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if again.Queue[0].Ref != "0400000000AB1000" || again.GameBindings[0] != s.GameBindings[0] {
		t.Errorf("after a round trip: %+v, %+v", again.Queue, again.GameBindings)
	}
}
