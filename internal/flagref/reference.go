package flagref

import (
	"fmt"
	"strings"

	"github.com/y3owk1n/neru/v2/internal/docsregion"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
)

// Markers around the generated region. They include the command that writes
// it, so a reader knows hand edits get overwritten.
const (
	BeginMarker = "<!-- BEGIN GENERATED MODE FLAGS: edit internal/domain/modecmd, then run `just genflagref` -->"
	EndMarker   = "<!-- END GENERATED MODE FLAGS -->"
)

// markers is the region this reference is published into.
var markers = docsregion.Markers{
	Begin: BeginMarker,
	End:   EndMarker,
	What:  "mode-flag",
}

// The sentences that say how each shape of flag is written.
const (
	valueNone       = "Takes no value."
	valueOne        = "Takes a value."
	valueRepeatable = "Takes a value, and can be repeated."
	valueUnknown    = "Takes an unknown shape of value."
)

// separator joins the modes that accept a flag.
const separator = " · "

// Table renders every mode flag as one entry, in vocabulary order. Each entry
// is a linkable heading, a line of facts (shorthand, value, modes) and the
// flag's help text. Entries, since a table of long descriptions is unreadable
// on a narrow screen.
func Table() string {
	var out strings.Builder

	for index, descriptor := range modecmd.All() {
		if index > 0 {
			out.WriteString("\n")
		}

		fmt.Fprintf(&out, "#### `%s`\n\n", descriptor.Name().Long())
		fmt.Fprintf(
			&out,
			"%s%s Modes: %s.\n\n",
			shorthand(descriptor),
			value(descriptor),
			modes(descriptor),
		)
		fmt.Fprintf(&out, "%s\n", sentence(descriptor.Usage()))
	}

	return out.String()
}

// Rewrite returns the document with its generated region rewritten, and
// reports a document that has no region. Text outside the markers is untouched.
func Rewrite(document string) (string, error) {
	return markers.Rewrite(document, Table())
}

// Region returns what a document currently holds between the markers.
func Region(document string) (string, error) {
	return markers.Region(document)
}

// shorthand returns the single-letter alias, or nothing when the flag has none.
func shorthand(descriptor modecmd.Descriptor) string {
	if descriptor.Short() == "" {
		return ""
	}

	return "Shorthand `-" + descriptor.Short() + "`. "
}

// value says whether the flag takes a value and whether it can repeat.
func value(descriptor modecmd.Descriptor) string {
	switch descriptor.Kind() {
	case modecmd.KindPresence:
		return valueNone
	case modecmd.KindValue:
		return valueOne
	case modecmd.KindList:
		return valueRepeatable
	}

	// Unreachable today. A new kind shows up in the document as unknown.
	return valueUnknown
}

// modes lists the modes that accept the flag, spelled as a user writes them.
func modes(descriptor modecmd.Descriptor) string {
	accepted := descriptor.AcceptedModes()

	names := make([]string, 0, len(accepted))
	for _, mode := range accepted {
		names = append(names, "`"+domain.ModeString(mode)+"`")
	}

	return strings.Join(names, separator)
}

// sentence adds the full stop help text leaves off.
func sentence(text string) string {
	return strings.TrimSuffix(text, ".") + "."
}
