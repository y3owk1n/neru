package modecmd

import (
	"strings"

	"github.com/y3owk1n/neru/v2/internal/domain"
)

// Messages about the command's overall shape.
const (
	msgUnknownFlag       = "unknown flag: "
	msgUnexpectedArg     = "unexpected argument: "
	msgDoesNotAcceptVerb = " does not accept "
)

// Parse reads a mode command's arguments into an activation and validates it.
// A leading repeat of the mode name, as the CLI sends, is dropped. [Validate]
// is exported for callers that build an activation from typed flags.
func Parse(mode domain.Mode, args []string) (Activation, error) {
	activation, unsupported, err := read(mode, args)
	if err != nil {
		return Activation{}, err
	}

	if len(unsupported) > 0 {
		return Activation{}, notAccepted(mode, unsupported[0])
	}

	err = Validate(activation)
	if err != nil {
		return Activation{}, err
	}

	return activation, nil
}

// read parses the arguments and returns every flag the mode doesn't accept,
// so [Diagnose] can report them all. [Parse] refuses the first.
func read(mode domain.Mode, args []string) (Activation, []Flag, error) {
	activation := Activation{Mode: mode}
	rest := withoutModeName(mode, args)

	var unsupported []Flag

	for index := 0; index < len(rest); index++ {
		arg := rest[index]

		descriptor, known := match(arg)

		switch {
		case known && !descriptor.AcceptedBy(mode):
			// Skip its value too, or it would be read as the positional action.
			unsupported = append(unsupported, descriptor.name)
			index += skipped(descriptor, rest, index)

		case known:
			consumed, err := apply(descriptor, &activation, rest, index)
			if err != nil {
				return Activation{}, nil, err
			}

			index += consumed

		case looksLikeAFlag(arg):
			return Activation{}, nil, invalid(msgUnknownFlag + arg)

		case mode == domain.ModeCustom && activation.Name == "":
			// A custom activation's first bare word is the declared mode. It
			// takes no action.
			activation.Name = arg

		case activation.Action == nil && accepts(FlagAction, mode):
			// Positional action, as in "hints left_click".
			positional := arg
			activation.Action = &positional

		default:
			return Activation{}, nil, invalid(msgUnexpectedArg + arg)
		}
	}

	return activation, unsupported, nil
}

// apply reads the flag positioned at index into the activation and reports how
// many further arguments it consumed.
func apply(
	descriptor Descriptor,
	activation *Activation,
	args []string,
	index int,
) (int, error) {
	if !descriptor.TakesValue() {
		// Pass an attached value through so the flag refuses it. Otherwise
		// "--toggle=false" would toggle.
		_, attached, _ := strings.Cut(args[index], "=")

		return 0, descriptor.set(activation, attached)
	}

	value, consumed, err := valueAt(descriptor, args, index)
	if err != nil {
		return 0, err
	}

	return consumed, descriptor.set(activation, value)
}

// valueAt reads the value of the flag at index, written "--flag=value" or
// "--flag value", and reports whether it consumed the next argument.
func valueAt(descriptor Descriptor, args []string, index int) (string, int, error) {
	if _, after, attached := strings.Cut(args[index], "="); attached {
		return after, 0, nil
	}

	if index+1 >= len(args) {
		return "", 0, invalid(descriptor.valueMessage)
	}

	return args[index+1], 1, nil
}

// skipped reports how many arguments an unaccepted flag's value takes, read
// the same way apply would. Another flag is never its value, so "--search" in
// "grid --strategy --search" isn't swallowed.
func skipped(descriptor Descriptor, args []string, index int) int {
	if !descriptor.TakesValue() {
		return 0
	}

	_, consumed, err := valueAt(descriptor, args, index)
	if err != nil || consumed == 0 {
		return 0
	}

	if _, isAFlag := match(args[index+consumed]); isAFlag {
		return 0
	}

	return consumed
}

// withoutModeName drops a leading repeat of the mode name. The CLI sends
// ["grid", "--action", "left_click"], a binding doesn't.
func withoutModeName(mode domain.Mode, args []string) []string {
	if len(args) > 0 && args[0] == domain.ModeString(mode) {
		return args[1:]
	}

	return args
}

// match returns the descriptor for an argument, in any spelling.
func match(arg string) (Descriptor, bool) {
	for _, descriptor := range descriptors {
		if descriptor.Match(arg) {
			return descriptor, true
		}
	}

	return Descriptor{}, false
}

// looksLikeAFlag reports whether an argument starts with a dash. No action
// name does.
func looksLikeAFlag(arg string) bool {
	return strings.HasPrefix(arg, "-")
}

// accepts reports whether a mode accepts a flag.
func accepts(name Flag, mode domain.Mode) bool {
	descriptor, known := Lookup(name)

	return known && descriptor.AcceptedBy(mode)
}

// notAccepted builds the refusal for a flag the mode doesn't accept.
func notAccepted(mode domain.Mode, name Flag) error {
	return invalid(domain.ModeString(mode) + msgDoesNotAcceptVerb + name.Long())
}
