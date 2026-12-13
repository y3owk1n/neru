//go:build windows

package windows

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"
)

// Virtual key parsing and key name normalization.
const (
	modAlt     = 0x0001
	modControl = 0x0002
	modShift   = 0x0004
	modWin     = 0x0008

	vkBack     = 0x08
	vkTab      = 0x09
	vkReturn   = 0x0D
	vkEscape   = 0x1B
	vkSpace    = 0x20
	vkPrior    = 0x21
	vkNext     = 0x22
	vkEnd      = 0x23
	vkHome     = 0x24
	vkLeft     = 0x25
	vkUp       = 0x26
	vkRight    = 0x27
	vkDown     = 0x28
	vkInsert   = 0x2D
	vkDelete   = 0x2E
	vkLShift   = 0xA0
	vkRShift   = 0xA1
	vkLControl = 0xA2
	vkRControl = 0xA3
	vkLMenu    = 0xA4
	vkRMenu    = 0xA5
	vkLWin     = 0x5B
	vkRWin     = 0x5C
	vkControl  = 0x11

	// VK_OEM_* punctuation codes. On US, VK_OEM_1 to VK_OEM_3 type `;=,-./`
	// and the grave accent, VK_OEM_4 to VK_OEM_8 type `[\]'`. VK_OEM_102 is
	// the ISO key beside left Shift.
	vkOEM1   = 0xBA
	vkOEM3   = 0xC0
	vkOEM4   = 0xDB
	vkOEM8   = 0xDF
	vkOEM102 = 0xE2
	vkMenu   = 0x12
	vkShift  = 0x10

	// Function keys are the contiguous range VK_F1 (0x70) to VK_F24 (0x87).
	vkF1              = 0x70
	vkF24             = 0x87
	functionKeyCount  = vkF24 - vkF1 + 1
	functionKeyPrefix = "f"

	// vkCapital is VK_CAPITAL, CapsLock. Its low key state bit is the toggle.
	vkCapital = 0x14

	// mapvkVkToChar is MAPVK_VK_TO_CHAR, virtual key to unshifted character.
	// The high bit of the result flags a dead key.
	mapvkVkToChar = 2

	// loWordMask isolates the low 16 bits, and byteMask the low 8 bits.
	loWordMask = 0xFFFF
	byteMask   = 0xFF

	// Neru modifier names.
	modNameCtrl  = "ctrl"
	modNameAlt   = "alt"
	modNameShift = "shift"
	modNameCmd   = "cmd"
)

var (
	procGetAsyncKeyState = user32.NewProc("GetAsyncKeyState")
	procGetKeyState      = user32.NewProc("GetKeyState")
	procMapVirtualKeyW   = user32.NewProc("MapVirtualKeyW")
	procVkKeyScanW       = user32.NewProc("VkKeyScanW")
)

var (
	errEmptyHotkeyString    = errors.New("empty hotkey string")
	errEmptyHotkeyKey       = errors.New("empty hotkey key")
	errUnsupportedHotkeyKey = errors.New("unsupported hotkey key")
	errUnsupportedModifier  = errors.New("unsupported hotkey modifier")
)

// ParseHotkeyString parses a Neru hotkey string into RegisterHotKey modifiers and VK.
func ParseHotkeyString(keyString string) (uint32, uint32, error) {
	parts := strings.Split(keyString, "+")
	if len(parts) == 0 {
		return 0, 0, errEmptyHotkeyString
	}

	base := strings.TrimSpace(parts[len(parts)-1])
	if base == "" {
		return 0, 0, errEmptyHotkeyKey
	}

	virtualKey, ok := nameToVirtualKey(base)
	if !ok {
		return 0, 0, fmt.Errorf("%w: %s", errUnsupportedHotkeyKey, base)
	}

	var mods uint32
	for _, part := range parts[:len(parts)-1] {
		switch strings.ToLower(strings.TrimSpace(part)) {
		case modNameCtrl, "control":
			mods |= modControl
		case modNameAlt, "option":
			mods |= modAlt
		case modNameShift:
			mods |= modShift
		case modNameCmd, "command", "win", "super", "meta":
			mods |= modWin
		default:
			return 0, 0, fmt.Errorf("%w: %s", errUnsupportedModifier, part)
		}
	}

	return mods, virtualKey, nil
}

