// Package flagref renders the mode-flag reference in docs/reference/cli.md from
// the descriptor table in internal/domain/modecmd.
//
// [Rewrite] replaces the generated region. A guardrail in internal/architecture
// fails the build when the document is stale.
package flagref
