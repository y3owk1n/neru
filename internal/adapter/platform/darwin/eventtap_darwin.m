//
//  eventtap.m
//  Neru
//
//  Copyright © 2025 Neru. All rights reserved.
//

#import "eventtap.h"
#import "keymap.h"
#import "keytiming.h"
#import "nativelog.h"

#import <CoreGraphics/CoreGraphics.h>
#import <os/lock.h>
#import <stdatomic.h>

#pragma mark - Type Definitions

typedef struct {
	CFMachPortRef eventTap;                            ///< Event tap reference
	CFRunLoopSourceRef runLoopSource;                  ///< Run loop source
	EventTapCallback callback;                         ///< Callback function
	EventTapPassthroughCallback passthroughCallback;   ///< Called when a modifier shortcut passes through
	void *userData;                                    ///< User data pointer
	NSDictionary *__strong hotkeyLookup;               ///< Immutable hotkey lookup table: @(lookupKey) -> @YES
	NSArray<NSString *> *__strong hotkeyStrings;       ///< Raw hotkey strings for rebuild on layout change
	uint64_t hotkeyGeneration;                         ///< Generation counter for TOCTOU protection
	os_unfair_lock hotkeyLock;                         ///< Lightweight lock for hotkey lookup/strings/generation
	NSDictionary *__strong interceptedModifierLookup;  ///< Modifier shortcuts Neru still consumes
	NSArray<NSString *> *__strong interceptedModifierStrings;  ///< Raw modifier shortcut strings
	uint64_t interceptedModifierGeneration;                    ///< Generation counter for layout rebuild
	os_unfair_lock interceptedModifierLock;          ///< Lock for intercepted modifier lookup/strings/generation
	NSDictionary *__strong modifierBlacklistLookup;  ///< Blacklisted modifier shortcuts
	NSArray<NSString *> *__strong modifierBlacklistStrings;  ///< Raw blacklist strings
	uint64_t modifierBlacklistGeneration;                    ///< Generation counter for layout rebuild
	BOOL passthroughUnboundedModifiers;                      ///< Whether unbound modifier shortcuts reach macOS
	os_unfair_lock modifierPassthroughLock;                  ///< Lock for modifier passthrough config
	CGEventFlags previousFlags;                              ///< Previous modifier flags for toggle detection
	CGEventFlags modifierChordFlags;  ///< Modifiers used in a key chord and not eligible for sticky on release
	CGEventFlags
	    nonChordModifierFlags;  ///< Bitmask of non-chord modifiers (Shift/Alt) pressed while chord modifiers were held
	BOOL stickyModifierDetectionArmed;  ///< Whether sticky modifier callbacks are armed for this mode session
	BOOL stickyModifierToggleEnabled;   ///< Whether to emit __modifier_ events
	os_unfair_lock stickyModifierLock;  ///< Lock for sticky modifier toggle config
	dispatch_block_t __strong pendingAddSourceBlock;  ///< Pending add source block
	BOOL wantEnabled;                                 ///< Whether Neru last enabled the tap. Main thread only
} EventTapContext;

/// The single event tap context, for layout change rebuilds
static EventTapContext *gEventTapContext = nil;

static const CGEventFlags kStickyModifierMask =
    kCGEventFlagMaskCommand | kCGEventFlagMaskShift | kCGEventFlagMaskAlternate | kCGEventFlagMaskControl;

static inline NSUInteger hotkeyLookupKey(CGKeyCode keyCode, CGEventFlags flags) {
	uint8_t modifiers = 0;
	if (flags & kCGEventFlagMaskCommand)
		modifiers |= 1 << 0;
	if (flags & kCGEventFlagMaskShift)
		modifiers |= 1 << 1;
	if (flags & kCGEventFlagMaskAlternate)
		modifiers |= 1 << 2;
	if (flags & kCGEventFlagMaskControl)
		modifiers |= 1 << 3;
	return (keyCode << 4) | modifiers;
}

#pragma mark - Helper Functions

// Forward declarations for use in buildKeyLookupFromStrings
static BOOL parseHotkeyParts(NSString *hotkeyString, NSString *__strong *outMainKey, uint8_t *outModifiers);
static CGKeyCode sharedNameKeyCodeForName(NSString *name);

/// Build a lookup mapping each valid key's packed (keyCode, modifiers) to @YES.
/// With sharedNamesToo, a binding is also stored under the other key with the
/// same chord name, such as numpad 0 for Ctrl+0 or forward delete for
/// Ctrl+Delete. Registered hotkeys pass NO, because RegisterEventHotKey fires
/// on the main key only.
static NSDictionary *buildKeyLookupFromStrings(NSArray<NSString *> *strings, BOOL sharedNamesToo) {
	NSMutableDictionary *lookup = [[NSMutableDictionary alloc] initWithCapacity:strings.count];

	for (NSString *hotkeyString in strings) {
		NSString *mainKey;
		uint8_t modifiers;
		if (!parseHotkeyParts(hotkeyString, &mainKey, &modifiers)) {
			continue;
		}

		CGEventFlags flags = (modifiers & (1 << 0) ? kCGEventFlagMaskCommand : 0) |
		                     (modifiers & (1 << 1) ? kCGEventFlagMaskShift : 0) |
		                     (modifiers & (1 << 2) ? kCGEventFlagMaskAlternate : 0) |
		                     (modifiers & (1 << 3) ? kCGEventFlagMaskControl : 0);

		CGKeyCode keyCode = NeruKeyNameToCode(mainKey);
		if (keyCode != 0xFFFF) {
			lookup[@(hotkeyLookupKey(keyCode, flags))] = @YES;
		}

		CGKeyCode sharedCode = sharedNamesToo ? sharedNameKeyCodeForName(mainKey) : 0xFFFF;
		if (sharedCode != 0xFFFF) {
			lookup[@(hotkeyLookupKey(sharedCode, flags))] = @YES;
		}
	}

	return [lookup copy];  // return truly immutable NSDictionary
}

/// Rebuild the layout dependent lookups after a keyboard layout change.
/// Main thread only (same as handleKeyboardLayoutChanged).
static void rebuildEventTapLookups(void) {
	EventTapContext *context = gEventTapContext;
	if (!context)
		return;

	// Rebuild hotkey lookup
	NSArray<NSString *> *strings = nil;
	uint64_t snapshotGeneration = 0;
	os_unfair_lock_lock(&context->hotkeyLock);
	strings = context->hotkeyStrings;
	snapshotGeneration = context->hotkeyGeneration;
	os_unfair_lock_unlock(&context->hotkeyLock);

	if (strings && strings.count > 0) {
		// Build the new lookup outside the lock (expensive work)
		NSDictionary *newLookup = buildKeyLookupFromStrings(strings, NO);

		// Swap only if the generation is unchanged (no setEventTapHotkeys in
		// between). ARC releases the old pointer outside the lock.
		NSDictionary *oldLookup = nil;
		os_unfair_lock_lock(&context->hotkeyLock);
		if (context->hotkeyGeneration == snapshotGeneration) {
			oldLookup = context->hotkeyLookup;
			context->hotkeyLookup = newLookup;
		}
		os_unfair_lock_unlock(&context->hotkeyLock);
		oldLookup = nil;  // ARC releases old dictionary here, outside the lock
	}

	// Rebuild intercepted modifier lookup
	NSArray<NSString *> *modifierStrings = nil;
	uint64_t modifierGeneration = 0;
	os_unfair_lock_lock(&context->interceptedModifierLock);
	modifierStrings = context->interceptedModifierStrings;
	modifierGeneration = context->interceptedModifierGeneration;
	os_unfair_lock_unlock(&context->interceptedModifierLock);

	if (modifierStrings && modifierStrings.count > 0) {
		NSDictionary *newModifierLookup = buildKeyLookupFromStrings(modifierStrings, YES);

		NSDictionary *oldModifierLookup = nil;
		os_unfair_lock_lock(&context->interceptedModifierLock);
		if (context->interceptedModifierGeneration == modifierGeneration) {
			oldModifierLookup = context->interceptedModifierLookup;
			context->interceptedModifierLookup = newModifierLookup;
		}
		os_unfair_lock_unlock(&context->interceptedModifierLock);
		oldModifierLookup = nil;
	}

	// Rebuild modifier blacklist lookup
	NSArray<NSString *> *blacklistStrings = nil;
	uint64_t blacklistGeneration = 0;
	os_unfair_lock_lock(&context->modifierPassthroughLock);
	blacklistStrings = context->modifierBlacklistStrings;
	blacklistGeneration = context->modifierBlacklistGeneration;
	os_unfair_lock_unlock(&context->modifierPassthroughLock);

	if (!blacklistStrings || blacklistStrings.count == 0)
		return;

	NSDictionary *newBlacklistLookup = buildKeyLookupFromStrings(blacklistStrings, YES);

	NSDictionary *oldBlacklistLookup = nil;
	os_unfair_lock_lock(&context->modifierPassthroughLock);
	if (context->modifierBlacklistGeneration == blacklistGeneration) {
		oldBlacklistLookup = context->modifierBlacklistLookup;
		context->modifierBlacklistLookup = newBlacklistLookup;
	}
	os_unfair_lock_unlock(&context->modifierPassthroughLock);
	oldBlacklistLookup = nil;
}

