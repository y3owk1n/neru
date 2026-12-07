// Package loader finds, decodes, merges and validates the TOML config, watches
// it for reload, persists overrides, and backs `neru config set`. The schema,
// defaults and validators live in config, which never imports loader.
package loader
