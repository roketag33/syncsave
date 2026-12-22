package main

import (
	"slices"
	"testing"

	"github.com/roketag33/syncsave/internal/core/releasesign"
	"github.com/roketag33/syncsave/internal/server/config"
)

// Story 4.7: the page offers a version only when /v1 can serve its files,
// trusts the keys of the repository whatever their number, and is announced
// only by the configuration.
func TestDownloadPage(t *testing.T) {
	embedded, err := releasesign.EmbeddedKeys()
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		cfg    config.Config
		offers bool
	}{
		"nothing configured": {config.Config{}, false},
		"no blob folder":     {config.Config{ReleasesDir: t.TempDir()}, false},
		"no releases folder": {config.Config{BlobDir: t.TempDir(), DownloadPublic: true}, false},
		"both":               {config.Config{ReleasesDir: t.TempDir(), BlobDir: t.TempDir(), DownloadPublic: true}, true},
	} {
		d, err := downloadPage(c.cfg)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if (d.Releases != nil) != c.offers || d.Public != c.cfg.DownloadPublic {
			t.Errorf("%s: %+v", name, d)
		}
		if c.offers && !slices.Equal(d.Keys.IDs(), embedded.IDs()) {
			t.Errorf("%s: keys %v, want the embedded ones %v", name, d.Keys.IDs(), embedded.IDs())
		}
	}
}