// parseHotkeyParts splits a hotkey string into its main key and packed modifiers.
static BOOL parseHotkeyParts(NSString *hotkeyString, NSString *__strong *outMainKey, uint8_t *outModifiers) {
	if (!hotkeyString || [hotkeyString length] == 0) {
		return NO;
	}

	*outMainKey = nil;
	*outModifiers = 0;

	@autoreleasepool {
		NSArray *parts = [hotkeyString componentsSeparatedByString:@"+"];
		NSString *mainKey = nil;
		BOOL needsCmd = NO, needsShift = NO, needsAlt = NO, needsCtrl = NO;

		for (NSString *part in parts) {
			NSString *trimmed = [part stringByTrimmingCharactersInSet:[NSCharacterSet whitespaceCharacterSet]];

			// Left and right prefixed modifiers (RightCmd), common in Karabiner hyper mappings.
			if ([trimmed isEqualToString:@"Cmd"] || [trimmed isEqualToString:@"RightCmd"] ||
			    [trimmed isEqualToString:@"LeftCmd"]) {
				needsCmd = YES;
			} else if (
			    [trimmed isEqualToString:@"Shift"] || [trimmed isEqualToString:@"RightShift"] ||
			    [trimmed isEqualToString:@"LeftShift"]) {
				needsShift = YES;
			} else if (
			    [trimmed isEqualToString:@"Alt"] || [trimmed isEqualToString:@"Option"] ||
			    [trimmed isEqualToString:@"RightAlt"] || [trimmed isEqualToString:@"RightOption"] ||
			    [trimmed isEqualToString:@"LeftAlt"] || [trimmed isEqualToString:@"LeftOption"]) {
				needsAlt = YES;
			} else if (
			    [trimmed isEqualToString:@"Ctrl"] || [trimmed isEqualToString:@"RightCtrl"] ||
			    [trimmed isEqualToString:@"LeftCtrl"]) {
				needsCtrl = YES;
			} else {
				mainKey = trimmed;
			}
		}

		if (!mainKey)
			return NO;

		uint8_t modifiers = 0;
		if (needsCmd)
			modifiers |= 1 << 0;
		if (needsShift)
			modifiers |= 1 << 1;
		if (needsAlt)
			modifiers |= 1 << 2;
		if (needsCtrl)
			modifiers |= 1 << 3;

		*outMainKey = mainKey;
		*outModifiers = modifiers;
		return YES;
	}
}

static NSString *specialKeyName(CGKeyCode keyCode) {
	switch (keyCode) {
	case kKeyCodeSpace:
		return @"Space";
	case kKeyCodeReturn:
		return @"Return";
	case kKeyCodeEscape:
		return @"Escape";
	case kKeyCodeTab:
		return @"Tab";
	case kKeyCodeDelete:
	case kKeyCodeForwardDelete:
		return @"Delete";
	case kKeyCodeUp:
		return @"Up";
	case kKeyCodeDown:
		return @"Down";
	case kKeyCodeLeft:
		return @"Left";
	case kKeyCodeRight:
		return @"Right";
	case kKeyCodePageUp:
		return @"PageUp";
	case kKeyCodePageDown:
		return @"PageDown";
	case kKeyCodeHome:
		return @"Home";
	case kKeyCodeEnd:
		return @"End";
	case kKeyCodeF1:
		return @"F1";
	case kKeyCodeF2:
		return @"F2";
	case kKeyCodeF3:
		return @"F3";
	case kKeyCodeF4:
		return @"F4";
	case kKeyCodeF5:
		return @"F5";
	case kKeyCodeF6:
		return @"F6";
	case kKeyCodeF7:
		return @"F7";
	case kKeyCodeF8:
		return @"F8";
	case kKeyCodeF9:
		return @"F9";
	case kKeyCodeF10:
		return @"F10";
	case kKeyCodeF11:
		return @"F11";
	case kKeyCodeF12:
		return @"F12";
	case kKeyCodeF13:
		return @"F13";
	case kKeyCodeF14:
		return @"F14";
	case kKeyCodeF15:
		return @"F15";
	case kKeyCodeF16:
		return @"F16";
	case kKeyCodeF17:
		return @"F17";
	case kKeyCodeF18:
		return @"F18";
	case kKeyCodeF19:
		return @"F19";
	case kKeyCodeF20:
		return @"F20";
	default:
		return nil;
	}
}

// isNumpadCharKey reports whether keyCode is a numpad digit, operator or dot.
static BOOL isNumpadCharKey(CGKeyCode keyCode) {
	switch (keyCode) {
	case kKeyCodeNumpadDot:
	case kKeyCodeNumpadMultiply:
	case kKeyCodeNumpadPlus:
	case kKeyCodeNumpadDivide:
	case kKeyCodeNumpadMinus:
	case kKeyCodeNumpadEquals:
	case kKeyCodeNumpad0:
	case kKeyCodeNumpad1:
	case kKeyCodeNumpad2:
	case kKeyCodeNumpad3:
	case kKeyCodeNumpad4:
	case kKeyCodeNumpad5:
	case kKeyCodeNumpad6:
	case kKeyCodeNumpad7:
	case kKeyCodeNumpad8:
	case kKeyCodeNumpad9:
		return YES;
	default:
		return NO;
	}
}

// chordKeyName names the key of a Cmd, Alt or Ctrl chord. The numpad keys are
// in neither map, so they get the characters Linux and Windows name them by.
static NSString *chordKeyName(CGKeyCode keyCode) {
	NSString *name = NeruKeyCodeToName(keyCode);
	if (!name) {
		name = specialKeyName(keyCode);
	}
	if (name) {
		return name;
	}

	return isNumpadCharKey(keyCode) ? NeruKeyCodeToCharacter(keyCode, 0) : nil;
}

// sharedNameKeyCodeForName returns the other key whose chord name is name, such
// as numpad 0 for "0", numpad Enter for "Return" or forward delete for "Delete",
// or 0xFFFF.
static CGKeyCode sharedNameKeyCodeForName(NSString *name) {
	if ([chordKeyName(kKeyCodeForwardDelete) isEqualToString:name]) {
		return kKeyCodeForwardDelete;
	}

	for (CGKeyCode code = kKeyCodeNumpadDot; code <= kKeyCodeNumpad9; code++) {
		if ((isNumpadCharKey(code) || code == kKeyCodeNumpadEnter) && [chordKeyName(code) isEqualToString:name]) {
			return code;
		}
	}
	return 0xFFFF;
}

