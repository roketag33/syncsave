package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Story 6.1, OKR-5: a state without the measure of the first
// synchronisation reads as before and writes none of its fields; the
// fields go through a round trip.
func TestFirstSyncFieldsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := &State{}
	if err := Save(dir, s); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"first_launch", "first_sync_duration_ms", "first_sync_interrupted"} {
		if strings.Contains(string(raw), field) {
			t.Errorf("an absent %s is written: %s", field, raw)
		}
	}
	d := int64(240000)
	s.FirstLaunch = &FirstLaunch{BootID: "boot-1", SinceBootMS: 90000}
	s.FirstSyncDurationMS = &d
	if err := Save(dir, s); err != nil {
		t.Fatal(err)
	}
	again, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if again.FirstLaunch == nil || *again.FirstLaunch != *s.FirstLaunch || again.FirstSyncDurationMS == nil || *again.FirstSyncDurationMS != d || again.FirstSyncInterrupted {
		t.Errorf("round trip: %+v", again)
	}
}
