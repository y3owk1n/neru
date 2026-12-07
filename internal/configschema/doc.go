// Package configschema renders the JSON Schema for config.toml from the
// config structs.
//
// Editors use it to complete and check a config file. Taplo and Even Better
// TOML find it through the `#:schema` line `neru config init` writes. Built
// from the `toml` tags of [config.Config]. Defaults, example and reference
// rows stay hand-written (docs/adr/0006).
//
// `just genschema` writes [Render]'s output to schemas/config.schema.json. A
// guardrail in internal/architecture fails while it's out of date.
package configschema
