// Package keyfeed types keys into the focused app for the `neru key` action.
// Keys arrive in keyvocab.CanonicalHotkeyForPlatform form ("a", "Return",
// "Ctrl+c") and are normalized here before the platform slot posts them.
//
// Platform slots: keyfeed_darwin.go (CGEventPost), keyfeed_linux.go (uinput
// when /dev/uinput is writable, else zwp_virtual_keyboard_v1 on wlroots),
// keyfeed_windows.go (SendInput), keyfeed_other.go (CodeNotSupported).
package keyfeed
