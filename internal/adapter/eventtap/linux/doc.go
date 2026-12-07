// Package linux captures keys on Linux and owns the Wayland keyboard proxy and
// uinput scroll device. X11 taps the X server and Wayland reads evdev, picked
// at runtime. On Wayland the proxy holds every keyboard and re-emits through
// uinput (docs/adr/0014-the-wayland-keyboard-is-a-proxy.md).
package linux
