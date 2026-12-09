package catalog_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/catalogtest"
	"github.com/roketag33/syncsave/internal/core/catalogsign"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/catalog"
	"github.com/roketag33/syncsave/internal/server/store"
)

// fakeStore keeps catalogues in memory with the rules of the real store.
type fakeStore struct {
	recs []store.CatalogRecord
	err  error
}

func (f *fakeStore) PublishCatalog(_ context.Context, rec store.CatalogRecord) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	highest := 0
	for _, r := range f.recs {
		highest = max(highest, r.Version)
	}
	for _, r := range f.recs {
		if r.Version == rec.Version && bytes.Equal(r.Envelope, rec.Envelope) && r.Version == highest {
			return false, nil
		}
	}
	if highest >= rec.Version {
		return false, &store.CatalogNotNewerError{Highest: highest}
	}
	f.recs = append(f.recs, rec)
	return true, nil
}

func wantRefusal(t *testing.T, name string, err error, status int, code string) {
	t.Helper()
	var r *catalog.Refusal
	if !errors.As(err, &r) {
		t.Errorf("%s: %v, want a refusal %s", name, err, code)
		return
	}
	if r.Status != status || r.Code != code {
		t.Errorf("%s: refusal %d %s, want %d %s", name, r.Status, r.Code, status, code)
	}
	p := r.Problem()
	if p.Status != status || p.Code != code || p.Type != "about:blank" || p.Title != http.StatusText(status) {
		t.Errorf("%s: problem %+v", name, p)
	}
}

// E03-REQ-05, E03-REQ-06: a well signed catalogue is kept once; a refused
// one is an RFC 9457 problem with a stable code and nothing is kept.
func TestPublish(t *testing.T) {
	ctx := context.Background()
	pub, priv := catalogtest.NewKey(t)
	keys := catalogsign.NewKeySet(pub)
	st := &fakeStore{}

	env := catalogtest.Sign(t, catalogtest.Catalog(t, 2, catalogtest.AddSampleFork), priv)
	got, err := catalog.Publish(ctx, st, keys, env)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != 2 || got.KeyID != catalogsign.KeyID(pub) || !got.Stored {
		t.Errorf("Publish = %+v", got)
	}
	if len(st.recs) != 1 || !bytes.Equal(st.recs[0].Envelope, env) || st.recs[0].KeyID != got.KeyID {
		t.Fatalf("store = %+v", st.recs)
	}
	// The same envelope again: success without change.
	if got, err := catalog.Publish(ctx, st, keys, env); err != nil || got.Stored {
		t.Errorf("replay = %+v, %v", got, err)
	}
	// A catalogue for a newer Daemon is published: each Daemon compares.
	newer := catalogtest.Sign(t, catalogtest.Catalog(t, 3, func(m map[string]any) { m["min_daemon_version"] = "99.0.0" }), priv)
	if _, err := catalog.Publish(ctx, st, keys, newer); err != nil {
		t.Errorf("catalogue for a newer Daemon: %v", err)
	}
	// E03-REQ-12: the envelope of version 2, published before, is no longer
	// "already published" once version 3 is: its content must be signed
	// again under a higher version.
	_, err = catalog.Publish(ctx, st, keys, env)
	wantRefusal(t, "older envelope published again", err, 409, protocol.CodeCatalogNotNewer)
	var older *catalog.Refusal
	if errors.As(err, &older) && (!strings.Contains(older.Detail, "sign its content again") || !strings.Contains(older.Detail, "above 3")) {
		t.Errorf("detail %q does not say to sign the content again above 3", older.Detail)
	}
	if len(st.recs) != 2 {
		t.Errorf("store = %+v, want v2 and v3 only", st.recs)
	}

	_, otherPriv := catalogtest.NewKey(t)
	refused := map[string]struct {
		env    []byte
		keys   *catalogsign.KeySet
		status int
		code   string
	}{
		"bad signature":   {catalogtest.Tamper(catalogtest.Sign(t, catalogtest.Catalog(t, 4), priv)), keys, 422, catalogsign.CodeInvalidSignature},
		"unknown key":     {catalogtest.Sign(t, catalogtest.Catalog(t, 4), otherPriv), keys, 422, catalogsign.CodeUntrustedKey},
		"no trusted key":  {catalogtest.Sign(t, catalogtest.Catalog(t, 4), priv), catalogsign.NewKeySet(), 422, catalogsign.CodeNoTrustedKey},
		"not an envelope": {[]byte("catalogue"), keys, 400, catalogsign.CodeInvalidEnvelope},
		"format 1":        {catalogtest.Sign(t, catalogtest.Catalog(t, 4, func(m map[string]any) { m["format_version"] = 1 }), priv), keys, 422, catalogsign.CodeUnsupportedFormat},
		"nand/system": {catalogtest.Sign(t, catalogtest.Catalog(t, 4, catalogtest.Edit("eden", func(a map[string]any) {
			a["save_layout"] = "nand/system/save/{profile}/{title_id}"
		})), priv), keys, 422, catalogsign.CodeInvalidCatalog},
		"root ending with keys": {catalogtest.Sign(t, catalogtest.Catalog(t, 4, catalogtest.Edit("eden", func(a map[string]any) {
			a["roots"] = map[string]any{"windows": []any{"{APPDATA}/eden/keys"}}
		})), priv), keys, 422, catalogsign.CodeInvalidCatalog},
		"older version":   {catalogtest.Sign(t, catalogtest.Catalog(t, 1), priv), keys, 409, protocol.CodeCatalogNotNewer},
		"same version":    {catalogtest.Sign(t, catalogtest.Catalog(t, 3), priv), keys, 409, protocol.CodeCatalogNotNewer},
		"version too big": {catalogtest.Sign(t, catalogtest.Catalog(t, 4, func(m map[string]any) { m["catalog_version"] = int64(1) << 31 }), priv), keys, 422, catalogsign.CodeInvalidCatalog},
	}
	for name, c := range refused {
		before := len(st.recs)
		_, err := catalog.Publish(ctx, st, c.keys, c.env)
		wantRefusal(t, name, err, c.status, c.code)
		if len(st.recs) != before {
			t.Errorf("%s: a catalogue was kept", name)
		}
	}

	// A store failure is not a refusal.
	failing := &fakeStore{err: errors.New("database down")}
	_, err = catalog.Publish(ctx, failing, keys, catalogtest.Sign(t, catalogtest.Catalog(t, 9), priv))
	var r *catalog.Refusal
	if err == nil || errors.As(err, &r) {
		t.Errorf("store failure: %v", err)
	}
}
