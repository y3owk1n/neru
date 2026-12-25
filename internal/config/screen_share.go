package config

import "github.com/y3owk1n/neru/v2/internal/domain/parity"

// ScreenShareHideOption is the option that hides the overlay from a screen
// share. toggle-screen-share switches the same state at runtime.
const ScreenShareHideOption = "general.hide_overlay_in_screen_share"

// HidesFromScreenShare reports whether hiding the overlay from a screen share
// works on platform, per the option's platform column. Every path that sets
// the hidden state checks this first.
func HidesFromScreenShare(platform parity.Platform) bool {
	word, _ := PlatformSupport().Lookup(parity.KindOption, ScreenShareHideOption, "")

	return word.Platforms.Supports(platform)
}

// HidesFromScreenShareHere is HidesFromScreenShare for the current platform.
// False on an undeclared one.
func HidesFromScreenShareHere() bool {
	platform, known := parity.Current()

	return known && HidesFromScreenShare(platform)
}

// ScreenShareHideNote says why screen share hiding does nothing on Linux.
const ScreenShareHideNote = noteScreenShareHide
