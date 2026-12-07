// Package keybinding binds keys to action sequences.
//
// It handles global hotkey registration, per-mode overrides, and the held key
// repeat loop.
//
// Its small dependency interfaces are declared here, so the binder builds and
// tests without a daemon.
package keybinding
