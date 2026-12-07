package configs

import _ "embed"

// DefaultConfig contains the default configuration file contents.
//
//go:embed default-config.toml
var DefaultConfig []byte

// ShippedExamples are the configs published under configs/. They're listed,
// not globbed, so local test configs in that directory stay out of the tests.
// Only default-config.toml is embedded. Tests read the rest from disk.
var ShippedExamples = []string{
	"default-config.toml",
	"grid-only-config.toml",
	"hints-only-config.toml",
	"recursive-grid-only-config.toml",
}