int NeruChordLookupHas(const char *binding, int keyCode, int sharedNamesToo) {
	if (!binding)
		return 0;

	@autoreleasepool {
		NSString *str = [NSString stringWithUTF8String:binding];
		NSDictionary *lookup = buildKeyLookupFromStrings(str ? @[ str ] : @[], sharedNamesToo);
		return [lookup[@(hotkeyLookupKey((CGKeyCode)keyCode, kCGEventFlagMaskControl))] boolValue];
	}
}

char *NeruCopyChordKeyName(int keyCode) {
	@autoreleasepool {
		NSString *name = chordKeyName((CGKeyCode)keyCode);
		return name ? strdup(name.UTF8String) : NULL;
	}
}

char *NeruCopySpecialKeyName(int keyCode) {
	@autoreleasepool {
		NSString *name = specialKeyName((CGKeyCode)keyCode);
		return name ? strdup(name.UTF8String) : NULL;
	}
}

#pragma mark - Event Tap Callback

// What the recheck and the disable notices found, read from any thread.
static atomic_int gTapReenableCount = 0;
static atomic_int gTapStuck = 0;
static atomic_int gAccessibilityReturns = 0;

// Set while the taps are off for missing Accessibility permission. Main
// thread only.
static BOOL gTapsOffForAccessibility = NO;

/// Counts and logs a tap re-enabled after macOS disabled it.
static void noteTapReenabled(NSString *message, NSString *reason) {
	atomic_fetch_add(&gTapReenableCount, 1);
	NeruLog(NeruLogLevelWarn, message, reason);
}

/// Logs that macOS disabled a tap and Neru turned it back on.
static void logTapReenabled(NSString *message, CGEventType type) {
	noteTapReenabled(message, type == kCGEventTapDisabledByTimeout ? @"reason=timeout" : @"reason=user_input");
}

/// Whether a tap macOS disabled may be re-enabled. Without Accessibility a tap
/// sees keys but can't answer them, so each waits for the timeout and the
/// keyboard freezes. Only asked on a disable, never per key.
static BOOL tapMayReenable(NSString *message) {
	if (AXIsProcessTrusted())
		return YES;

	if (!gTapsOffForAccessibility)
		NeruLog(NeruLogLevelWarn, message, @"reason=no_accessibility");

	return NO;
}

