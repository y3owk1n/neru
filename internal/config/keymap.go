package config

import (
	"maps"
	"slices"
	"strings"

	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
)

// Keymap is a mode's bindings with the focused app's overrides applied. It's
// rebuilt when the mode, focused app or config changes, never per keystroke
// (ADR 0005).
//
// The zero Keymap is empty and every lookup misses.
type Keymap struct {
	// byKey indexes bindings by normalized key, so a keystroke is one lookup.
	byKey map[string]Binding
	// sequenceStarts holds the first character of every two-letter sequence
	// binding, computed once at build time.
	sequenceStarts map[string]struct{}
}

// Binding is one Keymap entry: the steps a key runs, under the key as the user
// wrote it. Logs and sequence sources show that spelling.
type Binding struct {
	// Key is the key as written in the config ("Cmd+Return").
	Key string
	// Steps is the ordered steps the binding runs.
	Steps []string
	// named marks a named key ("Up", "F1"). These can't complete a sequence,
	// so "u" then "p" doesn't fire Up.
	named bool
}

// ResolveKeymap returns a mode's bindings with focusedApp's
// [[<mode>.app_configs]] hotkey overrides on top. With no matching overrides
// it returns the base bindings.
func (c *Config) ResolveKeymap(modeName, focusedApp string) Keymap {
	return newKeymap(c.HotkeysForModeAndApp(modeName, focusedApp), c.General.PrimaryModifier)
}

// ResolveGlobalKeymap returns the global [hotkeys] bindings with focusedApp's
// [[app_configs]] overrides on top, merged like ResolveKeymap. The hotkey
// backend registers from it, and a mode falls back to it for chords it
// doesn't bind (internal/app/modes/keymap.go).
func (c *Config) ResolveGlobalKeymap(focusedApp string) Keymap {
	bindings := c.GlobalHotkeysForApp(focusedApp)
	if len(bindings) == 0 {
		return Keymap{}
	}

	// Convert to the table shape newKeymap takes.
	table := make(map[string]StringOrStringArray, len(bindings))
	for key, steps := range bindings {
		table[key] = StringOrStringArray(steps)
	}

	return newKeymap(table, c.General.PrimaryModifier)
}

// ModeFallback returns the bindings a mode falls back to: chords with a Ctrl,
// Alt or Cmd modifier (keyvocab.HasPassthroughModifier) and function keys,
// with or without Shift (keyvocab.IsFunctionKey). Other bare and Shift-only
// keys are mode input like hint labels, so a table that may shadow a mode
// drops them. The result has no sequence starts.
func (k Keymap) ModeFallback() Keymap {
	if len(k.byKey) == 0 {
		return Keymap{}
	}

	// Map keys are normalized, so "Primary+G" is tested as resolved.
	byKey := make(map[string]Binding, len(k.byKey))

	for normalized, binding := range k.byKey {
		if !keyvocab.HasPassthroughModifier(normalized) && !keyvocab.IsFunctionKey(normalized) {
			continue
		}

		byKey[normalized] = binding
	}

	if len(byKey) == 0 {
		return Keymap{}
	}

	return Keymap{byKey: byKey}
}

// newKeymap indexes a merged hotkey table by normalized key. When two
// spellings collide, the first in sorted order wins, so the result is stable.
func newKeymap(hotkeys map[string]StringOrStringArray, primary PrimaryModifierConfig) Keymap {
	if len(hotkeys) == 0 {
		return Keymap{}
	}

	keymap := Keymap{
		byKey:          make(map[string]Binding, len(hotkeys)),
		sequenceStarts: make(map[string]struct{}),
	}

	for _, key := range slices.Sorted(maps.Keys(hotkeys)) {
		normalized := primary.NormalizeKey(key)
		if _, taken := keymap.byKey[normalized]; taken {
			continue
		}

		binding := Binding{
			Key:   key,
			Steps: slices.Clone([]string(hotkeys[key])),
			named: IsValidNamedKey(key),
		}
		keymap.byKey[normalized] = binding

		// Two-letter sequences only, never a named key that normalizes to two
		// letters.
		if !binding.named && len(normalized) == 2 && IsAllLetters(normalized) {
			keymap.sequenceStarts[normalized[:1]] = struct{}{}
		}
	}

	return keymap
}

// Len reports how many keys the keymap binds.
func (k Keymap) Len() int {
	return len(k.byKey)
}

// Lookup returns the binding for a normalized key, and false when unbound.
// The caller normalizes with keyvocab.NormalizeKeyForComparison.
func (k Keymap) Lookup(normalizedKey string) (Binding, bool) {
	binding, ok := k.byKey[normalizedKey]

	return binding, ok
}

// LookupSequence is Lookup for the concatenation of two keystrokes. It skips
// named keys, so "u" then "p" is not the Up key, however it normalizes.
func (k Keymap) LookupSequence(normalizedKey string) (Binding, bool) {
	binding, ok := k.Lookup(normalizedKey)
	if !ok || binding.named {
		return Binding{}, false
	}

	return binding, true
}

// IsSequenceStart reports whether a normalized keystroke could be the first
// half of a two-letter sequence this keymap binds.
func (k Keymap) IsSequenceStart(normalizedKey string) bool {
	if len(normalizedKey) != 1 {
		return false
	}

	_, ok := k.sequenceStarts[normalizedKey]

	return ok
}

// Bindings returns every binding sorted by key, for modes that show their
// keys on screen.
func (k Keymap) Bindings() []Binding {
	if len(k.byKey) == 0 {
		return nil
	}

	bindings := make([]Binding, 0, len(k.byKey))
	for _, binding := range k.byKey {
		bindings = append(bindings, binding)
	}

	slices.SortFunc(bindings, func(a, b Binding) int {
		return strings.Compare(a.Key, b.Key)
	})

	return bindings
}

// Keys returns every bound key as written, sorted. The event tap's modifier
// passthrough lists are built from it.
func (k Keymap) Keys() []string {
	if len(k.byKey) == 0 {
		return nil
	}

	keys := make([]string, 0, len(k.byKey))
	for _, binding := range k.byKey {
		keys = append(keys, binding.Key)
	}

	slices.Sort(keys)

	return keys
}
