// Package catalog embeds the base catalogue of Adapters (AD-09): the Daemon
// ships it so that a first run finds the emulators without network. The
// format is described by contracts/catalog/adapter.schema.json; the Core
// parses and validates it (internal/core/adapters).
package catalog

import (
	"bytes"
	_ "embed"
)

//go:embed v0/catalog.json
var v0 []byte

// V0 returns a copy of the embedded catalogue, format version 0.
func V0() []byte { return bytes.Clone(v0) }
