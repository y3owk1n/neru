// Package supportref renders the published platform-support table from the
// declarations that own the words.
//
// The table in docs/reference/platform-support.md lists every option, mode
// flag and action that doesn't work the same on all three platforms, taken
// from [parity.Declaration.Limited]. See
// docs/adr/0013-parity-is-measured-in-words-not-subsystems.md.
//
// `just gensupportref` writes it with [Rewrite], and a guardrail test in
// internal/architecture fails when the page is stale.
package supportref
