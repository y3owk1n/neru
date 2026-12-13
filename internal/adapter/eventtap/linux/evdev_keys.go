//go:build linux

package linux

import "strings"

const (
	evdevEventKey uint16 = 0x01

	evdevValueRelease int32 = 0
	evdevValuePress   int32 = 1
	evdevValueRepeat  int32 = 2

	evdevKeyBackspace  uint16 = 14
	evdevKeyQ          uint16 = 16
	evdevKeyU          uint16 = 22
	evdevKeyEnter      uint16 = 28
	evdevKeyLeftCtrl   uint16 = 29
	evdevKeyA          uint16 = 30
	evdevKeyJ          uint16 = 36
	evdevKeySemicolon  uint16 = 39
	evdevKeyLeftShift  uint16 = 42
	evdevKeyC          uint16 = 46
	evdevKeyB          uint16 = 48
	evdevKeySlash      uint16 = 53
	evdevKeyRightShift uint16 = 54
	evdevKeyLeftAlt    uint16 = 56
	evdevKeyF1         uint16 = 59
	evdevKeyKP7        uint16 = 71
	evdevKeyF12        uint16 = 88
	evdevKeyRightCtrl  uint16 = 97
	evdevKeyRightAlt   uint16 = 100
	evdevKeyHome       uint16 = 102
	evdevKeyPageUp     uint16 = 104
	evdevKeyLeft       uint16 = 105
	evdevKeyEnd        uint16 = 107
	evdevKeyPageDown   uint16 = 109
	evdevKeyInsert     uint16 = 110
	evdevKeyLeftMeta   uint16 = 125
	evdevKeyRightMeta  uint16 = 126
	// evdevKeyF15 is KEY_F15, with a real keysym. cancelModifierShortcut taps it
	// because Hyprland reads a NoSymbol key as a wheel event under held Super.
	evdevKeyF15 uint16 = 185

	evdevModifierShift = "shift"
	evdevModifierCtrl  = "ctrl"
	evdevModifierAlt   = "alt"
	evdevModifierCmd   = "cmd"

	// Config aliases for the modifier names.
	evdevModifierAliasControl = "control"
	evdevModifierAliasOption  = "option"
	evdevModifierAliasSuper   = "super"

	evdevPrefixShift = "Shift+"
	evdevPrefixCtrl  = "Ctrl+"
	evdevPrefixAlt   = "Alt+"
	evdevPrefixCmd   = "Cmd+"

	evdevKeyNameReturn    = "Return"
	evdevKeyNameTab       = "Tab"
	evdevKeyNameEscape    = "Escape"
	evdevKeyNameBackspace = "Backspace"
	evdevKeyNameDelete    = "Delete"
	evdevKeyNameLeft      = "Left"
	evdevKeyNameRight     = "Right"
	evdevKeyNameDown      = "Down"
	evdevKeyNameHome      = "Home"
	evdevKeyNameEnd       = "End"
	evdevKeyNamePageUp    = "PageUp"
	evdevKeyNamePageDown  = "PageDown"
	evdevKeyNameInsert    = "Insert"
	evdevKeyNameF1        = "F1"
	evdevKeyNameF2        = "F2"
	evdevKeyNameF3        = "F3"
	evdevKeyNameF4        = "F4"
	evdevKeyNameF5        = "F5"
	evdevKeyNameF6        = "F6"
	evdevKeyNameF7        = "F7"
	evdevKeyNameF8        = "F8"
	evdevKeyNameF9        = "F9"
	evdevKeyNameF10       = "F10"
	evdevKeyNameF11       = "F11"
	evdevKeyNameF12       = "F12"
	evdevKeyNameF13       = "F13"
	evdevKeyNameF14       = "F14"
	evdevKeyNameF15       = "F15"
	evdevKeyNameF16       = "F16"
	evdevKeyNameF17       = "F17"
	evdevKeyNameF18       = "F18"
	evdevKeyNameF19       = "F19"
	evdevKeyNameF20       = "F20"
	evdevKeyNameF21       = "F21"
	evdevKeyNameF22       = "F22"
	evdevKeyNameF23       = "F23"
	evdevKeyNameF24       = "F24"
)