/// Event tap callback function
/// @param proxy Event tap proxy
/// @param type Event type
/// @param event Event reference
/// @param refcon Reference context
/// @return Event reference or NULL
CGEventRef eventTapCallback(CGEventTapProxy proxy, CGEventType type, CGEventRef event, void *refcon) {
	EventTapContext *context = (EventTapContext *)refcon;
	if (!context)
		return event;

	NeruKeyTimingNoteEvent(type, event);

	@autoreleasepool {
		// macOS disables the tap on a slow callback and on some user input.
		// Re-enable it. Check first, since these are pseudo events and reading
		// fields like kCGEventSourceUserData from them is fragile.
		if (type == kCGEventTapDisabledByTimeout || type == kCGEventTapDisabledByUserInput) {
			// The notice can arrive after Neru disabled the tap on purpose.
			// Re-enabling then would eat keys with no mode open.
			if (context->wantEnabled && tapMayReenable(@"Event tap left off")) {
				CGEventTapEnable(context->eventTap, true);
				logTapReenabled(@"Event tap re-enabled after macOS disabled it", type);
			}
			return event;
		}

		// Skip Neru's own synthetic events (sticky modifiers) to avoid loops.
		if (CGEventGetIntegerValueField(event, kCGEventSourceUserData) == 0x1337) {
			return event;
		}

		// Handle modifier key toggle detection for sticky modifiers.
		// Emits "__modifier_<name>_down" on key press and "__modifier_<name>_up"
		// on key release so Go can implement clean tap detection:
		// toggle only when keyup arrives without any intervening regular key.
		if (type == kCGEventFlagsChanged) {
			CGEventFlags flags = CGEventGetFlags(event);
			CGEventFlags stickyFlags = flags & kStickyModifierMask;

			// Read/write previousFlags under stickyModifierLock to avoid racing
			// with setEventTapStickyModifierToggle which also writes it.
			BOOL stickyEnabled = NO;
			BOOL detectionArmed = NO;
			CGEventFlags changed;
			os_unfair_lock_lock(&context->stickyModifierLock);
			stickyEnabled = context->stickyModifierToggleEnabled;
			changed = flags ^ context->previousFlags;
			context->previousFlags = flags;
			detectionArmed = context->stickyModifierDetectionArmed;
			// All modifiers released. Clear chord tracking state
			// unconditionally so a stale nonChordModifierFlags value from a
			// previous cycle doesn't leak into the next one.
			if (stickyFlags == 0) {
				// Don't clear modifierChordFlags here. The loop below still
				// needs it to suppress modifier UP events from the same event.
				// If multiple modifiers are released in the same or consecutive
				// events, clearing here causes the second modifier's UP to miss
				// the chord flag and leak through to Go. We defer clearing to
				// after the loop.
				if (!context->stickyModifierDetectionArmed) {
					context->stickyModifierDetectionArmed = YES;
				}
			}
			os_unfair_lock_unlock(&context->stickyModifierLock);

			if (!stickyEnabled) {
				return event;
			}

			// Ignore modifier changes from the launch chord until the keyboard
			// reaches a clean slate with no physical modifiers held. This makes
			// multi-modifier hotkey activation reliable even if the user keeps
			// holding Cmd/Shift for a while after the mode appears.
			if (!detectionArmed) {
				return event;
			}

			// Determine which modifier(s) changed and whether each was pressed or released.
			// Although macOS typically generates one kCGEventFlagsChanged per physical key,
			// multiple bits can change in a single event (e.g., programmatic event generation).
			// Iterate all four modifiers so no change is silently lost.
			static const struct {
				CGEventFlags mask;
				const char *downName;
				const char *upName;
			} modifiers[] = {
			    {kCGEventFlagMaskCommand, "__modifier_cmd_down", "__modifier_cmd_up"},
			    {kCGEventFlagMaskShift, "__modifier_shift_down", "__modifier_shift_up"},
			    {kCGEventFlagMaskAlternate, "__modifier_alt_down", "__modifier_alt_up"},
			    {kCGEventFlagMaskControl, "__modifier_ctrl_down", "__modifier_ctrl_up"},
			};

			BOOL handled = NO;
			for (size_t i = 0; i < sizeof(modifiers) / sizeof(modifiers[0]); i++) {
				if (changed & modifiers[i].mask) {
					BOOL suppressChordRelease = NO;
					BOOL isRelease = (flags & modifiers[i].mask) == 0;
					os_unfair_lock_lock(&context->stickyModifierLock);

					if (isRelease) {
						BOOL inChord = (context->modifierChordFlags & modifiers[i].mask) != 0;

						// Suppress modifier UP events when they were part of
						// a hotkey chord (set in modifierChordFlags by the
						// hotkey tap or kCGEventKeyDown handler). Don't
						// clear the bit so subsequent inter-cycle UPs are
						// also suppressed. If nonChordModifierPress is set
						// (Shift/Alt was pressed), let the UP through.
						if (inChord) {
							if (context->nonChordModifierFlags & modifiers[i].mask) {
								// This modifier was pressed as a non-chord modifier
								// while chord modifiers were held. Let its UP
								// reach Go so it can be a sticky toggle.
								context->nonChordModifierFlags &= ~modifiers[i].mask;
								context->modifierChordFlags &= ~modifiers[i].mask;
							} else {
								suppressChordRelease = YES;
								// Don't clear modifierChordFlags. The bit
								// persists for inter-cycle re-press
								// suppression.
							}
						}
					} else {
						// Modifier DOWN event: check if a non-chord modifier
						// is pressed while chord modifiers are held. This
						// signals a non-chord modifier press.
						if (context->modifierChordFlags && !(context->modifierChordFlags & modifiers[i].mask)) {
							context->nonChordModifierFlags |= modifiers[i].mask;
						}
					}

					os_unfair_lock_unlock(&context->stickyModifierLock);
					if (suppressChordRelease) {
						continue;
					}

					const char *modName = isRelease ? modifiers[i].upName : modifiers[i].downName;
					if (context->callback) {
						context->callback(modName, context->userData);
						handled = YES;
					}
				}
			}

			// Deferred clearing. Once all modifiers are released, clear chord tracking
			// state AFTER the loop so modifier UP events from the same event
			// are processed with modifierChordFlags still intact.
			os_unfair_lock_lock(&context->stickyModifierLock);
			if ((flags & kStickyModifierMask) == 0) {
				context->modifierChordFlags = 0;
				context->nonChordModifierFlags = 0;
			}
			os_unfair_lock_unlock(&context->stickyModifierLock);

			return handled ? NULL : event;
		}

		if (type == kCGEventKeyDown) {
			CGKeyCode keyCode = (CGKeyCode)CGEventGetIntegerValueField(event, kCGKeyboardEventKeycode);
			CGEventFlags flags = CGEventGetFlags(event);
			CGEventFlags stickyRelevantFlags = flags & (kCGEventFlagMaskCommand | kCGEventFlagMaskShift |
			                                            kCGEventFlagMaskAlternate | kCGEventFlagMaskControl);

			// O(1) hotkey check. The lock only guards the pointer snapshot.
			// Writers swap in a new dictionary, so the lookup runs unlocked.
			NSUInteger lookupKey = hotkeyLookupKey(keyCode, flags);
			NSDictionary *lookup;
			os_unfair_lock_lock(&context->hotkeyLock);
			lookup = context->hotkeyLookup;
			os_unfair_lock_unlock(&context->hotkeyLock);
			BOOL isHotkey = [lookup[@(lookupKey)] boolValue];

			// If this is a registered hotkey, let it pass through
			if (isHotkey) {
				if (stickyRelevantFlags != 0) {
					os_unfair_lock_lock(&context->stickyModifierLock);
					context->modifierChordFlags |= stickyRelevantFlags;
					os_unfair_lock_unlock(&context->stickyModifierLock);
				}
				return event;
			}

			// Extract individual modifier flags
			BOOL hasCmd = (flags & kCGEventFlagMaskCommand) != 0;
			BOOL hasShift = (flags & kCGEventFlagMaskShift) != 0;
			BOOL hasAlt = (flags & kCGEventFlagMaskAlternate) != 0;
			BOOL hasCtrl = (flags & kCGEventFlagMaskControl) != 0;

			if (hasCmd || hasAlt || hasCtrl) {
				if (stickyRelevantFlags != 0) {
					os_unfair_lock_lock(&context->stickyModifierLock);
					context->modifierChordFlags |= stickyRelevantFlags;
					os_unfair_lock_unlock(&context->stickyModifierLock);
				}

				// Snapshot modifier passthrough config under lock
				BOOL passthroughEnabled = NO;
				NSDictionary *blacklistLookup = nil;
				EventTapPassthroughCallback ptCallback = NULL;
				os_unfair_lock_lock(&context->modifierPassthroughLock);
				passthroughEnabled = context->passthroughUnboundedModifiers;
				blacklistLookup = context->modifierBlacklistLookup;
				ptCallback = context->passthroughCallback;
				os_unfair_lock_unlock(&context->modifierPassthroughLock);

				NSDictionary *interceptedLookup = nil;
				os_unfair_lock_lock(&context->interceptedModifierLock);
				interceptedLookup = context->interceptedModifierLookup;
				os_unfair_lock_unlock(&context->interceptedModifierLock);

				BOOL isIntercepted = interceptedLookup != nil && [interceptedLookup[@(lookupKey)] boolValue];
				BOOL isBlacklisted = blacklistLookup != nil && [blacklistLookup[@(lookupKey)] boolValue];

				if (passthroughEnabled && !isIntercepted && !isBlacklisted) {
					// Tell Go so the mode can refresh (hints recollects after
					// Cmd+Tab).
					if (ptCallback) {
						ptCallback(context->userData);
					}
					return event;
				}

				// Build the full key string (e.g. "Cmd+Shift+K") and dispatch to callback
				NSString *keyName = chordKeyName(keyCode);

				if (keyName) {
					NSMutableString *fullKey = [NSMutableString string];
					if (hasCmd)
						[fullKey appendString:@"Cmd+"];
					if (hasShift)
						[fullKey appendString:@"Shift+"];
					if (hasAlt)
						[fullKey appendString:@"Alt+"];
					if (hasCtrl)
						[fullKey appendString:@"Ctrl+"];
					[fullKey appendString:keyName];

					if (context->callback) {
						context->callback([fullKey UTF8String], context->userData);
					}
					return NULL;
				}
			}

			// Handle Shift+Letter for direct action matching (before Unicode translation)
			if (hasShift && !hasCmd && !hasAlt && !hasCtrl) {
				NSString *keyName = NeruKeyCodeToName(keyCode);
				if (!keyName) {
					keyName = specialKeyName(keyCode);
				}

				if (keyName) {
					NSMutableString *fullKey = [NSMutableString stringWithString:@"Shift+"];
					[fullKey appendString:keyName];

					if (context->callback) {
						context->callback([fullKey UTF8String], context->userData);
					}
					return NULL;
				}
			}

			// Handle named special keys (Space, Return, F1, etc.)
			NSString *namedKey = specialKeyName(keyCode);
			if (namedKey && context->callback) {
				context->callback([namedKey UTF8String], context->userData);
				return NULL;
			}

			// Translate via the current layout (UCKeyTranslate, bypassing input
			// methods), with a US QWERTY fallback.
			NSString *keyChar = NeruKeyCodeToCharacter(keyCode, flags);
			if (keyChar && context->callback) {
				const char *keyCString = [keyChar UTF8String];
				if (keyCString) {
					context->callback(keyCString, context->userData);
				}
				return NULL;
			}

			// Unknown key code, so pass it to the system
			return event;
		}

		if (type == kCGEventKeyUp) {
			CGKeyCode keyCode = (CGKeyCode)CGEventGetIntegerValueField(event, kCGKeyboardEventKeycode);
			NSString *keyName = specialKeyName(keyCode);
			if (!keyName) {
				keyName = NeruKeyCodeToCharacter(keyCode, 0);
			}
			if (keyName && context->callback) {
				NSString *keyUpStr = [NSString stringWithFormat:@"__keyup_%@", keyName];
				context->callback([keyUpStr UTF8String], context->userData);
			}
			return event;
		}

		return event;
	}
}

#pragma mark - Global Hotkey CGEventTap

typedef struct {
	int hotkeyID;
	CGKeyCode keyCode;
	uint8_t modifiers;
	uint64_t cgFlags;  ///< Pre-computed CGEventFlags mask for modifier matching
	HotkeyTapCallback callback;
	void *userData;
	int down;  ///< 1 while key is held (repeat suppression)
} HotkeyTap;

// One session tap serves every hotkey, so a keystroke costs one round trip
// however many are bound. It exists while any hotkey is registered. Each
// refresh re-registers all hotkeys and recreates the tap, keeping it newer
// than the per-mode tap so it runs first. Main thread only, callback included.
static CFMachPortRef gHotkeyEventTap = NULL;
static CFRunLoopSourceRef gHotkeyRunLoopSource = NULL;
static HotkeyTap **gHotkeys = NULL;
static size_t gHotkeyCount = 0;
static size_t gHotkeyCapacity = 0;

