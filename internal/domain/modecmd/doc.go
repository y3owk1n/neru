// Package modecmd is the grammar of a mode command.
//
// A mode command, such as "hints --action left_click", is a mode and its
// flags. It arrives typed after "neru", as a step in a hotkey binding, or over
// the IPC socket, and this package reads all three the same way. It holds the
// flag vocabulary, which modes accept which flag, and parsing, validating and
// rendering an [Activation].
//
// Each flag is one descriptor table entry with its parse, render, shape and
// one line help. Nothing switches over flag names, and a flag missing any of
// those doesn't compile.
//
// It can't import internal/config, since config imports it to validate
// bindings. Flag values live in internal/domain, beneath both.
package modecmd
