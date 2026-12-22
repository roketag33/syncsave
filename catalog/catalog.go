// Package catalog embeds the base catalogue of Adapters (AD-09): the Daemon
// ships it so that a first run finds the emulators without network. The
// format is described by contracts/catalog/adapter.schema.json; the Core
// parses and validates it (internal/core/adapters).
//
// It also embeds the public keys that sign the catalogues received from the
// Service (keys.json, read by internal/core/catalogsign). The list is empty
// until the founder adds the key of production: without a key, every
// received catalogue is refused and the embedded one stays in use. Only
// public keys go here; the private key is a secret of the GitHub environment
// "catalog" (AD-09, AD-24), never in the repository nor on roketlab.
package catalog

import (
	"bytes"
	_ "embed"
)

//go:embed v0/catalog.json
var v0 []byte

//go:embed keys.json
var keys []byte

// V0 returns a copy of the embedded catalogue, format version 0.
func V0() []byte { return bytes.Clone(v0) }

// TrustedKeys returns a copy of the embedded list of trusted public keys
// (format syncsave-catalog-keys-v1, see contracts/catalog/signed-catalog.md).
func TrustedKeys() []byte { return bytes.Clone(keys) }
