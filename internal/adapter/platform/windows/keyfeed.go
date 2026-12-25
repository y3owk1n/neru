//go:build windows

package windows

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

// Key feed: typing keys into the focused app through SendInput.
const (
	// mapvkVkToVsc is MAPVK_VK_TO_VSC, virtual key to scan code. Apps that read
	// scan codes (games, some terminals) need it.
	mapvkVkToVsc = 0

	// Modifier bits in VkKeyScan's high byte.
	vkKeyScanShift   = 0x01
	vkKeyScanControl = 0x02
	vkKeyScanAlt     = 0x04
	// vkKeyScanStateShift moves the high byte to the low one.
	vkKeyScanStateShift = 8
)

// extendedVirtualKeys have the 0xE0 scan code prefix. Without
// KEYEVENTF_EXTENDEDKEY Home arrives as numpad 7.
var extendedVirtualKeys = map[uint16]bool{
	vkPrior: true, vkNext: true, vkEnd: true, vkHome: true,
	vkLeft: true, vkUp: true, vkRight: true, vkDown: true,
	vkInsert: true, vkDelete: true,
	vkLWin: true, vkRWin: true, vkRControl: true, vkRMenu: true,
}

// FeedKey presses and releases one key or chord in the focused application.
//
// key is in keyvocab.CanonicalHotkeyForPlatform form ("a", "Return",
// "Ctrl+Shift+Space"). The keyboard holds exactly the chord's modifiers while
// the key taps, so a modifier the user holds neither leaks into the key nor
// comes up after it. Shift is added when the layout needs it ("!", "?").
func FeedKey(key string) error {
	modifiers, virtualKey, err := parseFeedKey(key)
	if err != nil {
		return err
	}

	hold, err := holdModifiers(modifiers)
	if err != nil {
		return wrapSendInput(err)
	}

	err = tapKey(virtualKey)

	hold.release()

	return wrapSendInput(err)
}

// tapKey presses and releases one key with its layout scan code.
func tapKey(virtualKey uint16) error {
	scan, _, _ := procMapVirtualKeyW.Call(uintptr(virtualKey), mapvkVkToVsc)

	var flags uint32
	if extendedVirtualKeys[virtualKey] {
		flags = keyeventfExtendedKey
	}

	err := sendKeyEvent(virtualKey, uint16(scan), flags)
	if err != nil {
		return err
	}

	return sendKeyEvent(virtualKey, uint16(scan), flags|keyeventfKeyUp)
}

func wrapSendInput(err error) error {
	if err == nil {
		return nil
	}

	return derrors.Wrap(err, derrors.CodeActionFailed, "failed to post key event")
}

// parseFeedKey splits a canonical key into modifiers to hold and the virtual
// key to tap, with the modifiers the layout implies added.
func parseFeedKey(key string) (action.Modifiers, uint16, error) {
	parts := strings.Split(key, "+")

	base := strings.TrimSpace(parts[len(parts)-1])
	if base == "" {
		return 0, 0, derrors.New(derrors.CodeInvalidInput, "key is required")
	}

	var modifiers action.Modifiers

	for _, part := range parts[:len(parts)-1] {
		modifier, err := feedModifier(part)
		if err != nil {
			return 0, 0, derrors.Wrapf(err, derrors.CodeInvalidInput, "key %q", key)
		}

		modifiers |= modifier
	}

	virtualKey, implied, ok := feedVirtualKey(base)
	if !ok {
		return 0, 0, derrors.Newf(derrors.CodeInvalidInput, "unsupported key %q", base)
	}

	return modifiers | implied, virtualKey, nil
}

// feedModifier maps a modifier token to its modifier.
func feedModifier(token string) (action.Modifiers, error) {
	switch strings.ToLower(strings.TrimSpace(token)) {
	case modNameCtrl, "control":
		return action.ModCtrl, nil
	case modNameAlt, "option":
		return action.ModAlt, nil
	case modNameShift:
		return action.ModShift, nil
	case modNameCmd, "command", "win", "super", "meta":
		return action.ModCmd, nil
	default:
		return 0, fmt.Errorf("%w: %s", errUnsupportedModifier, token)
	}
}

// feedVirtualKey resolves a key name to its virtual key and the modifiers the
// layout needs. Named keys and letters need none. Other single characters ask
// VkKeyScan, which knows "1" is Shift+& on French and "!" is Shift+1 on US.
// Each first tries the key the hook names after it, such as ¡ on Spanish or the
// dead ^ on German (ASCII only while the reference layout is active).
// VkKeyScan reads the daemon thread's layout, which can differ from the user's.
func feedVirtualKey(name string) (uint16, action.Modifiers, bool) {
	keyRune, size := utf8.DecodeRuneInString(name)
	if size == len(name) && !unicode.IsLetter(keyRune) {
		if keyRune >= utf8.RuneSelf || referenceLayout() == activeLayout() {
			if virtualKey, ok := oemVirtualKeyNamed(name); ok {
				return uint16(virtualKey), 0, true
			}
		}

		return virtualKeyWithLayoutModifiers(keyRune)
	}

	virtualKey, ok := nameToVirtualKey(name)
	if !ok {
		return 0, 0, false
	}

	return uint16(virtualKey), 0, true
}

func virtualKeyWithLayoutModifiers(keyRune rune) (uint16, action.Modifiers, bool) {
	ret, _, _ := procVkKeyScanW.Call(uintptr(keyRune))

	scan := int16(ret)
	if scan == -1 {
		return 0, 0, false
	}

	virtualKey := uint16(scan) & byteMask
	if virtualKey == 0 {
		return 0, 0, false
	}

	state := (uint16(scan) >> vkKeyScanStateShift) & byteMask

	var modifiers action.Modifiers

	if state&vkKeyScanShift != 0 {
		modifiers |= action.ModShift
	}

	if state&vkKeyScanControl != 0 {
		modifiers |= action.ModCtrl
	}

	if state&vkKeyScanAlt != 0 {
		modifiers |= action.ModAlt
	}

	return virtualKey, modifiers, true
}
