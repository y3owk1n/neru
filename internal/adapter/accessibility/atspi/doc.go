// Package atspi is the Linux accessibility backend. It walks the AT-SPI tree
// over D-Bus and asks the compositor for window geometry, since each one places
// AT-SPI coordinates differently. Everything else goes to the embedded
// native.Client. A new compositor needs one file here and a case in
// window_origin.go. Use the wlroots switch if it has an IPC socket, or the
// backend switch if platform.DetectLinuxBackend names it.
package atspi
