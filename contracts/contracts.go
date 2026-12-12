// Package contracts embeds the contract files that a binary needs at run
// time: catalog-tool validates a catalogue against the schema of the
// Adapters before it signs or accepts it (E03-REQ-04), and the telemetry
// relay of the Service validates each anonymous event against the schema
// of the events (story 2.4, AD-21).
package contracts

import (
	"bytes"
	_ "embed"
)

//go:embed catalog/adapter.schema.json
var adapterSchema []byte

//go:embed telemetry/events.schema.json
var eventsSchema []byte

// AdapterSchemaName is the name under which the schema is compiled.
const AdapterSchemaName = "adapter.schema.json"

// EventsSchemaName is the name under which the schema of the anonymous
// events is compiled.
const EventsSchemaName = "events.schema.json"

// AdapterSchema returns a copy of contracts/catalog/adapter.schema.json.
func AdapterSchema() []byte { return bytes.Clone(adapterSchema) }

// EventsSchema returns a copy of contracts/telemetry/events.schema.json.
func EventsSchema() []byte { return bytes.Clone(eventsSchema) }
