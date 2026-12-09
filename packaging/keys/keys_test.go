package keys_test

import (
	"testing"

	"github.com/roketag33/syncsave/catalog"
	"github.com/roketag33/syncsave/internal/core/catalogsign"
	"github.com/roketag33/syncsave/internal/core/releasesign"
	"github.com/roketag33/syncsave/packaging/keys"
)

// E04-REQ-35: the embedded list of distribution keys is valid, and none of
// its keys is a key of the catalogue (AD-09, E04-REQ-29).
func TestEmbeddedDistributionKeys(t *testing.T) {
	dist, err := releasesign.ParseKeys(keys.Distribution())
	if err != nil {
		t.Fatalf("packaging/keys/distribution.json: %v", err)
	}
	cat, err := catalogsign.ParseKeys(catalog.TrustedKeys())
	if err != nil {
		t.Fatalf("catalog/keys.json: %v", err)
	}
	for _, id := range dist.IDs() {
		for _, c := range cat.IDs() {
			if id == c {
				t.Errorf("key %s is both a distribution key and a catalogue key", id)
			}
		}
	}
	// The copy is a copy.
	b := keys.Distribution()
	if len(b) == 0 {
		t.Fatal("empty distribution.json")
	}
	b[0] = 'x'
	if keys.Distribution()[0] == 'x' {
		t.Error("Distribution returned the embedded bytes themselves")
	}
}
