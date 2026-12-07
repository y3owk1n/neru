// Package parity declares which platforms each writable word does something
// on, meaning every config option, mode flag and action (ADR 0013).
//
// It holds the vocabulary ([Platform], [Platforms], [Word]) and no table. Each
// word is declared beside its owner: options in internal/config, mode flags in
// internal/domain/modecmd, actions in internal/domain/action. The load warning,
// the `neru doctor` row and the docs table read those, and guardrails in
// internal/architecture fail when a word is undeclared.
package parity