// KeyNameFromVirtualKey maps a virtual-key code to Neru key strings.
func KeyNameFromVirtualKey(virtualKey uint32) string {
	switch virtualKey {
	case vkBack:
		return "Delete"
	case vkTab:
		return "Tab"
	case vkReturn:
		return "Return"
	case vkEscape:
		return "Escape"
	case vkSpace:
		return "Space"
	case vkLeft:
		return "Left"
	case vkRight:
		return "Right"
	case vkUp:
		return "Up"
	case vkDown:
		return "Down"
	// MapVirtualKey gives navigation keys no character. Names match Linux.
	case vkPrior:
		return "PageUp"
	case vkNext:
		return "PageDown"
	case vkHome:
		return "Home"
	case vkEnd:
		return "End"
	case vkInsert:
		return "Insert"
	case vkDelete:
		return "Delete"
	case vkLShift, vkRShift:
		return modNameShift
	case vkLControl, vkRControl:
		return modNameCtrl
	case vkLMenu, vkRMenu:
		return modNameAlt
	case vkLWin, vkRWin:
		return modNameCmd
	default:
		if virtualKey >= 0x30 && virtualKey <= 0x39 {
			return string(rune(virtualKey))
		}

		if virtualKey >= 0x41 && virtualKey <= 0x5A {
			return strings.ToLower(string(rune(virtualKey)))
		}

		if name := functionKeyName(virtualKey); name != "" {
			return name
		}
		// Punctuation VK codes vary by layout. Translate through the
		// reference layout (layout.go) so "`" matches on US, UK, and while a
		// non Latin layout like Russian is active.
		if name := charNameFromVirtualKey(virtualKey); name != "" {
			return name
		}
	}

	return ""
}

// functionKeyName returns "F1" to "F24" for a function key code, else "".
func functionKeyName(vk uint32) string {
	if vk < vkF1 || vk > vkF24 {
		return ""
	}

	return "F" + strconv.Itoa(int(vk-vkF1)+1)
}

// functionKeyVirtualKey resolves "f1" to "f24" to a virtual key code. False
// for any other name.
func functionKeyVirtualKey(name string) (uint32, bool) {
	digits, ok := strings.CutPrefix(name, functionKeyPrefix)
	if !ok || digits == "" {
		return 0, false
	}

	index, err := strconv.Atoi(digits)
	if err != nil || index < 1 || index > functionKeyCount {
		return 0, false
	}

	return uint32(vkF1 + index - 1), true
}

// charNameFromVirtualKey returns the unshifted character for vk in the
// reference layout, lowercased, or "" for none. Non-ASCII characters count,
// such as é and ő on Hungarian, and so does a dead key's accent (´ on German),
// as on macOS. A key with no name goes to the app.
func charNameFromVirtualKey(vk uint32) string {
	ret, _, _ := procMapVirtualKeyExW.Call(uintptr(vk), mapvkVkToChar, referenceLayout())
	if ret == 0 && isOEMVirtualKey(vk) && forgetFallbackLayout() {
		ret, _, _ = procMapVirtualKeyExW.Call(uintptr(vk), mapvkVkToChar, referenceLayout())
	}

	if ret == 0 {
		return ""
	}

	keyChar := rune(ret & loWordMask)
	if !unicode.IsGraphic(keyChar) {
		return ""
	}

	if unicode.IsLetter(keyChar) {
		return strings.ToLower(string(keyChar))
	}

	return string(keyChar)
}

// isOEMVirtualKey reports whether vk is a VK_OEM_* punctuation code. Every
// Latin layout maps these, so no character for one means the reference layout
// is gone.
func isOEMVirtualKey(vk uint32) bool {
	return (vk >= vkOEM1 && vk <= vkOEM3) || (vk >= vkOEM4 && vk <= vkOEM8) || vk == vkOEM102
}

// virtualKeyFromChar resolves a character to its virtual key in the reference
// layout, ignoring shift state. False when the layout can't type it.
func virtualKeyFromChar(r rune) (uint32, bool) {
	ret, _, _ := procVkKeyScanExW.Call(uintptr(r), referenceLayout())
	if int16(ret) == -1 && forgetFallbackLayout() {
		ret, _, _ = procVkKeyScanExW.Call(uintptr(r), referenceLayout())
	}

	scan := int16(ret)
	if scan == -1 {
		return 0, false
	}

	vk := uint32(scan) & byteMask
	if vk == 0 {
		return 0, false
	}

	return vk, true
}

// KeyComboFromVirtualKey maps a virtual key code to a Neru combo string such as
// shift+l. A modifier key returns its name alone.
func KeyComboFromVirtualKey(virtualKey uint32) string {
	base := KeyNameFromVirtualKey(virtualKey)
	if base == "" {
		return ""
	}

	if ModifierNameFromVirtualKey(virtualKey) != "" {
		return base
	}

	return KeyComboFromBaseAndModifiers(base, pressedModifierNames())
}

// KeyComboFromBaseAndModifiers builds a Neru key combo from a base key and modifiers.
func KeyComboFromBaseAndModifiers(base string, modifiers []string) string {
	if base == "" {
		return ""
	}

	if len(modifiers) == 0 {
		return base
	}

	parts := append(append([]string(nil), modifiers...), base)

	return strings.Join(parts, "+")
}

