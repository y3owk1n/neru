//go:build linux

// Package gnomeshell is the GNOME source for the focused window.
//
// Mutter doesn't tell Wayland clients which window is focused or where. A
// bundled GNOME Shell extension owns org.neru.Shell on the session bus,
// answers FocusedWindow with app id, title and frame, and emits
// FocusedWindowChanged on focus, move, resize or retitle. The bridge caches
// the last answer.
//
// The shell loads new extensions only at login. If the shell is up and the
// extension isn't, the bridge installs and enables it for the next login.
package gnomeshell
