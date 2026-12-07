// Package kwin is the KWin source for the focused window's geometry.
//
// Wayland clients can't ask where another window is, and KWin has no CLI for
// it. This package installs a KWin script that pushes the focused window's
// client geometry to a Neru D-Bus service on every focus change, and caches
// the last value.
//
// The AT-SPI client and SystemPort.FocusedWindowBounds both read the bridge
// returned by Shared.
package kwin
