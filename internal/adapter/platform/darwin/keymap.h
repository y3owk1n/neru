//
//  keymap.h
//  Neru
//
//  Copyright © 2025 Neru. All rights reserved.
//

#ifndef KEYMAP_H
#define KEYMAP_H

#import <Carbon/Carbon.h>
#import <Foundation/Foundation.h>

#pragma mark - Key Code Constants

typedef NS_ENUM(uint16_t, KeyCode) {
	// Special keys
	kKeyCodeSpace = 49,
	kKeyCodeReturn = 36,
	kKeyCodeEscape = 53,
	kKeyCodeTab = 48,
	kKeyCodeDelete = 51,
	kKeyCodeForwardDelete = 117,

	// Navigation keys
	kKeyCodeLeft = 123,
	kKeyCodeRight = 124,
	kKeyCodeDown = 125,
	kKeyCodeUp = 126,
	kKeyCodePageUp = 116,
	kKeyCodePageDown = 121,
	kKeyCodeHome = 115,
	kKeyCodeEnd = 119,

	// Letters
	kKeyCodeA = 0,
	kKeyCodeB = 11,
	kKeyCodeC = 8,
	kKeyCodeD = 2,
	kKeyCodeE = 14,
	kKeyCodeF = 3,
	kKeyCodeG = 5,
	kKeyCodeH = 4,
	kKeyCodeI = 34,
	kKeyCodeJ = 38,
	kKeyCodeK = 40,
	kKeyCodeL = 37,
	kKeyCodeM = 46,
	kKeyCodeN = 45,
	kKeyCodeO = 31,
	kKeyCodeP = 35,
	kKeyCodeQ = 12,
	kKeyCodeR = 15,
	kKeyCodeS = 1,
	kKeyCodeT = 17,
	kKeyCodeU = 32,
	kKeyCodeV = 9,
	kKeyCodeW = 13,
	kKeyCodeX = 7,
	kKeyCodeY = 16,
	kKeyCodeZ = 6,

	// Numbers
	kKeyCode0 = 29,
	kKeyCode1 = 18,
	kKeyCode2 = 19,
	kKeyCode3 = 20,
	kKeyCode4 = 21,
	kKeyCode5 = 23,
	kKeyCode6 = 22,
	kKeyCode7 = 26,
	kKeyCode8 = 28,
	kKeyCode9 = 25,

	// Symbols
	kKeyCodeEqual = 24,
	kKeyCodeMinus = 27,
	kKeyCodeRightBracket = 30,
	kKeyCodeLeftBracket = 33,
	kKeyCodeQuote = 39,
	kKeyCodeSemicolon = 41,
	kKeyCodeBackslash = 42,
	kKeyCodeComma = 43,
	kKeyCodeSlash = 44,
	kKeyCodePeriod = 47,
	kKeyCodeBacktick = 50,

	// Function keys
	kKeyCodeF1 = 122,
	kKeyCodeF2 = 120,
	kKeyCodeF3 = 99,
	kKeyCodeF4 = 118,
	kKeyCodeF5 = 96,
	kKeyCodeF6 = 97,
	kKeyCodeF7 = 98,
	kKeyCodeF8 = 100,
	kKeyCodeF9 = 101,
	kKeyCodeF10 = 109,
	kKeyCodeF11 = 103,
	kKeyCodeF12 = 111,
	kKeyCodeF13 = 105,
	kKeyCodeF14 = 107,
	kKeyCodeF15 = 113,
	kKeyCodeF16 = 106,
	kKeyCodeF17 = 64,
	kKeyCodeF18 = 79,
	kKeyCodeF19 = 80,
	kKeyCodeF20 = 90,

	// Numpad
	kKeyCodeNumpadDot = 65,
	kKeyCodeNumpadMultiply = 67,
	kKeyCodeNumpadPlus = 69,
	kKeyCodeNumpadClear = 71,
	kKeyCodeNumpadDivide = 75,
	kKeyCodeNumpadEnter = 76,
	kKeyCodeNumpadMinus = 78,
	kKeyCodeNumpadEquals = 81,
	kKeyCodeNumpad0 = 82,
	kKeyCodeNumpad1 = 83,
	kKeyCodeNumpad2 = 84,
	kKeyCodeNumpad3 = 85,
	kKeyCodeNumpad4 = 86,
	kKeyCodeNumpad5 = 87,
	kKeyCodeNumpad6 = 88,
	kKeyCodeNumpad7 = 89,
	kKeyCodeNumpad8 = 91,
	kKeyCodeNumpad9 = 92,
};

/// Highest printable keycode (kKeyCodeBacktick, 50). Loops in keymap_darwin.m
/// use it. A new printable key above 50 means updating this and the KeyCode
/// enum.
#define kKeyCodeMaxPrintable kKeyCodeBacktick