/// Convert Neru modifier bitmask to CGEventFlags.
static uint64_t cgFlagsForModifiers(uint8_t modifiers) {
	uint64_t flags = 0;
	if (modifiers & ModifierCmd)
		flags |= kCGEventFlagMaskCommand;
	if (modifiers & ModifierShift)
		flags |= kCGEventFlagMaskShift;
	if (modifiers & ModifierAlt)
		flags |= kCGEventFlagMaskAlternate;
	if (modifiers & ModifierCtrl)
		flags |= kCGEventFlagMaskControl;
	return flags;
}

/// Shared callback for every hotkey. Checks entries newest first.
static CGEventRef hotkeyTapCallback(CGEventTapProxy proxy, CGEventType type, CGEventRef event, void *userInfo) {
	if (type == kCGEventTapDisabledByTimeout || type == kCGEventTapDisabledByUserInput) {
		if (tapMayReenable(@"Hotkey tap left off")) {
			CGEventTapEnable(gHotkeyEventTap, true);
			logTapReenabled(@"Hotkey tap re-enabled after macOS disabled it", type);
		}
		return event;
	}

	if (type == kCGEventKeyDown) {
		CGKeyCode keyCode = (CGKeyCode)CGEventGetIntegerValueField(event, kCGKeyboardEventKeycode);
		CGEventFlags flags = CGEventGetFlags(event) & (kCGEventFlagMaskCommand | kCGEventFlagMaskShift |
		                                               kCGEventFlagMaskAlternate | kCGEventFlagMaskControl);

		for (size_t i = gHotkeyCount; i-- > 0;) {
			HotkeyTap *tap = gHotkeys[i];
			if (tap->keyCode != keyCode || flags != tap->cgFlags)
				continue;

			if (!tap->down) {
				tap->down = 1;
				NeruKeyTimingNoteHotkey(event);
				tap->callback(tap->hotkeyID, 1, tap->userData);  // pressed

				// Inform the per-mode event tap that these modifiers are part of a
				// hotkey chord so it suppresses the corresponding modifier UP events
				// (kCGEventFlagsChanged). Without this, the per-mode tap would emit
				// __modifier_*_up events for modifiers released after the hotkey,
				// triggering unintended sticky modifier toggles when the user presses
				// the same chord again to switch modes.
				//
				// This is safe because:
				// 1. The per-mode tap runs AFTER this hotkey tap (kCGHeadInsertEventTap
				//    ordering: most-recently-created runs first), so by the time the
				//    per-mode tap processes subsequent events (modifier UP events are
				//    separate kCGEventFlagsChanged events), modifierChordFlags is set.
				// 2. modifierChordFlags is protected by os_unfair_lock.
				// 3. Both taps run on the main run loop (serialized execution).
				if (gEventTapContext && tap->cgFlags) {
					os_unfair_lock_lock(&gEventTapContext->stickyModifierLock);
					// REPLACE modifierChordFlags with the hotkey's modifiers
					// (not OR) to clear any stale bits from a previous
					// cycle that weren't cleaned up by the deferred clearing
					// (e.g., when modifiers were released while the event tap
					// was disabled during idle).
					gEventTapContext->modifierChordFlags = tap->cgFlags;
					os_unfair_lock_unlock(&gEventTapContext->stickyModifierLock);
				}
			}
			return NULL;  // consume
		}
		return event;
	}

	if (type == kCGEventKeyUp) {
		CGKeyCode keyCode = (CGKeyCode)CGEventGetIntegerValueField(event, kCGKeyboardEventKeycode);

		for (size_t i = gHotkeyCount; i-- > 0;) {
			HotkeyTap *tap = gHotkeys[i];
			if (tap->keyCode != keyCode || !tap->down)
				continue;

			tap->down = 0;
			tap->callback(tap->hotkeyID, 2, tap->userData);  // released
			return NULL;                                     // consume
		}
		return event;
	}

	return event;
}

/// Tear down the shared tap once no hotkey is left. Main thread only.
static void destroyHotkeyEventTap(void) {
	if (!gHotkeyEventTap)
		return;

	CGEventTapEnable(gHotkeyEventTap, false);
	CFRunLoopRemoveSource(CFRunLoopGetMain(), gHotkeyRunLoopSource, kCFRunLoopCommonModes);
	CFRelease(gHotkeyRunLoopSource);
	gHotkeyRunLoopSource = NULL;

	// Invalidate before CFRelease or the kernel Mach port leaks. This runs on
	// every app switch when per-app hotkey overrides are set.
	CFMachPortInvalidate(gHotkeyEventTap);
	CFRelease(gHotkeyEventTap);
	gHotkeyEventTap = NULL;
}

HotkeyTapRef NeruCreateHotkeyTap(int hotkeyID, int keyCode, int modifiers, HotkeyTapCallback callback, void *userData) {
	if (!AXIsProcessTrusted())
		return NULL;

	HotkeyTap *tap = (HotkeyTap *)calloc(1, sizeof(HotkeyTap));
	if (!tap)
		return NULL;

	tap->hotkeyID = hotkeyID;
	tap->keyCode = (CGKeyCode)keyCode;
	tap->modifiers = (uint8_t)modifiers;
	tap->cgFlags = cgFlagsForModifiers((uint8_t)modifiers);
	tap->callback = callback;
	tap->userData = userData;
	tap->down = 0;

	__block BOOL success = NO;
	void (^addHotkey)(void) = ^{
		if (gHotkeyCount == gHotkeyCapacity) {
			size_t capacity = gHotkeyCapacity ? gHotkeyCapacity * 2 : 8;
			HotkeyTap **grown = (HotkeyTap **)realloc(gHotkeys, capacity * sizeof(HotkeyTap *));
			if (!grown)
				return;
			gHotkeys = grown;
			gHotkeyCapacity = capacity;
		}

		if (!gHotkeyEventTap) {
			CGEventMask mask = CGEventMaskBit(kCGEventKeyDown) | CGEventMaskBit(kCGEventKeyUp);
			gHotkeyEventTap = CGEventTapCreate(
			    kCGSessionEventTap, kCGHeadInsertEventTap, kCGEventTapOptionDefault, mask, hotkeyTapCallback, NULL);
			if (!gHotkeyEventTap)
				return;

			gHotkeyRunLoopSource = CFMachPortCreateRunLoopSource(kCFAllocatorDefault, gHotkeyEventTap, 0);
			CFRunLoopAddSource(CFRunLoopGetMain(), gHotkeyRunLoopSource, kCFRunLoopCommonModes);
			CGEventTapEnable(gHotkeyEventTap, true);
		}

		gHotkeys[gHotkeyCount++] = tap;
		success = YES;
	};

	if ([NSThread isMainThread]) {
		addHotkey();
	} else {
		dispatch_sync(dispatch_get_main_queue(), addHotkey);
	}

	if (!success) {
		free(tap);
		return NULL;
	}

	return (HotkeyTapRef)tap;
}

void NeruDestroyHotkeyTap(HotkeyTapRef ref) {
	if (!ref)
		return;

	HotkeyTap *tap = (HotkeyTap *)ref;

	void (^removeHotkey)(void) = ^{
		for (size_t i = 0; i < gHotkeyCount; i++) {
			if (gHotkeys[i] != tap)
				continue;

			memmove(&gHotkeys[i], &gHotkeys[i + 1], (gHotkeyCount - i - 1) * sizeof(HotkeyTap *));
			gHotkeyCount--;
			break;
		}

		if (gHotkeyCount == 0)
			destroyHotkeyEventTap();
	};

	if ([NSThread isMainThread]) {
		removeHotkey();
	} else {
		dispatch_sync(dispatch_get_main_queue(), removeHotkey);
	}

	free(tap);
}

