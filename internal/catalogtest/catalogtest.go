// Package catalogtest builds signed catalogues for tests: a key pair made in
// memory for each test (no private key in the repository nor in a binary),
// catalogues derived from the embedded one, the Adapter of a fork unknown
// to the embedded catalogue, and envelopes altered after signature. All
// data is synthetic.
package catalogtest

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"testing"

	"github.com/roketag33/syncsave/catalog"
	"github.com/roketag33/syncsave/internal/core/catalogsign"
)

// SampleFork is the id of the Adapter of an invented fork of Eden, unknown to
// the embedded catalogue; its root is {APPDATA}/sample-fork on Windows.
const SampleFork = "sample-fork"

// SampleForkName is its display name.
const SampleForkName = "Sample Fork"

// NewKey returns a new Ed25519 key pair, made in memory.
func NewKey(t testing.TB) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

// Catalog returns the embedded catalogue with catalog_version set to
// version, after edits on its decoded form.
func Catalog(t testing.TB, version int, edits ...func(map[string]any)) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(catalog.V0(), &m); err != nil {
		t.Fatal(err)
	}
	m["catalog_version"] = version
	for _, edit := range edits {
		edit(m)
	}
	out, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// AddSampleFork adds the Adapter sample-fork to a decoded catalogue: a copy
// of eden (same layout, key family, strategy and format family) found under
// {APPDATA}/sample-fork, whose process is sample-fork.exe.
func AddSampleFork(m map[string]any) {
	adapters := m["adapters"].([]any)
	var eden map[string]any
	for _, a := range adapters {
		if am := a.(map[string]any); am["id"] == "eden" {
			eden = am
		}
	}
	fork := map[string]any{}
	for k, v := range eden {
		fork[k] = v
	}
	fork["id"] = SampleFork
	fork["display_name"] = SampleForkName
	fork["roots"] = map[string]any{"windows": []any{"{APPDATA}/" + SampleFork}}
	fork["processes"] = map[string]any{"windows": []any{SampleFork + ".exe"}}
	m["adapters"] = append(adapters, fork)
}

// Edit returns an edit that applies change to the Adapter id.
func Edit(id string, change func(adapter map[string]any)) func(map[string]any) {
	return func(m map[string]any) {
		for _, a := range m["adapters"].([]any) {
			if am := a.(map[string]any); am["id"] == id {
				change(am)
			}
		}
	}
}

// Sign returns the envelope of a catalogue signed by priv.
func Sign(t testing.TB, cat []byte, priv ed25519.PrivateKey) []byte {
	t.Helper()
	env, err := catalogsign.Sign(cat, priv)
	if err != nil {
		t.Fatal(err)
	}
	return env
}

// Tamper returns a copy of an envelope made by Sign with one bit of its
// signature changed: the envelope stays well formed, its signature no longer
// matches. It panics when env is not an envelope.
func Tamper(env []byte) []byte {
	var m map[string]string
	if err := json.Unmarshal(env, &m); err != nil {
		panic("catalogtest.Tamper: not an envelope: " + err.Error())
	}
	sig, err := base64.StdEncoding.DecodeString(m["signature"])
	if err != nil || len(sig) == 0 {
		panic("catalogtest.Tamper: no signature")
	}
	sig[len(sig)/2] ^= 0x01
	m["signature"] = base64.StdEncoding.EncodeToString(sig)
	out, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		panic(err)
	}
	return append(out, '\n')
}

// Envelope decodes an envelope into its four fields, for tests that alter
// one of them.
func Envelope(t testing.TB, env []byte) map[string]string {
	t.Helper()
	var m map[string]string
	if err := json.Unmarshal(env, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// Encode encodes the four fields of an envelope again.
func Encode(t testing.TB, m map[string]string) []byte {
	t.Helper()
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