var evdevModifierNames = map[uint16]string{
	evdevKeyLeftShift:  evdevModifierShift,
	evdevKeyRightShift: evdevModifierShift,
	evdevKeyLeftCtrl:   evdevModifierCtrl,
	evdevKeyRightCtrl:  evdevModifierCtrl,
	evdevKeyLeftAlt:    evdevModifierAlt,
	evdevKeyRightAlt:   evdevModifierAlt,
	evdevKeyLeftMeta:   evdevModifierCmd,
	evdevKeyRightMeta:  evdevModifierCmd,
}

// evdevKeyNames names linux/input-event-codes.h KEY_* codes with no layout,
// the fallback when xkb state creation fails. Unlisted codes are dropped.
var evdevKeyNames = map[uint16]string{
	30: "a", 48: "b", 46: "c", 32: "d", 18: "e", 33: "f", 34: "g", 35: "h", 23: "i", 36: "j",
	37: "k", 38: "l", 50: "m", 49: "n", 24: "o", 25: "p", 16: "q", 19: "r", 31: "s", 20: "t",
	22: "u", 47: "v", 17: "w", 45: "x", 21: "y", 44: "z",
	11: "0", 2: "1", 3: "2", 4: "3", 5: "4", 6: "5", 7: "6", 8: "7", 9: "8", 10: "9",
	12: "-", 13: "=", 26: "[", 27: "]", 43: "\\", 39: ";", 40: "'", 41: "`", 51: ",", 52: ".",
	53: "/", 28: evdevKeyNameReturn, 57: "Space", 15: evdevKeyNameTab, 1: evdevKeyNameEscape,
	14: evdevKeyNameBackspace, 111: evdevKeyNameDelete, 105: evdevKeyNameLeft,
	106: evdevKeyNameRight, 103: "Up", 108: evdevKeyNameDown, 102: evdevKeyNameHome,
	107: evdevKeyNameEnd, 104: evdevKeyNamePageUp,
	109: evdevKeyNamePageDown, 110: evdevKeyNameInsert,
	59: evdevKeyNameF1, 60: evdevKeyNameF2, 61: evdevKeyNameF3, 62: evdevKeyNameF4,
	63: evdevKeyNameF5, 64: evdevKeyNameF6, 65: evdevKeyNameF7, 66: evdevKeyNameF8,
	67: evdevKeyNameF9, 68: evdevKeyNameF10, 87: evdevKeyNameF11, 88: evdevKeyNameF12,
	183: evdevKeyNameF13, 184: evdevKeyNameF14, 185: evdevKeyNameF15, 186: evdevKeyNameF16,
	187: evdevKeyNameF17, 188: evdevKeyNameF18, 189: evdevKeyNameF19, 190: evdevKeyNameF20,
	191: evdevKeyNameF21, 192: evdevKeyNameF22, 193: evdevKeyNameF23, 194: evdevKeyNameF24,

	// Keypad names match what neru_normalize_xkb_name gives with NumLock off
	// (internal/adapter/platform/linux/wayland_keymap.c), so every Linux tap
	// agrees. The ten dual function keys are wrong with NumLock on.
	55: "*", 74: "-", 78: "+", 98: "/", 96: evdevKeyNameReturn, 76: "5", 71: evdevKeyNameHome,
	72: "Up", 73: evdevKeyNamePageUp, 75: evdevKeyNameLeft, 77: evdevKeyNameRight,
	79: evdevKeyNameEnd,
	80: evdevKeyNameDown, 81: evdevKeyNamePageDown, 82: evdevKeyNameInsert, 83: evdevKeyNameDelete,
}

type evdevModifierState struct {
	linuxModifierState
}

// prefix is the modifier part of a chord name, in shift+ctrl+alt+cmd order.
// The evdev and X11 taps share it so a binding matches on both
// (docs/contributing/platform-internals.md, "One key, one name").
func (s *linuxModifierState) prefix() string {
	if s == nil {
		return ""
	}

	var prefix strings.Builder

	if s.shift > 0 {
		prefix.WriteString(evdevPrefixShift)
	}

	if s.ctrl > 0 {
		prefix.WriteString(evdevPrefixCtrl)
	}

	if s.alt > 0 {
		prefix.WriteString(evdevPrefixAlt)
	}

	if s.cmd > 0 {
		prefix.WriteString(evdevPrefixCmd)
	}

	return prefix.String()
}

func evdevModifierName(code uint16) string {
	return evdevModifierNames[code]
}

func evdevKeyName(code uint16) string {
	return evdevKeyNames[code]
}