#pragma mark - Key Mapping Functions

/// Returns the shared key name to keycode mapping dictionary
/// Layout-aware for letter and symbol keys, static for special keys.
/// Keys: "Space", "Return", "A", "1", "F1", etc.
/// Values: NSNumber containing CGKeyCode
NSDictionary<NSString *, NSNumber *> *NeruKeyNameToCodeMap(void);

/// Returns the shared keycode to name mapping dictionary
/// Layout-aware for letter and symbol keys, static for special keys.
/// Keys: NSNumber containing CGKeyCode
/// Values: "Space", "Return", "A", "1", "F1", etc.
NSDictionary<NSNumber *, NSString *> *NeruKeyCodeToNameMap(void);

/// Map key name to keycode (case-insensitive)
/// Layout-aware: "S" returns the keycode that produces "S" on the current layout
/// @param keyName Key name like "Space", "Return", "A", "1"
/// @return Keycode or 0xFFFF if not found
CGKeyCode NeruKeyNameToCode(NSString *keyName);

/// Map keycode to key name using the current keyboard layout
/// @param keyCode Key code
/// @return Key name or nil if not found
NSString *NeruKeyCodeToName(CGKeyCode keyCode);

/// Map keycode to character with shift/capslock handling
/// Uses UCKeyTranslate to respect Colemak, Dvorak, etc. while bypassing IME.
/// Falls back to US QWERTY if layout translation fails.
/// Numpad keys with a named key equivalent return that name ("Return" for
/// numpad Enter, "Clear" for numpad Clear).
/// @param keyCode Key code
/// @param flags Event flags (for shift/capslock detection)
/// @return Character string or named key, nil if not found
NSString *NeruKeyCodeToCharacter(CGKeyCode keyCode, CGEventFlags flags);

/// C-string copy of NeruKeyCodeToCharacter for the CGO boundary.
/// @return Malloc'd UTF-8 string the caller must free(), or NULL if not found
char *NeruCopyKeyCodeToCharacter(CGKeyCode keyCode, CGEventFlags flags);

/// C-string copy of NeruKeyCodeToName for the CGO boundary.
/// @return Malloc'd UTF-8 string the caller must free(), or NULL if not found
char *NeruCopyKeyCodeToName(CGKeyCode keyCode);

/// Rebuild layout aware key maps after a layout change. Runs on
/// kTISNotifySelectedKeyboardInputSourceChanged, safe to call by hand. Off the
/// main thread it dispatches async to the main queue.
void NeruRefreshKeyboardLayoutMaps(void);

/// Set the reference keyboard layout used for key translation.
/// Pass NULL or empty string to use automatic fallback resolution:
/// 1) com.apple.keylayout.ABC
/// 2) com.apple.keylayout.US
/// 3) first layout advertising English language support
/// 4) current keyboard layout (last-resort)
/// Returns 0 when an explicit ID can't be resolved, else 1.
/// Off the main thread it applies on the main queue. If that queue doesn't
/// answer within 500ms it returns 1 and the layout applies later, logging a
/// warning if it's missing.
int NeruSetReferenceKeyboardLayout(const char *inputSourceID);

/// Read keyboard layouts through TIS on the main thread. layoutIDsOut gets the
/// enabled layout IDs, one per line, and referenceIDOut the ID keys are named
/// in. Either is NULL when unknown. Caller frees both. resolvedOut is 0 when
/// kb_layout_to_use is set to a layout that can't be found, else 1.
/// If the main queue doesn't answer within 500ms both IDs stay NULL and
/// resolvedOut is the last recorded value, or 1 while a
/// NeruSetReferenceKeyboardLayout apply for another layout is still queued.
void NeruCopyKeyboardLayouts(char **layoutIDsOut, char **referenceIDOut, int *resolvedOut);

/// Callback type invoked after keyboard layout maps are rebuilt.
typedef void (*KeymapLayoutChangeCallback)(void);

/// Register a callback to be invoked after keyboard layout maps are rebuilt.
/// Only one callback is supported, and subsequent calls replace the previous one.
/// Pass NULL to unregister.
void NeruSetKeymapLayoutChangeCallback(KeymapLayoutChangeCallback callback);

/// Register a second callback to be invoked after keyboard layout maps are rebuilt.
/// This is intended for Go-level notifications (e.g., re-registering hotkeys).
/// Only one callback is supported, and subsequent calls replace the previous one.
/// Pass NULL to unregister.
void NeruSetKeymapLayoutChangeCallback2(KeymapLayoutChangeCallback callback);

#endif  // KEYMAP_H
