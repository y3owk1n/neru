// Package sequence runs action sequences: ordered steps that are each an
// action, a shell command, a mode name, or a macro. Hotkeys, held-key repeat,
// --on-exit and the "run" command all go through Executor. Its dependencies
// are functions and one-method interfaces, so it imports neither modes nor IPC.
package sequence