#pragma mark - Key String Parsing

int NeruParseKeyString(const char *keyString, int *keyCode, int *modifiers) {
	if (!keyString || !keyCode || !modifiers)
		return 0;

	@autoreleasepool {
		NSString *keyStr = @(keyString);
		NSArray *parts = [keyStr componentsSeparatedByString:@"+"];

		*modifiers = ModifierNone;
		NSString *mainKey = nil;

		for (NSString *part in parts) {
			NSString *trimmed = [part stringByTrimmingCharactersInSet:[NSCharacterSet whitespaceCharacterSet]];

			if ([trimmed isEqualToString:@"Cmd"] || [trimmed isEqualToString:@"RightCmd"] ||
			    [trimmed isEqualToString:@"LeftCmd"]) {
				*modifiers |= ModifierCmd;
			} else if (
			    [trimmed isEqualToString:@"Shift"] || [trimmed isEqualToString:@"RightShift"] ||
			    [trimmed isEqualToString:@"LeftShift"]) {
				*modifiers |= ModifierShift;
			} else if (
			    [trimmed isEqualToString:@"Alt"] || [trimmed isEqualToString:@"Option"] ||
			    [trimmed isEqualToString:@"RightAlt"] || [trimmed isEqualToString:@"RightOption"] ||
			    [trimmed isEqualToString:@"LeftAlt"] || [trimmed isEqualToString:@"LeftOption"]) {
				*modifiers |= ModifierAlt;
			} else if (
			    [trimmed isEqualToString:@"Ctrl"] || [trimmed isEqualToString:@"RightCtrl"] ||
			    [trimmed isEqualToString:@"LeftCtrl"]) {
				*modifiers |= ModifierCtrl;
			} else {
				mainKey = trimmed;
			}
		}

		if (!mainKey)
			return 0;

		CGKeyCode keyCodeValue = NeruKeyNameToCode(mainKey);
		if (keyCodeValue == 0xFFFF)
			return 0;

		*keyCode = (int)keyCodeValue;
		return 1;
	}
}

#pragma mark - Event Tap Functions

static void observeAccessibilityChanges(void);

/// Create event tap
/// @param callback Callback function
/// @param userData User data pointer
/// @return Event tap handle
EventTap NeruCreateEventTap(EventTapCallback callback, void *userData) {
	EventTapContext *context = (EventTapContext *)calloc(1, sizeof(EventTapContext));
	if (!context)
		return NULL;

	context->callback = callback;
	context->userData = userData;

	// Hotkey state behind os_unfair_locks (no dispatch queue overhead)
	context->hotkeyLookup = [[NSDictionary alloc] init];
	context->hotkeyStrings = nil;
	context->hotkeyLock = OS_UNFAIR_LOCK_INIT;
	context->interceptedModifierLookup = [[NSDictionary alloc] init];
	context->interceptedModifierStrings = nil;
	context->interceptedModifierLock = OS_UNFAIR_LOCK_INIT;
	context->modifierBlacklistLookup = [[NSDictionary alloc] init];
	context->modifierBlacklistStrings = nil;
	context->modifierPassthroughLock = OS_UNFAIR_LOCK_INIT;
	context->passthroughUnboundedModifiers = NO;
	context->previousFlags = 0;
	context->modifierChordFlags = 0;
	context->stickyModifierDetectionArmed = NO;
	context->stickyModifierToggleEnabled = NO;
	context->stickyModifierLock = OS_UNFAIR_LOCK_INIT;

	// For layout change rebuilds
	gEventTapContext = context;

	observeAccessibilityChanges();

	// Rebuild key lookups when key names map to different keycodes.
	NeruSetKeymapLayoutChangeCallback(rebuildEventTapLookups);

	context->pendingAddSourceBlock = nil;

	// Create the event tap
	CGEventMask eventMask = (1 << kCGEventKeyDown) | (1 << kCGEventKeyUp) | (1 << kCGEventFlagsChanged);
	context->eventTap = CGEventTapCreate(
	    kCGSessionEventTap, kCGHeadInsertEventTap, kCGEventTapOptionDefault, eventMask, eventTapCallback, context);

	if (!context->eventTap) {
		// Creation failed, free everything
		gEventTapContext = nil;
		NeruSetKeymapLayoutChangeCallback(NULL);
		context->hotkeyLookup = nil;
		context->hotkeyStrings = nil;
		context->interceptedModifierLookup = nil;
		context->interceptedModifierStrings = nil;
		context->modifierBlacklistLookup = nil;
		context->modifierBlacklistStrings = nil;
		free(context);
		return NULL;
	}

	// CGEventTapCreate returns the tap enabled.
	context->wantEnabled = YES;
	context->runLoopSource = CFMachPortCreateRunLoopSource(kCFAllocatorDefault, context->eventTap, 0);

	// Add to the main run loop once here, so enable doesn't re-enter
	if ([NSThread isMainThread]) {
		CFRunLoopAddSource(CFRunLoopGetMain(), context->runLoopSource, kCFRunLoopCommonModes);
	} else {
		__block dispatch_block_t block;
		block = dispatch_block_create(0, ^{
			// NeruDestroyEventTap may cancel this after it was dequeued.
			if (dispatch_block_testcancel(block)) {
				block = nil;  // Break retain cycle
				return;
			}

			CFRunLoopAddSource(CFRunLoopGetMain(), context->runLoopSource, kCFRunLoopCommonModes);
			context->pendingAddSourceBlock = nil;
			block = nil;  // Break retain cycle
		});

		context->pendingAddSourceBlock = block;
		dispatch_async(dispatch_get_main_queue(), block);
	}

	return (EventTap)context;
}

/// Set event tap hotkeys
/// @param tap Event tap handle
/// @param hotkeys Array of hotkey strings
/// @param count Number of hotkeys
void NeruSetEventTapHotkeys(EventTap tap, const char **hotkeys, int count) {
	if (!tap)
		return;

	EventTapContext *context = (EventTapContext *)tap;

	@autoreleasepool {
		// Build new strings array and lookup table
		NSMutableArray<NSString *> *newStrings = [NSMutableArray arrayWithCapacity:count];
		for (int i = 0; i < count; i++) {
			if (hotkeys[i] && strlen(hotkeys[i]) > 0) {
				NSString *hotkeyStr = [NSString stringWithUTF8String:hotkeys[i]];
				if (hotkeyStr) {
					[newStrings addObject:hotkeyStr];
				}
			}
		}
		NSDictionary *newLookup = buildKeyLookupFromStrings(newStrings, NO);
		NSArray<NSString *> *copiedStrings = [newStrings copy];

		// Swap under the lock. ARC releases the old objects outside it, so
		// freeing a large dictionary can't block the tap callback.
		NSDictionary *oldLookup;
		NSArray *oldStrings;
		os_unfair_lock_lock(&context->hotkeyLock);
		oldStrings = context->hotkeyStrings;
		oldLookup = context->hotkeyLookup;
		context->hotkeyStrings = copiedStrings;
		context->hotkeyGeneration++;  // invalidate any in-flight rebuild
		context->hotkeyLookup = newLookup;
		os_unfair_lock_unlock(&context->hotkeyLock);

		// ARC releases old objects here, outside the lock
		oldLookup = nil;
		oldStrings = nil;
	}
}

