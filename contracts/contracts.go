// Package contracts embeds the contract files that a binary needs at run
// time: catalog-tool validates a catalogue against the schema of the
// Adapters before it signs or accepts it (E03-REQ-04).
package contracts

import (
	"bytes"
	_ "embed"
)

//go:embed catalog/adapter.schema.json
var adapterSchema []byte

// AdapterSchemaName is the name under which the schema is compiled.
const AdapterSchemaName = "adapter.schema.json"

// AdapterSchema returns a copy of contracts/catalog/adapter.schema.json.
func AdapterSchema() []byte { return bytes.Clone(adapterSchema) }
