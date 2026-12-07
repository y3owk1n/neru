// Package clipboard writes text to the system clipboard.
//
// It backs copy_text. Every write has a deadline and drops NUL bytes. Platform
// files: clipboard_darwin.go (pbcopy), clipboard_linux.go (wl-copy, xclip or
// xsel), clipboard_windows.go (Win32) and clipboard_other.go
// (CodeNotSupported). clipboard_unix.go runs the copier on macOS and Linux.
package clipboard
