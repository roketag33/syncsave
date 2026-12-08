package catalogsign_test

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/catalogtest"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/catalogsign"
)

func wantCode(t *testing.T, name string, err error, code string) {
	t.Helper()
	if got := catalogsign.CodeOf(err); got != code {
		t.Errorf("%s: code %q (%v), want %q", name, got, err, code)
	}
}

// E03-REQ-03: a signed catalogue opens with its key and keeps its bytes.
func TestSignThenCheck(t *testing.T) {
	pub, priv := catalogtest.NewKey(t)
	cat := catalogtest.Catalog(t, 2, catalogtest.AddSampleFork)
	env := catalogtest.Sign(t, cat, priv)
	if !bytes.HasSuffix(env, []byte("\n")) {
		t.Error("the envelope does not end with a newline")
	}
	keys := catalogsign.NewKeySet(pub)
	opened, err := catalogsign.Open(env, keys)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(opened.Catalog, cat) || opened.KeyID != catalogsign.KeyID(pub) {
		t.Errorf("opened = %s %q", opened.Catalog, opened.KeyID)
	}
	checked, err := catalogsign.Check(env, keys, "0.1.0-dev")
	if err != nil {
		t.Fatal(err)
	}
	if checked.Catalog.CatalogVersion != 2 || !bytes.Equal(checked.Raw, cat) {
		t.Errorf("checked = version %d", checked.Catalog.CatalogVersion)
	}
	if _, ok := checked.Catalog.Lookup(catalogtest.SampleFork); !ok {
		t.Error("sample-fork is not in the checked catalogue")
	}
	// The Service checks without a Daemon version.
	if _, err := catalogsign.Check(env, keys, ""); err != nil {
		t.Errorf("check without a Daemon version: %v", err)
	}
}

func TestKeyID(t *testing.T) {
	pub, _ := catalogtest.NewKey(t)
	id := catalogsign.KeyID(pub)
	if len(id) != 16 || strings.ToLower(id) != id || strings.Trim(id, "0123456789abcdef") != "" {
		t.Errorf("KeyID = %q, want 16 lower-case hex digits", id)
	}
	other, _ := catalogtest.NewKey(t)
	if catalogsign.KeyID(other) == id {
		t.Error("two keys share a key id")
	}
	if n := catalogsign.NewKeySet(pub, other, ed25519.PublicKey("short")).Len(); n != 2 {
		t.Errorf("NewKeySet kept %d keys, want 2", n)
	}
	var none *catalogsign.KeySet
	if none.Len() != 0 || len(none.IDs()) != 0 {
		t.Error("a nil key set must be empty")
	}
}

// E03-REQ-04, E03-REQ-08: an envelope changed after signature, an unknown
// key, an empty set and a malformed envelope are refused before the
// catalogue is read.
func TestOpenRefusals(t *testing.T) {
	pub, priv := catalogtest.NewKey(t)
	keys := catalogsign.NewKeySet(pub)
	cat := catalogtest.Catalog(t, 2)
	env := catalogtest.Sign(t, cat, priv)

	_, err := catalogsign.Open(catalogtest.Tamper(env), keys)
	wantCode(t, "tampered signature", err, catalogsign.CodeInvalidSignature)

	// One byte of the catalogue changed after signature.
	m := catalogtest.Envelope(t, env)
	raw, _ := base64.StdEncoding.DecodeString(m["catalog"])
	raw[len(raw)/2] ^= 0x20
	m["catalog"] = base64.StdEncoding.EncodeToString(raw)
	_, err = catalogsign.Open(catalogtest.Encode(t, m), keys)
	wantCode(t, "modified catalogue", err, catalogsign.CodeInvalidSignature)

	other, _ := catalogtest.NewKey(t)
	_, err = catalogsign.Open(env, catalogsign.NewKeySet(other))
	wantCode(t, "unknown key", err, catalogsign.CodeUntrustedKey)
	_, err = catalogsign.Open(env, catalogsign.NewKeySet())
	wantCode(t, "empty key set", err, catalogsign.CodeNoTrustedKey)
	_, err = catalogsign.Open(env, nil)
	wantCode(t, "nil key set", err, catalogsign.CodeNoTrustedKey)

	// A key id swapped for another trusted key does not verify.
	_, otherPriv := catalogtest.NewKey(t)
	both := catalogsign.NewKeySet(pub, otherPriv.Public().(ed25519.PublicKey))
	m = catalogtest.Envelope(t, env)
	m["key_id"] = catalogsign.KeyID(otherPriv.Public().(ed25519.PublicKey))
	_, err = catalogsign.Open(catalogtest.Encode(t, m), both)
	wantCode(t, "key id of another trusted key", err, catalogsign.CodeInvalidSignature)

	malformed := map[string][]byte{
		"not json":      []byte("not json"),
		"array":         []byte(`[1]`),
		"trailing data": append(bytes.Clone(env), []byte(" {}")...),
		"unknown field": withField(t, env, "extra", "1"),
		"other format":  withField(t, env, "format", "syncsave-signed-catalog-v2"),
		"no key id":     withField(t, env, "key_id", ""),
		// "QR==" decodes to "A" only when the trailing bits are not checked.
		"loose base64":   withField(t, env, "catalog", "QR=="),
		"not base64":     withField(t, env, "catalog", "not base64!"),
		"empty catalog":  withField(t, env, "catalog", ""),
		"short sig":      withField(t, env, "signature", base64.StdEncoding.EncodeToString([]byte("short"))),
		"sig not base64": withField(t, env, "signature", "!!!!"),
		"too large":      bytes.Repeat([]byte(" "), catalogsign.MaxEnvelopeBytes+1),
	}
	for name, e := range malformed {
		_, err := catalogsign.Open(e, keys)
		wantCode(t, name, err, catalogsign.CodeInvalidEnvelope)
	}
}

