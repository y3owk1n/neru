package keyvocab

import "strings"

const (
	// KeyUpPrefix marks a synthetic key release ("__keyup_<base key>"), used to
	// stop held key repeat.
	KeyUpPrefix = "__keyup_"

	// ModifierTogglePrefix marks a synthetic modifier transition
	// ("__modifier_<name>_<down|up>"), used for sticky modifier tracking.
	ModifierTogglePrefix = "__modifier_"

	// UnnamedKeyEvent marks a key press with no name, such as a dead key. It
	// ends a pending sticky modifier tap and does nothing else.
	UnnamedKeyEvent = "__unnamed_key"
)

// Canonical modifier names as they appear in configs, key strings and
// modifier toggle events.
const (
	ModifierCmd   = "cmd"
	ModifierShift = "shift"
	ModifierAlt   = "alt"
	ModifierCtrl  = "ctrl"
)

const (
	toggleSuffixDown = "_down"
	toggleSuffixUp   = "_up"
)

// NormalizeKey canonicalizes a "modifier+...+baseKey" string. Aliases resolve
// (enter is Return), named keys get their display spelling (pagedown is
// PageDown) and single runes are lowercased. Modifiers and anything else pass
// through. Empty input gives "".
func NormalizeKey(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}

	parts := strings.Split(key, "+")
	parts[len(parts)-1] = normalizeBaseKey(parts[len(parts)-1])

	return strings.Join(parts, "+")
}

// normalizeBaseKey canonicalizes the key a combo ends in.
func normalizeBaseKey(baseKey string) string {
	if means, isAlias := ResolveAlias(baseKey); isAlias {
		return means
	}

	if display, isNamed := NamedKeyDisplay(baseKey); isNamed {
		return display
	}

	if len([]rune(baseKey)) == 1 {
		return strings.ToLower(baseKey)
	}

	return baseKey
}

// CanonicalModifier maps a modifier spelling, platform aliases included, to its
// canonical name. command, super, meta and win are cmd, option is alt, control
// is ctrl. Returns "" for a non-modifier.
func CanonicalModifier(modifier string) string {
	switch strings.ToLower(strings.TrimSpace(modifier)) {
	case ModifierCmd, "command", "super", "meta", "win":
		return ModifierCmd
	case ModifierShift:
		return ModifierShift
	case ModifierAlt, "option":
		return ModifierAlt
	case ModifierCtrl, "control":
		return ModifierCtrl
	default:
		return ""
	}
}

// KeyUpEvent formats the synthetic key release for a pressed key. It has only
// the normalized base key, matching how the mode handler tracks held keys.
// Returns "" for empty input.
func KeyUpEvent(key string) string {
	key = NormalizeKey(key)
	if key == "" {
		return ""
	}

	parts := strings.Split(key, "+")
	baseKey := parts[len(parts)-1]

	return KeyUpPrefix + baseKey
}

// ModifierToggleEvent formats the synthetic modifier press (isDown) or release.
// Returns "" for a non-modifier.
func ModifierToggleEvent(modifier string, isDown bool) string {
	modifier = CanonicalModifier(modifier)
	if modifier == "" {
		return ""
	}

	if isDown {
		return ModifierTogglePrefix + modifier + toggleSuffixDown
	}

	return ModifierTogglePrefix + modifier + toggleSuffixUp
}

// ParseModifierToggle decodes a modifier transition into its canonical name
// and direction. ok is false for anything but a well formed toggle of a known
// modifier.
func ParseModifierToggle(event string) (string, bool, bool) {
	if !strings.HasPrefix(event, ModifierTogglePrefix) {
		return "", false, false
	}

	body := strings.ToLower(strings.TrimPrefix(event, ModifierTogglePrefix))

	if name, found := strings.CutSuffix(body, toggleSuffixDown); found {
		if canonical := CanonicalModifier(name); canonical != "" {
			return canonical, true, true
		}

		return "", false, false
	}

	if name, found := strings.CutSuffix(body, toggleSuffixUp); found {
		if canonical := CanonicalModifier(name); canonical != "" {
			return canonical, false, true
		}

		return "", false, false
	}

	return "", false, false
}
