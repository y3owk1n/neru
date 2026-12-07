package parity

import (
	"runtime"
	"slices"
)

// Platform is one OS Neru is built for, spelled as GOOS.
type Platform string

const (
	// Darwin is macOS, the reference implementation.
	Darwin Platform = "darwin"
	// Linux is every supported Linux backend.
	Linux Platform = "linux"
	// Windows is Win32.
	Windows Platform = "windows"
)

// AllPlatforms is every platform, in the order columns are read and rendered.
var AllPlatforms = Platforms{Darwin, Linux, Windows}

// Current is the platform this binary runs on, or false for a build outside
// the three above (the CGO-less `other` slot), which has no column.
func Current() (Platform, bool) {
	return PlatformFor(runtime.GOOS)
}

// PlatformFor maps a GOOS to a platform, or false when it has no column.
func PlatformFor(goos string) (Platform, bool) {
	candidate := Platform(goos)
	if slices.Contains(AllPlatforms, candidate) {
		return candidate, true
	}

	return "", false
}

// Platforms is the platform column, the set a word does something on.
type Platforms []Platform

// Supports reports whether a word declared with this column does something on
// the given platform.
func (p Platforms) Supports(target Platform) bool {
	return slices.Contains(p, target)
}

// Everywhere reports whether the column lists all platforms.
func (p Platforms) Everywhere() bool {
	for _, platform := range AllPlatforms {
		if !p.Supports(platform) {
			return false
		}
	}

	return true
}

// Kind is the family a word belongs to, and part of its identity. `strategy`
// as an option and as a mode flag are two words.
type Kind string

const (
	// KindOption is a key in config.toml, written as its full TOML path.
	KindOption Kind = "option"
	// KindModeFlag is a flag on a mode command, written without its dashes.
	KindModeFlag Kind = "mode flag"
	// KindAction is an action name, as a binding or `neru action` writes it.
	KindAction Kind = "action"
)

// Word is one writable name with the platforms it does something on. Value is
// set when the declaration is for one value of the name, so `hints.strategy`
// and `hints.strategy = vision` are declared separately.
type Word struct {
	Kind      Kind
	Name      string
	Value     string
	Platforms Platforms
	// Note says why the column is narrow, empty when supported everywhere.
	// Users read it in warnings and the docs table, so describe the gap in
	// plain words.
	Note string
}

// Written renders the word as a person writes it: a TOML path, a `--flag` or
// an action name, with the value when there is one.
func (w Word) Written() string {
	switch w.Kind {
	case KindModeFlag:
		if w.Value != "" {
			return "--" + w.Name + "=" + w.Value
		}

		return "--" + w.Name
	case KindOption:
		if w.Value != "" {
			return w.Name + " = " + w.Value
		}

		return w.Name
	case KindAction:
		return w.Name
	}

	return w.Name
}

// Declaration is a set of words with their platform column, in the order they
// are declared.
type Declaration []Word

// Everywhere declares words supported on every platform. Full support is
// declared explicitly so a forgotten column stands out.
func Everywhere(kind Kind, names ...string) Declaration {
	declaration := make(Declaration, 0, len(names))

	for _, name := range names {
		declaration = append(declaration, Word{
			Kind:      kind,
			Name:      name,
			Platforms: slices.Clone(AllPlatforms),
		})
	}

	return declaration
}

// On declares words supported only on the given platforms, with the note that
// says why.
func On(kind Kind, platforms Platforms, note string, names ...string) Declaration {
	declaration := make(Declaration, 0, len(names))

	for _, name := range names {
		declaration = append(declaration, Word{
			Kind:      kind,
			Name:      name,
			Platforms: slices.Clone(platforms),
			Note:      note,
		})
	}

	return declaration
}

// ValueOn declares one value of a word as supported only on the given
// platforms. Declare the word itself separately.
func ValueOn(
	kind Kind,
	platforms Platforms,
	note, value string,
	names ...string,
) Declaration {
	declaration := On(kind, platforms, note, names...)
	for index := range declaration {
		declaration[index].Value = value
	}

	return declaration
}

// Join concatenates declarations, so a table can be built in sections.
func Join(declarations ...Declaration) Declaration {
	var joined Declaration

	for _, declaration := range declarations {
		joined = append(joined, declaration...)
	}

	return joined
}

// Lookup finds a word by kind, name and value. The bool is false for an
// undeclared word.
func (d Declaration) Lookup(kind Kind, name, value string) (Word, bool) {
	for _, word := range d {
		if word.Kind == kind && word.Name == name && word.Value == value {
			return word, true
		}
	}

	return Word{}, false
}

// Limited returns the words not supported everywhere, in declaration order.
// This is the published table.
func (d Declaration) Limited() Declaration {
	var limited Declaration

	for _, word := range d {
		if !word.Platforms.Everywhere() {
			limited = append(limited, word)
		}
	}

	return limited
}

// InertOn returns the words that do nothing on the given platform.
func (d Declaration) InertOn(target Platform) Declaration {
	var inert Declaration

	for _, word := range d {
		if !word.Platforms.Supports(target) {
			inert = append(inert, word)
		}
	}

	return inert
}

// Names returns the written form of every word, in declaration order.
func (d Declaration) Names() []string {
	names := make([]string, 0, len(d))

	for _, word := range d {
		names = append(names, word.Written())
	}

	return names
}
