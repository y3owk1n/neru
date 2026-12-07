//go:build linux

// Package inject posts Linux mouse input through XTest on X11, the wlroots
// virtual pointer or libei on Wayland, and the uinput wheel on Hyprland. It
// also holds the modifier presses and the X11 key feed.
//
// It sits outside platform/linux because it imports eventtap/linux, which
// imports platform/linux.
package inject