func withField(t *testing.T, env []byte, key, value string) []byte {
	t.Helper()
	m := catalogtest.Envelope(t, env)
	m[key] = value
	return catalogtest.Encode(t, m)
}

// E03-REQ-10, E03-REQ-11, INV-2, AD-09: a well signed catalogue is still
// refused for its format version, the version of the Daemon it needs, a
// denied target or an unknown strategy.
func TestCheckRefusals(t *testing.T) {
	pub, priv := catalogtest.NewKey(t)
	keys := catalogsign.NewKeySet(pub)
	sign := func(edits ...func(map[string]any)) []byte {
		return catalogtest.Sign(t, catalogtest.Catalog(t, 2, edits...), priv)
	}
	_, err := catalogsign.Check(sign(func(m map[string]any) { m["format_version"] = 1 }), keys, "0.1.0")
	wantCode(t, "format_version 1", err, catalogsign.CodeUnsupportedFormat)
	_, err = catalogsign.Check(sign(func(m map[string]any) { m["min_daemon_version"] = "99.0.0" }), keys, "0.1.0-dev")
	wantCode(t, "newer Daemon", err, catalogsign.CodeDaemonTooOld)
	// Without a Daemon version (the Service), the minimum is not compared.
	if _, err := catalogsign.Check(sign(func(m map[string]any) { m["min_daemon_version"] = "99.0.0" }), keys, ""); err != nil {
		t.Errorf("Service check of a catalogue for a newer Daemon: %v", err)
	}
	refused := map[string]func(map[string]any){
		"layout under nand/system": catalogtest.Edit("eden", func(a map[string]any) {
			a["save_layout"] = "nand/system/save/{profile}/{title_id}"
		}),
		"root ending with keys": catalogtest.Edit("eden", func(a map[string]any) {
			a["roots"] = map[string]any{"windows": []any{"{APPDATA}/eden/keys"}}
		}),
		"unknown strategy":   catalogtest.Edit("eden", func(a map[string]any) { a["translation_strategy"] = "run_this_code" }),
		"unknown key family": catalogtest.Edit("eden", func(a map[string]any) { a["key_family"] = "ps2-serial" }),
		"unknown field":      func(m map[string]any) { m["script"] = "rm -rf /" },
	}
	for name, edit := range refused {
		_, err := catalogsign.Check(sign(edit), keys, "0.1.0")
		wantCode(t, name, err, catalogsign.CodeInvalidCatalog)
	}
	// A signed body that is not even a JSON object.
	_, err = catalogsign.Check(catalogtest.Sign(t, []byte(`[1, 2]`), priv), keys, "0.1.0")
	wantCode(t, "not an object", err, catalogsign.CodeInvalidCatalog)
}

// AD-09: the binary embeds a valid list of trusted keys, empty until the
// founder adds the key of production.
func TestEmbeddedKeysParse(t *testing.T) {
	keys, err := catalogsign.EmbeddedKeys()
	if err != nil {
		t.Fatalf("catalog/keys.json: %v", err)
	}
	for _, id := range keys.IDs() {
		if len(id) != 16 {
			t.Errorf("embedded key id %q", id)
		}
	}
}

func TestParseKeys(t *testing.T) {
	pub, _ := catalogtest.NewKey(t)
	entry := func(id, key string) map[string]any {
		return map[string]any{"key_id": id, "public_key": key, "note": "test key"}
	}
	encode := func(v any) []byte {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	b64 := base64.StdEncoding.EncodeToString(pub)
	good := encode(map[string]any{"format": catalogsign.KeysFormat, "keys": []any{entry(catalogsign.KeyID(pub), b64)}})
	keys, err := catalogsign.ParseKeys(good)
	if err != nil || keys.Len() != 1 || keys.IDs()[0] != catalogsign.KeyID(pub) {
		t.Fatalf("ParseKeys = %v, %v", keys.IDs(), err)
	}
	other, _ := catalogtest.NewKey(t)
	bad := map[string][]byte{
		"wrong key id":  encode(map[string]any{"format": catalogsign.KeysFormat, "keys": []any{entry(catalogsign.KeyID(other), b64)}}),
		"short key":     encode(map[string]any{"format": catalogsign.KeysFormat, "keys": []any{entry("0011223344556677", base64.StdEncoding.EncodeToString([]byte("short")))}}),
		"listed twice":  encode(map[string]any{"format": catalogsign.KeysFormat, "keys": []any{entry(catalogsign.KeyID(pub), b64), entry(catalogsign.KeyID(pub), b64)}}),
		"other format":  encode(map[string]any{"format": "keys-v0", "keys": []any{}}),
		"unknown field": encode(map[string]any{"format": catalogsign.KeysFormat, "keys": []any{}, "private_key": "x"}),
		"entry field":   encode(map[string]any{"format": catalogsign.KeysFormat, "keys": []any{map[string]any{"key_id": catalogsign.KeyID(pub), "public_key": b64, "secret": "x"}}}),
		"not json":      []byte("keys"),
	}
	for name, data := range bad {
		if _, err := catalogsign.ParseKeys(data); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

// The embedded catalogue itself passes the checks of a received one.
func TestEmbeddedCatalogueWouldBeAccepted(t *testing.T) {
	pub, priv := catalogtest.NewKey(t)
	env := catalogtest.Sign(t, catalogtest.Catalog(t, 1), priv)
	checked, err := catalogsign.Check(env, catalogsign.NewKeySet(pub), "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	embedded, err := adapters.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if err := checked.Catalog.KeepsKeysOf(embedded); err != nil {
		t.Error(err)
	}
}
