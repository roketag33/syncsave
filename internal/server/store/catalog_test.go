package store_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/server/store"
)

// E03-REQ-05, E03-REQ-12: a catalogue is kept once, replayed without change,
// never replaced by an older or different one of the same version, and the
// highest is served.
func TestPublishCatalog(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	start := time.Date(2026, 12, 8, 10, 0, 0, 0, time.FixedZone("UTC+2", 2*3600))
	newTestClock(st, start)

	if _, err := st.LatestCatalog(ctx); !errors.Is(err, store.ErrNoCatalog) {
		t.Fatalf("LatestCatalog before any publication: %v, want ErrNoCatalog", err)
	}
	if _, err := st.LatestCatalogVersion(ctx); !errors.Is(err, store.ErrNoCatalog) {
		t.Fatalf("LatestCatalogVersion before any publication: %v, want ErrNoCatalog", err)
	}
	v2 := store.CatalogRecord{Version: 2, KeyID: "0011223344556677", Envelope: []byte(`{"catalogue":2}`)}
	stored, err := st.PublishCatalog(ctx, v2)
	if err != nil || !stored {
		t.Fatalf("PublishCatalog v2 = %v, %v; want stored", stored, err)
	}
	got, err := st.LatestCatalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != 2 || got.KeyID != v2.KeyID || !bytes.Equal(got.Envelope, v2.Envelope) {
		t.Errorf("LatestCatalog = %+v", got)
	}
	if !got.PublishedAt.Equal(start) || got.PublishedAt.Location() != time.UTC {
		t.Errorf("published_at = %v, want %v in UTC (Service clock)", got.PublishedAt, start)
	}

	// The same envelope again: success without change.
	stored, err = st.PublishCatalog(ctx, v2)
	if err != nil || stored {
		t.Errorf("replayed v2 = %v, %v; want not stored, no error", stored, err)
	}
	// Another envelope under the same version, or an older version.
	for name, rec := range map[string]store.CatalogRecord{
		"same version, other bytes": {Version: 2, KeyID: v2.KeyID, Envelope: []byte(`{"other":2}`)},
		"older version":             {Version: 1, KeyID: v2.KeyID, Envelope: []byte(`{"catalogue":1}`)},
	} {
		if _, err := st.PublishCatalog(ctx, rec); !errors.Is(err, store.ErrCatalogNotNewer) {
			t.Errorf("%s: %v, want ErrCatalogNotNewer", name, err)
		}
	}
	if _, err := st.PublishCatalog(ctx, store.CatalogRecord{Version: 0, KeyID: "k", Envelope: []byte("{}")}); err == nil {
		t.Error("catalog_version 0 was accepted")
	}

	v5 := store.CatalogRecord{Version: 5, KeyID: "8899aabbccddeeff", Envelope: []byte(`{"catalogue":5}`)}
	if stored, err := st.PublishCatalog(ctx, v5); err != nil || !stored {
		t.Fatalf("PublishCatalog v5 = %v, %v", stored, err)
	}
	// A version below the highest is refused, even one never published.
	if _, err := st.PublishCatalog(ctx, store.CatalogRecord{Version: 3, KeyID: v2.KeyID, Envelope: []byte(`{"catalogue":3}`)}); !errors.Is(err, store.ErrCatalogNotNewer) {
		t.Errorf("v3 after v5: %v, want ErrCatalogNotNewer", err)
	}
	got, err = st.LatestCatalog(ctx)
	if err != nil || got.Version != 5 || !bytes.Equal(got.Envelope, v5.Envelope) || got.KeyID != v5.KeyID {
		t.Errorf("LatestCatalog after v5 = %+v, %v", got, err)
	}
	if v, err := st.LatestCatalogVersion(ctx); err != nil || v != 5 {
		t.Errorf("LatestCatalogVersion after v5 = %d, %v; want 5", v, err)
	}
}

// E03-REQ-12: an envelope published before is "already published" only
// while it is the highest one; once a higher version is published, a
// replay of it is refused with the highest version, since Daemons are
// served the highest one only.
func TestRepublishOlderCatalogIsRefused(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	v2 := store.CatalogRecord{Version: 2, KeyID: "0011223344556677", Envelope: []byte(`{"catalogue":2}`)}
	v3 := store.CatalogRecord{Version: 3, KeyID: "0011223344556677", Envelope: []byte(`{"catalogue":3}`)}
	for _, rec := range []store.CatalogRecord{v2, v3} {
		if stored, err := st.PublishCatalog(ctx, rec); err != nil || !stored {
			t.Fatalf("PublishCatalog v%d = %v, %v", rec.Version, stored, err)
		}
	}
	_, err := st.PublishCatalog(ctx, v2)
	if !errors.Is(err, store.ErrCatalogNotNewer) {
		t.Fatalf("replayed v2 under v3: %v, want ErrCatalogNotNewer", err)
	}
	var nn *store.CatalogNotNewerError
	if !errors.As(err, &nn) || nn.Highest != 3 {
		t.Errorf("replayed v2 under v3: %#v, want a CatalogNotNewerError with Highest 3", err)
	}
	if stored, err := st.PublishCatalog(ctx, v3); err != nil || stored {
		t.Errorf("replayed v3, the highest = %v, %v; want not stored, no error", stored, err)
	}
	got, err := st.LatestCatalog(ctx)
	if err != nil || got.Version != 3 || !bytes.Equal(got.Envelope, v3.Envelope) {
		t.Errorf("LatestCatalog = %+v, %v; want v3", got, err)
	}
}