/// Set modifier passthrough behavior for unbound Cmd/Ctrl/Alt shortcuts.
/// @param tap Event tap handle
/// @param enabled Non-zero to enable passthrough
/// @param blacklistKeys Array of blacklisted modifier shortcuts
/// @param count Number of blacklisted keys
void NeruSetEventTapModifierPassthrough(EventTap tap, int enabled, const char **blacklistKeys, int count) {
	if (!tap)
		return;

	EventTapContext *context = (EventTapContext *)tap;

	@autoreleasepool {
		// Build new strings array and lookup table
		NSMutableArray<NSString *> *newStrings = [NSMutableArray arrayWithCapacity:count];
		for (int i = 0; i < count; i++) {
			if (blacklistKeys[i] && strlen(blacklistKeys[i]) > 0) {
				NSString *blacklistStr = [NSString stringWithUTF8String:blacklistKeys[i]];
				if (blacklistStr) {
					[newStrings addObject:blacklistStr];
				}
			}
		}
		NSDictionary *newLookup = buildKeyLookupFromStrings(newStrings, YES);
		NSArray<NSString *> *copiedStrings = [newStrings copy];

		// Thread-safe replacement. Save old pointers for out-of-lock ARC release
		NSDictionary *oldLookup;
		NSArray *oldStrings;
		os_unfair_lock_lock(&context->modifierPassthroughLock);
		oldStrings = context->modifierBlacklistStrings;
		oldLookup = context->modifierBlacklistLookup;
		context->modifierBlacklistStrings = copiedStrings;
		context->modifierBlacklistGeneration++;
		context->modifierBlacklistLookup = newLookup;
		context->passthroughUnboundedModifiers = enabled != 0;
		os_unfair_lock_unlock(&context->modifierPassthroughLock);

		oldLookup = nil;
		oldStrings = nil;
	}
}

/// Set modifier shortcuts that the active mode still wants Neru to consume.
/// @param tap Event tap handle
/// @param keys Array of key strings
/// @param count Number of keys
void NeruSetEventTapInterceptedModifierKeys(EventTap tap, const char **keys, int count) {
	if (!tap)
		return;

	EventTapContext *context = (EventTapContext *)tap;

	@autoreleasepool {
		// Build new strings array and lookup table
		NSMutableArray<NSString *> *newStrings = [NSMutableArray arrayWithCapacity:count];
		for (int i = 0; i < count; i++) {
			if (keys[i] && strlen(keys[i]) > 0) {
				NSString *keyStr = [NSString stringWithUTF8String:keys[i]];
				if (keyStr) {
					[newStrings addObject:keyStr];
				}
			}
		}
		NSDictionary *newLookup = buildKeyLookupFromStrings(newStrings, YES);
		NSArray<NSString *> *copiedStrings = [newStrings copy];

		// Thread-safe replacement. Save old pointers for out-of-lock ARC release
		NSDictionary *oldLookup;
		NSArray *oldStrings;
		os_unfair_lock_lock(&context->interceptedModifierLock);
		oldStrings = context->interceptedModifierStrings;
		oldLookup = context->interceptedModifierLookup;
		context->interceptedModifierStrings = copiedStrings;
		context->interceptedModifierGeneration++;
		context->interceptedModifierLookup = newLookup;
		os_unfair_lock_unlock(&context->interceptedModifierLock);

		oldLookup = nil;
		oldStrings = nil;
	}
}

/// Set callback invoked when a modifier shortcut passes through to macOS.
/// @param tap Event tap handle
/// @param callback Passthrough callback function (may be NULL to clear)
void NeruSetEventTapPassthroughCallback(EventTap tap, EventTapPassthroughCallback callback) {
	if (!tap)
		return;

	EventTapContext *context = (EventTapContext *)tap;

	os_unfair_lock_lock(&context->modifierPassthroughLock);
	context->passthroughCallback = callback;
	os_unfair_lock_unlock(&context->modifierPassthroughLock);
}

/// Enable or disable sticky modifier toggle detection.
/// When enabling, previousFlags is seeded with the current modifier state so
/// that releasing hotkey modifiers (e.g., Cmd+Shift from the activation combo)
/// is correctly seen as key-up, not key-down.
/// @param tap Event tap handle
/// @param enabled Non-zero to enable, zero to disable
void NeruSetEventTapStickyModifierToggle(EventTap tap, int enabled) {
	if (!tap)
		return;

	EventTapContext *context = (EventTapContext *)tap;

	os_unfair_lock_lock(&context->stickyModifierLock);
	context->stickyModifierToggleEnabled = enabled != 0;
	if (enabled) {
		context->previousFlags = CGEventSourceFlagsState(kCGEventSourceStateHIDSystemState);

		// Do NOT seed modifierChordFlags from CGEventSourceFlagsState.
		// That function returns unreliable results when called from the
		// Go callback goroutine (non-main thread). Instead, rely on the
		// hotkey tap callback which REPLACES modifierChordFlags with
		// the exact hotkey chord modifiers during F key DOWN processing.
		// The hotkey tap runs before this function is called, so
		// modifierChordFlags is already correct unless StickyModifierToggle
		// was called with enabled=0 first (which clears it). In that case,
		// modifierChordFlags will be 0 until the next F key DOWN event
		// sets it correctly, which is fine because the event tap is NOT
		// yet enabled (enableEventTap dispatches async to main thread).

		// Always arm detection on mode entry so the C-level
		// suppressChordRelease check runs for the initial hotkey
		// chord's modifier UP events, even when modifiers are held.
		context->stickyModifierDetectionArmed = YES;
	} else {
		// Do NOT clear modifierChordFlags here. The hotkey tap
		// REPLACES it with the current hotkey's modifiers on every
		// F key DOWN event. The mode exit path calls
		// StickyModifierToggle(disable) which would undo the hotkey
		// tap's work. The deferred clearing after the loop handles
		// cleanup when all modifiers are physically released.
		context->previousFlags = 0;
		// context->modifierChordFlags = 0;
		context->stickyModifierDetectionArmed = NO;
	}
	os_unfair_lock_unlock(&context->stickyModifierLock);
}

/// Post a kCGEventFlagsChanged modifier event to macOS, stamped so Neru's own
/// tap ignores it.
void NeruPostEventTapModifierEvent(const char *modifier, int isDown) {
	CGKeyCode keyCode = 0;
	CGEventFlags modMask = 0;
	if (strcmp(modifier, "cmd") == 0) {
		keyCode = 0x37;  // kVK_Command
		modMask = kCGEventFlagMaskCommand;
	} else if (strcmp(modifier, "shift") == 0) {
		keyCode = 0x38;  // kVK_Shift
		modMask = kCGEventFlagMaskShift;
	} else if (strcmp(modifier, "alt") == 0) {
		keyCode = 0x3A;  // kVK_Option
		modMask = kCGEventFlagMaskAlternate;
	} else if (strcmp(modifier, "ctrl") == 0) {
		keyCode = 0x3B;  // kVK_Control
		modMask = kCGEventFlagMaskControl;
	} else {
		return;
	}

	CGEventSourceRef source = CGEventSourceCreate(kCGEventSourceStateHIDSystemState);
	if (!source)
		return;

	CGEventRef event = CGEventCreateKeyboardEvent(source, keyCode, isDown);
	if (event) {
		// Modifier keys need the type set explicitly
		CGEventSetType(event, kCGEventFlagsChanged);
		// Flags match the new modifier state so other apps see it.
		CGEventFlags flags = CGEventGetFlags(event);
		if (isDown) {
			flags |= modMask;
		} else {
			flags &= ~modMask;
		}
		CGEventSetFlags(event, flags);
		// Stamp so our tap ignores it
		CGEventSetIntegerValueField(event, kCGEventSourceUserData, 0x1337);

		// Go threads have no autorelease pool, and posting autoreleases a CFData.
		@autoreleasepool {
			CGEventPost(kCGHIDEventTap, event);
		}
		CFRelease(event);
	}
	CFRelease(source);
}

/// Enable event tap
/// @param tap Event tap handle
void NeruEnableEventTap(EventTap tap) {
	if (!tap)
		return;

	EventTapContext *context = (EventTapContext *)tap;

	dispatch_async(dispatch_get_main_queue(), ^{
		// No delay. The callback already passes registered hotkeys through
		// (isHotkey), and a delay drops keys right after mode activation.
		context->wantEnabled = YES;
		// Without permission the tap freezes the keyboard. It's enabled when
		// permission returns, see syncTapsWithAccessibility.
		if (gTapsOffForAccessibility)
			return;

		CGEventTapEnable(context->eventTap, true);
	});
}