func pressedModifierNames() []string {
	var mods []string

	if isVirtualKeyDown(vkControl) {
		mods = append(mods, modNameCtrl)
	}

	if isVirtualKeyDown(vkMenu) {
		mods = append(mods, modNameAlt)
	}

	if isVirtualKeyDown(vkShift) {
		mods = append(mods, modNameShift)
	}

	if isVirtualKeyDown(vkLWin) || isVirtualKeyDown(vkRWin) {
		mods = append(mods, modNameCmd)
	}

	return mods
}

// TypedText returns the character virtualKey types on the reference layout
// with the held Shift and CapsLock, as the Linux taps report it. "" for a
// chord with Ctrl, Alt or Win.
func TypedText(virtualKey uint32) string {
	if isVirtualKeyDown(vkControl) || isVirtualKeyDown(vkMenu) ||
		isVirtualKeyDown(vkLWin) || isVirtualKeyDown(vkRWin) {
		return ""
	}

	capsLock, _, _ := procGetKeyState.Call(vkCapital)

	return typedTextOn(referenceLayout(), virtualKey, isVirtualKeyDown(vkShift), capsLock&1 != 0)
}

// typedTextOn returns the character virtualKey types on layout. "" for a dead
// key, space or a control character. The system's dead key state is left
// alone.
func typedTextOn(layout uintptr, virtualKey uint32, shift, capsLock bool) string {
	var (
		state [256]byte
		buf   [4]uint16
	)

	if shift {
		state[vkShift] = 0x80
	}

	if capsLock {
		state[vkCapital] = 1
	}

	scan, _, _ := procMapVirtualKeyExW.Call(uintptr(virtualKey), mapvkVkToVsc, layout)

	written, _, _ := procToUnicodeEx.Call(
		uintptr(virtualKey),
		scan,
		uintptr(unsafe.Pointer(&state[0])),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		toUnicodeNoStateChange,
		layout,
	)
	if int32(written) != 1 || buf[0] <= 0x20 || buf[0] == 0x7F {
		return ""
	}

	return string(utf16.Decode(buf[:1]))
}

func isVirtualKeyDown(vk uint32) bool {
	ret, _, _ := procGetAsyncKeyState.Call(uintptr(vk))

	return ret&0x8000 != 0
}

// ModifierNameFromVirtualKey returns modifier names for dedicated modifier VK codes.
func ModifierNameFromVirtualKey(virtualKey uint32) string {
	name := KeyNameFromVirtualKey(virtualKey)
	switch name {
	case modNameShift, modNameCtrl, modNameAlt, modNameCmd:
		return name
	default:
		return ""
	}
}

func nameToVirtualKey(name string) (uint32, bool) {
	lowered := strings.ToLower(strings.TrimSpace(name))

	switch lowered {
	case "return", "enter":
		return vkReturn, true
	case "space":
		return vkSpace, true
	case "tab":
		return vkTab, true
	case "escape", "esc":
		return vkEscape, true
	case "backspace", "delete":
		return vkBack, true
	case "left":
		return vkLeft, true
	case "right":
		return vkRight, true
	case "up":
		return vkUp, true
	case "down":
		return vkDown, true
	case "pageup":
		return vkPrior, true
	case "pagedown":
		return vkNext, true
	case "home":
		return vkHome, true
	case "end":
		return vkEnd, true
	case "insert":
		return vkInsert, true
	default:
		if vk, ok := functionKeyVirtualKey(lowered); ok {
			return vk, true
		}

		keyRune, size := utf8.DecodeRuneInString(name)
		if size == len(name) && keyRune != utf8.RuneError {
			if keyRune < utf8.RuneSelf && unicode.IsLetter(keyRune) {
				return uint32(unicode.ToUpper(keyRune)), true
			}

			if keyRune >= '0' && keyRune <= '9' {
				return uint32(keyRune), true
			}

			// The key the hook names after it first. VkKeyScan may pick an
			// AltGr chord (AltGr+J for í on Hungarian).
			if vk, ok := oemVirtualKeyNamed(name); ok || keyRune >= utf8.RuneSelf {
				return vk, ok
			}

			if vk, ok := virtualKeyFromChar(keyRune); ok {
				return vk, true
			}
		}
	}

	return 0, false
}

// oemVirtualKeyNamed returns the VK_OEM key whose charNameFromVirtualKey name
// is name.
func oemVirtualKeyNamed(name string) (uint32, bool) {
	for vk := uint32(vkOEM1); vk <= vkOEM102; vk++ {
		if isOEMVirtualKey(vk) && charNameFromVirtualKey(vk) == name {
			return vk, true
		}
	}

	return 0, false
}
