package api_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/roketag33/syncsave/internal/catalogtest"
	"github.com/roketag33/syncsave/internal/core/catalogsign"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/store"
)

// getCatalog asks GET /v1/catalog of srv with an optional If-None-Match.
func getCatalog(t *testing.T, srv *httptest.Server, token, ifNoneMatch string) response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, srv.URL+"/v1/catalog", nil)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if ifNoneMatch != "" {
		req.Header.Set("If-None-Match", ifNoneMatch)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response{status: resp.StatusCode, header: resp.Header, body: b}
}

// countingCatalogs counts the reads of a whole envelope.
type countingCatalogs struct {
	api.CatalogStore
	envelopes atomic.Int32
}

func (c *countingCatalogs) LatestCatalog(ctx context.Context) (store.CatalogRecord, error) {
	c.envelopes.Add(1)
	return c.CatalogStore.LatestCatalog(ctx)
}

// E03-REQ-05: an enrolled Device gets the exact bytes of the published
// envelope with the ETag of its version, and 304 when it already holds it,
// answered without reading the envelope.
func TestAPICatalog(t *testing.T) {
	e := newEnv(t, 0)
	ctx := context.Background()

	// Without a catalogue store: 404.
	problem(t, e.do(http.MethodGet, "/v1/catalog", e.token, nil), http.StatusNotFound, protocol.CodeCatalogNotFound)

	catalogs := &countingCatalogs{CatalogStore: e.st}
	h, err := api.New(api.Options{Store: e.st, Blobs: e.blobs, Catalogs: catalogs})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	// Nothing published yet: 404.
	problem(t, getCatalog(t, srv, e.token, ""), http.StatusNotFound, protocol.CodeCatalogNotFound)

	pub, priv := catalogtest.NewKey(t)
	env := catalogtest.Sign(t, catalogtest.Catalog(t, 2, catalogtest.AddSampleFork), priv)
	if _, err := e.st.PublishCatalog(ctx, store.CatalogRecord{Version: 2, KeyID: catalogsign.KeyID(pub), Envelope: env}); err != nil {
		t.Fatal(err)
	}
	r := getCatalog(t, srv, e.token, "")
	if r.status != http.StatusOK || !bytes.Equal(r.body, env) {
		t.Fatalf("GET /v1/catalog = %d, %d bytes; want 200 and the %d published bytes", r.status, len(r.body), len(env))
	}
	for name, want := range map[string]string{
		"ETag":                   `"2"`,
		"Content-Type":           "application/json",
		"Cache-Control":          "no-store",
		"X-Content-Type-Options": "nosniff",
	} {
		if got := r.header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	// The served bytes still open with the key that signed them.
	if _, err := catalogsign.Check(r.body, catalogsign.NewKeySet(pub), "0.1.0"); err != nil {
		t.Errorf("served envelope: %v", err)
	}

	full := catalogs.envelopes.Load()
	for _, inm := range []string{`"2"`, `W/"2"`, `"1", "2"`, `*`} {
		r := getCatalog(t, srv, e.token, inm)
		if r.status != http.StatusNotModified || len(r.body) != 0 || r.header.Get("ETag") != `"2"` {
			t.Errorf("If-None-Match %s: %d, %d bytes, ETag %q; want 304", inm, r.status, len(r.body), r.header.Get("ETag"))
		}
	}
	if n := catalogs.envelopes.Load() - full; n != 0 {
		t.Errorf("%d envelopes read for the 304 answers, want 0", n)
	}
	if r := getCatalog(t, srv, e.token, `"1"`); r.status != http.StatusOK || !bytes.Equal(r.body, env) {
		t.Errorf("If-None-Match of an older version: %d", r.status)
	}

	// Only enrolled Devices.
	problem(t, getCatalog(t, srv, "", ""), http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)
	problem(t, getCatalog(t, srv, "ssd_"+"unknown", ""), http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/catalog", nil)
	req.Header.Set("Authorization", "Bearer "+e.token)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	problem(t, response{status: resp.StatusCode, header: resp.Header, body: b}, http.StatusMethodNotAllowed, protocol.CodeMethodNotAllowed)

	// A newer catalogue replaces it for the Daemon that holds version 2.
	env3 := catalogtest.Sign(t, catalogtest.Catalog(t, 3), priv)
	if _, err := e.st.PublishCatalog(ctx, store.CatalogRecord{Version: 3, KeyID: catalogsign.KeyID(pub), Envelope: env3}); err != nil {
		t.Fatal(err)
	}
	if r := getCatalog(t, srv, e.token, `"2"`); r.status != http.StatusOK || !bytes.Equal(r.body, env3) || r.header.Get("ETag") != `"3"` {
		t.Errorf("after v3: %d, ETag %q", r.status, r.header.Get("ETag"))
	}

	// Synchronisation disabled: 503 like every route.
	off, err := api.New(api.Options{Catalogs: e.st})
	if err != nil {
		t.Fatal(err)
	}
	offSrv := httptest.NewServer(off)
	t.Cleanup(offSrv.Close)
	problem(t, getCatalog(t, offSrv, e.token, ""), http.StatusServiceUnavailable, protocol.CodeSyncDisabled)
}