/// Disable event tap
/// @param tap Event tap handle
void NeruDisableEventTap(EventTap tap) {
	if (!tap)
		return;

	EventTapContext *context = (EventTapContext *)tap;

	// Disable on main thread to avoid races
	dispatch_async(dispatch_get_main_queue(), ^{
		context->wantEnabled = NO;
		CGEventTapEnable(context->eventTap, false);
	});
}

/// Destroy event tap
/// @param tap Event tap handle
void NeruDestroyEventTap(EventTap tap) {
	if (!tap)
		return;

	EventTapContext *context = (EventTapContext *)tap;

	// Cleanup that must run on the main thread
	void (^cleanupBlock)(void) = ^{
		// Disable and remove from run loop
		if (context->eventTap) {
			CGEventTapEnable(context->eventTap, false);
		}
		if (context->runLoopSource) {
			CFRunLoopRemoveSource(CFRunLoopGetMain(), context->runLoopSource, kCFRunLoopCommonModes);
		}

		// Cancel any pending add source block
		if (context->pendingAddSourceBlock) {
			dispatch_block_cancel(context->pendingAddSourceBlock);
			context->pendingAddSourceBlock = nil;
		}

		// Release Core Foundation resources
		if (context->eventTap) {
			// Invalidate before CFRelease or the kernel Mach port leaks.
			CFMachPortInvalidate(context->eventTap);
			CFRelease(context->eventTap);
			context->eventTap = NULL;
		}
		if (context->runLoopSource) {
			CFRelease(context->runLoopSource);
			context->runLoopSource = NULL;
		}

		// Clear global reference before freeing
		if (gEventTapContext == context) {
			gEventTapContext = nil;
			NeruSetKeymapLayoutChangeCallback(NULL);
		}

		// Taking hotkeyLock waits out any in-flight callback. Nil the ARC
		// fields under the lock so the callback can't retain a dangling
		// pointer, then unlock before freeing the struct.
		NSDictionary *oldLookup;
		NSArray *oldStrings;
		os_unfair_lock_lock(&context->hotkeyLock);
		oldLookup = context->hotkeyLookup;
		oldStrings = context->hotkeyStrings;
		context->hotkeyLookup = nil;
		context->hotkeyStrings = nil;
		os_unfair_lock_unlock(&context->hotkeyLock);
		oldLookup = nil;
		oldStrings = nil;

		NSDictionary *oldInterceptedLookup;
		NSArray *oldInterceptedStrings;
		os_unfair_lock_lock(&context->interceptedModifierLock);
		oldInterceptedLookup = context->interceptedModifierLookup;
		oldInterceptedStrings = context->interceptedModifierStrings;
		context->interceptedModifierLookup = nil;
		context->interceptedModifierStrings = nil;
		os_unfair_lock_unlock(&context->interceptedModifierLock);
		oldInterceptedLookup = nil;
		oldInterceptedStrings = nil;

		NSDictionary *oldBlacklistLookup;
		NSArray *oldBlacklistStrings;
		os_unfair_lock_lock(&context->modifierPassthroughLock);
		oldBlacklistLookup = context->modifierBlacklistLookup;
		oldBlacklistStrings = context->modifierBlacklistStrings;
		context->modifierBlacklistLookup = nil;
		context->modifierBlacklistStrings = nil;
		context->passthroughUnboundedModifiers = NO;
		context->passthroughCallback = NULL;
		os_unfair_lock_unlock(&context->modifierPassthroughLock);
		oldBlacklistLookup = nil;
		oldBlacklistStrings = nil;

		context->pendingAddSourceBlock = nil;  // ARC will handle deallocation

		free(context);
	};

	// Always async, even on main, so queued enable and disable blocks that
	// capture `context` run first. The main queue is FIFO, so no use after
	// free.
	dispatch_async(dispatch_get_main_queue(), cleanupBlock);
}

#pragma mark - Liveness

/// Re-enables a tap that is off. Reports whether it's on afterwards, and
/// counts only a tap that came back. Main thread only.
static BOOL reenableIfOff(CFMachPortRef tap, NSString *message) {
	if (CGEventTapIsEnabled(tap))
		return YES;

	CGEventTapEnable(tap, true);
	if (!CGEventTapIsEnabled(tap))
		return NO;

	noteTapReenabled(message, @"reason=recheck");

	return YES;
}

/// Turns off a tap that is on.
static void turnOffTap(CFMachPortRef tap, NSString *message) {
	if (!CGEventTapIsEnabled(tap))
		return;

	CGEventTapEnable(tap, false);
	NeruLog(NeruLogLevelWarn, message, @"reason=no_accessibility");
}

/// Syncs the taps with the Accessibility permission and reports whether it's
/// missing. Without it a tap holds every key until macOS times it out (10 to
/// 20 s, keyboard frozen), so both taps go off at once. When permission
/// returns, wanted taps go back on, uncounted. Main thread only.
static BOOL syncTapsWithAccessibility(void) {
	EventTapContext *context = gEventTapContext;

	if (!AXIsProcessTrusted()) {
		gTapsOffForAccessibility = YES;

		if (context && context->eventTap)
			turnOffTap(context->eventTap, @"Event tap turned off");

		if (gHotkeyEventTap)
			turnOffTap(gHotkeyEventTap, @"Hotkey tap turned off");

		return YES;
	}

	if (!gTapsOffForAccessibility)
		return NO;

	gTapsOffForAccessibility = NO;
	atomic_fetch_add(&gAccessibilityReturns, 1);

	if (context && context->eventTap && context->wantEnabled)
		CGEventTapEnable(context->eventTap, true);

	if (gHotkeyEventTap)
		CGEventTapEnable(gHotkeyEventTap, true);

	NeruLog(NeruLogLevelInfo, @"Taps turned back on with the Accessibility permission", nil);

	return NO;
}

/// Follows Accessibility list changes without waiting for the next recheck.
/// AXIsProcessTrusted lags the announcement, so the check runs 250 ms later.
static void observeAccessibilityChanges(void) {
	static dispatch_once_t once;
	dispatch_once(&once, ^{
		[[NSDistributedNotificationCenter defaultCenter]
		    addObserverForName:@"com.apple.accessibility.api"
		                object:nil
		                 queue:[NSOperationQueue mainQueue]
		            usingBlock:^(NSNotification *note) {
			            dispatch_after(
			                dispatch_time(DISPATCH_TIME_NOW, 250 * NSEC_PER_MSEC), dispatch_get_main_queue(), ^{
				                syncTapsWithAccessibility();
			                });
		            }];
	});
}

void NeruRecheckEventTaps(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (syncTapsWithAccessibility()) {
			atomic_store(&gTapStuck, 0);
			return;
		}

		BOOL on = YES;

		// Destroy clears this on main before freeing, so it's live or nil.
		EventTapContext *context = gEventTapContext;
		if (context && context->eventTap && context->wantEnabled)
			on = reenableIfOff(context->eventTap, @"Event tap found off and re-enabled") && on;

		// The hotkey tap should be on whenever it exists.
		if (gHotkeyEventTap)
			on = reenableIfOff(gHotkeyEventTap, @"Hotkey tap found off and re-enabled") && on;

		atomic_store(&gTapStuck, on ? 0 : 1);
	});
}

int NeruEventTapReenableCount(void) { return atomic_load(&gTapReenableCount); }

int NeruEventTapStuck(void) { return atomic_load(&gTapStuck); }

int NeruAccessibilityReturnCount(void) { return atomic_load(&gAccessibilityReturns); }
