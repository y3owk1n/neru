package screentext

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/y3owk1n/fude/vim"
)

// Commands vim mode adds to vim. Each runs on <Plug>(name), which mappings
// can target.
const (
	PlugJump            = "jump"
	PlugReadScreen      = "read-screen"
	PlugLeftClick       = "left-click"
	PlugRightClick      = "right-click"
	PlugMiddleClick     = "middle-click"
	PlugMoveMouse       = "move-mouse"
	PlugScrollLineDown  = "scroll-line-down"
	PlugScrollLineUp    = "scroll-line-up"
	PlugScrollHalfDown  = "scroll-half-down"
	PlugScrollHalfUp    = "scroll-half-up"
	PlugScrollPageDown  = "scroll-page-down"
	PlugScrollPageUp    = "scroll-page-up"
	PlugScrollLeft      = "scroll-left"
	PlugScrollRight     = "scroll-right"
	PlugScrollHalfLeft  = "scroll-half-left"
	PlugScrollHalfRight = "scroll-half-right"
	PlugCenterLine      = "center-line"
	PlugNextIcon        = "next-icon"
	PlugPrevIcon        = "prev-icon"
)

// Plugs lists the commands vim mode adds, the ones a mapping may run.
var Plugs = []string{
	PlugJump, PlugReadScreen,
	PlugLeftClick, PlugRightClick, PlugMiddleClick, PlugMoveMouse,
	PlugScrollLineDown, PlugScrollLineUp, PlugScrollHalfDown, PlugScrollHalfUp,
	PlugScrollPageDown, PlugScrollPageUp,
	PlugScrollLeft, PlugScrollRight, PlugScrollHalfLeft, PlugScrollHalfRight,
	PlugCenterLine, PlugNextIcon, PlugPrevIcon,
}

// Plug is the key that runs the command name, as <Plug>(jump).
func Plug(name string) string { return "<Plug>(" + name + ")" }

// OperatorDrag is the operator vim mode adds. It drags across the text on
// screen and leaves it unchanged.
const OperatorDrag = "gs"

// Keymap maps typed keys to the keys they run, per mode, in vim notation.
// Typed keys are normalized with vim.Notation so each sequence has one
// spelling.
type Keymap map[vim.Mode]map[string]string

// DefaultKeymap is applied before user mappings. It binds the added commands
// and Return in visual mode to drag.
func DefaultKeymap() Keymap {
	return Keymap{
		vim.Normal: {
			"s":     Plug(PlugJump),
			"<C-l>": Plug(PlugReadScreen),
			"<CR>":  Plug(PlugLeftClick),
			"gc":    Plug(PlugLeftClick),
			"gr":    Plug(PlugRightClick),
			"gm":    Plug(PlugMiddleClick),
			"gh":    Plug(PlugMoveMouse),
			"<C-e>": Plug(PlugScrollLineDown),
			"<C-y>": Plug(PlugScrollLineUp),
			"<C-d>": Plug(PlugScrollHalfDown),
			"<C-u>": Plug(PlugScrollHalfUp),
			"<C-f>": Plug(PlugScrollPageDown),
			"<C-b>": Plug(PlugScrollPageUp),
			"zh":    Plug(PlugScrollLeft),
			"zl":    Plug(PlugScrollRight),
			"zH":    Plug(PlugScrollHalfLeft),
			"zL":    Plug(PlugScrollHalfRight),
			// vim's own zz puts the cursor on line n for a count, then the
			// app scrolls the line to the middle.
			"zz": "zz" + Plug(PlugCenterLine),
			"]i": Plug(PlugNextIcon),
			"[i": Plug(PlugPrevIcon),
		},
		vim.Visual: {
			"<CR>": OperatorDrag,
		},
	}
}

// With returns k overlaid with over. A mapping in over replaces one in k for
// the same keys, however either spells them.
func (k Keymap) With(over Keymap) Keymap {
	out := Keymap{}

	for _, layer := range []Keymap{k, over} {
		for mode, mappings := range layer {
			if out[mode] == nil {
				out[mode] = map[string]string{}
			}

			for from, to := range mappings {
				out[mode][vim.Notation(from)] = to
			}
		}
	}

	return out
}

// Apply maps k on the machine, over what it maps for the same keys. It leaves
// out <Esc>, since the machine maps keys after a count too, and 3<Esc> must
// still cancel.
func (k Keymap) Apply(machine *vim.Machine) {
	for mode, mappings := range k {
		for from, to := range mappings {
			if vim.Notation(from) == string(keyEscape) {
				continue
			}

			machine.Map(mode, from, to)
		}
	}
}

// Held returns the pending keys after key is typed following held in mode,
// meaning the keys that start a longer mapping, or none. Like the machine, it
// runs the longest mapping the keys start with (or the first key alone) and
// reprocesses the rest.
func (k Keymap) Held(mode vim.Mode, held []vim.Key, key vim.Key) []vim.Key {
	keys := append(slices.Clone(held), key)
	if k.starts(mode, keys) {
		return keys
	}

	ran := 1

	for from := range k[mode] {
		if lhs := vim.Keys(from); len(lhs) > ran && hasPrefix(keys, lhs) {
			ran = len(lhs)
		}
	}

	var rest []vim.Key
	for _, next := range keys[ran:] {
		rest = k.Held(mode, rest, next)
	}

	return rest
}

// Leads reports whether keys in mode are a mapping, or a prefix of one, whose
// right side satisfies match.
func (k Keymap) Leads(mode vim.Mode, keys []vim.Key, match func(to []vim.Key) bool) bool {
	for from, to := range k[mode] {
		if hasPrefix(vim.Keys(from), keys) && match(vim.Keys(to)) {
			return true
		}
	}

	return false
}

// Runs returns the keys a mapping of exactly keys runs in mode.
func (k Keymap) Runs(mode vim.Mode, keys []vim.Key) ([]vim.Key, bool) {
	for from, to := range k[mode] {
		if slices.Equal(vim.Keys(from), keys) {
			return vim.Keys(to), true
		}
	}

	return nil, false
}

// Chords returns the Ctrl chords used by the mappings, named as the event
// taps name them, such as Ctrl+J for <C-j>.
func (k Keymap) Chords() []string {
	var chords []string

	for _, mappings := range k {
		for from := range mappings {
			for _, key := range vim.Keys(from) {
				if letter, ok := ctrlLetter(key); ok {
					chords = append(chords, "Ctrl+"+strings.ToUpper(letter))
				}
			}
		}
	}

	slices.Sort(chords)

	return slices.Compact(chords)
}

// starts reports whether keys begin a longer mapping in mode.
func (k Keymap) starts(mode vim.Mode, keys []vim.Key) bool {
	for from := range k[mode] {
		if lhs := vim.Keys(from); len(lhs) > len(keys) && hasPrefix(lhs, keys) {
			return true
		}
	}

	return false
}

// hasPrefix reports whether keys begin with prefix.
func hasPrefix(keys, prefix []vim.Key) bool {
	return len(keys) >= len(prefix) && slices.Equal(keys[:len(prefix)], prefix)
}

// ctrlLetter returns the letter of a Ctrl chord such as <C-j>.
func ctrlLetter(key vim.Key) (string, bool) {
	s := string(key)
	if len(s) == len("<C-x>") && strings.HasPrefix(s, "<C-") && s[4] == '>' &&
		s[3] >= 'a' && s[3] <= 'z' {
		return s[3:4], true
	}

	return "", false
}

// CheckMapping returns why from can't map to runs, or nil. Typed keys must be
// ones the event taps name. Escape always cancels, so it maps only to <Nop> in
// normal mode, which stops it leaving vim mode. Every <Plug>(name) must be a
// Plugs command. Every <name> must be one vim knows, since vim reads an unknown
// one as characters, so <M-j> would map < then M.
func CheckMapping(mode vim.Mode, from, runs string) error {
	if mode == vim.Normal && vim.Notation(from) == string(keyEscape) &&
		vim.Notation(runs) == "<Nop>" {
		return nil
	}

	for _, side := range []string{from, runs} {
		if name, ok := unknownName(side); ok {
			return fmt.Errorf("%w: %s, write <lt> for a <", errNotAKey, name)
		}
	}

	keys := vim.Keys(from)
	if len(keys) == 0 {
		return errNoKeys
	}

	for _, key := range keys {
		if key == keyEscape {
			return errMapsEscape
		}

		if !typable(key) {
			return fmt.Errorf("%w: %s", errNotAKey, key)
		}
	}

	if runs == "" {
		return errMapsNothing
	}

	for _, key := range vim.Keys(runs) {
		name, ok := strings.CutPrefix(string(key), "<Plug>(")
		if !ok {
			continue
		}

		name = strings.TrimSuffix(name, ")")
		if !slices.Contains(Plugs, name) {
			return fmt.Errorf("%w: <Plug>(%s)", errNotACommand, name)
		}
	}

	return nil
}

var (
	errNoKeys      = errors.New("maps no keys")
	errMapsEscape  = errors.New("escape always cancels, so it can only map to <Nop> in normal mode")
	errMapsNothing = errors.New("maps to nothing, write <Nop> to make the keys do nothing")
	errNotAKey     = errors.New("not a key vim mode reads")
	errNotACommand = errors.New("not a command vim mode has")
)

// unknownName returns the first <name> in keys that vim doesn't read as one
// key, and so reads as < plus the characters plus >.
func unknownName(keys string) (string, bool) {
	parsed := vim.Keys(keys)

	for start, key := range parsed {
		if key != "<" {
			continue
		}

		for end := start + 1; end < len(parsed); end++ {
			char := parsed[end]
			if char == ">" && end > start+1 {
				var name strings.Builder
				for _, k := range parsed[start : end+1] {
					name.WriteString(string(k))
				}

				return name.String(), true
			}

			if utf8.RuneCountInString(string(char)) != 1 || char == "<" || char == " " ||
				char == ">" {
				break
			}
		}
	}

	return "", false
}

// typable reports whether Key can produce key from some tap key name.
func typable(key vim.Key) bool {
	if key == "<S-Tab>" || slices.Contains(slices.Collect(maps.Values(namedKeys)), key) {
		return true
	}

	if _, ok := ctrlLetter(key); ok {
		return true
	}

	return utf8.RuneCountInString(string(key)) == 1
}
