package supportref

import (
	"fmt"
	"strings"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/docsregion"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
	"github.com/y3owk1n/neru/v2/internal/domain/parity"
)

// Markers around the generated region. They include the command that writes
// it, so readers know hand edits get overwritten.
const (
	BeginMarker = "<!-- BEGIN GENERATED PLATFORM SUPPORT: edit the platform_support.go declarations, then run `just gensupportref` -->"
	EndMarker   = "<!-- END GENERATED PLATFORM SUPPORT -->"
)

// markers is the region this reference is published into.
var markers = docsregion.Markers{
	Begin: BeginMarker,
	End:   EndMarker,
	What:  "platform-support",
}

// Platform column marks, the same ones the capability matrix on that page
// uses.
const (
	supported = "✅"
	inert     = "❌"
)

// Declaration is every word Neru declares a platform column for, in the order
// the three vocabularies declare them. Everything that needs them joined (this
// page, the load-time warning) goes through here so they agree on scope.
func Declaration() parity.Declaration {
	return parity.Join(
		config.PlatformSupport(),
		modecmd.PlatformSupport(),
		action.PlatformSupport(),
	)
}

// Table renders every word whose platform column is narrower than every
// platform, one markdown row per reason.
//
// Words with the same column and note share a row. The note is the same text
// the load-time warning and `neru doctor` print.
func Table() string {
	var out strings.Builder

	out.WriteString("| Words |")

	for _, platform := range parity.AllPlatforms {
		fmt.Fprintf(&out, " %s |", heading(platform))
	}

	out.WriteString(" Why |\n| ---- |")

	for range parity.AllPlatforms {
		out.WriteString(" --- |")
	}

	out.WriteString(" --- |\n")

	for _, group := range Groups() {
		fmt.Fprintf(&out, "| %s |", cell(strings.Join(writtenNames(group), ", ")))

		for _, platform := range parity.AllPlatforms {
			fmt.Fprintf(&out, " %s |", mark(group[0].Platforms.Supports(platform)))
		}

		fmt.Fprintf(&out, " %s |\n", cell(group[0].Note))
	}

	return out.String()
}

// Groups partitions the narrow words by platform column and note, in the order
// each pair first appears in the declaration.
func Groups() []parity.Declaration {
	var groups []parity.Declaration

	index := map[string]int{}

	for _, word := range Declaration().Limited() {
		key := fmt.Sprint(word.Platforms) + "\x00" + word.Note

		position, seen := index[key]
		if !seen {
			position = len(groups)
			index[key] = position

			groups = append(groups, nil)
		}

		groups[position] = append(groups[position], word)
	}

	return groups
}

// writtenNames renders a group's words as the load-time warning names them,
// so a search for a warned word finds its row. Non-options get their kind
// appended.
func writtenNames(group parity.Declaration) []string {
	names := make([]string, 0, len(group))

	for _, word := range group {
		name := "`" + word.Written() + "`"
		if word.Kind != parity.KindOption {
			name += " (" + string(word.Kind) + ")"
		}

		names = append(names, name)
	}

	return names
}

// heading spells a platform the way the rest of the page does.
func heading(platform parity.Platform) string {
	switch platform {
	case parity.Darwin:
		return "macOS"
	case parity.Linux:
		return "Linux"
	case parity.Windows:
		return "Windows"
	}

	// Unreachable today. A new platform renders as its raw name so it stands out.
	return string(platform)
}

// mark renders one cell of the platform column.
func mark(supports bool) string {
	if supports {
		return supported
	}

	return inert
}

// Rewrite returns the document with its generated region rewritten, and
// reports a document that has no region to write into.
func Rewrite(document string) (string, error) {
	return markers.Rewrite(document, Table())
}

// Region returns what a document currently holds between the markers, for a
// reader reporting a page's contents back.
func Region(document string) (string, error) {
	return markers.Region(document)
}

// cell escapes pipes so a note can't split a markdown table cell.
func cell(text string) string {
	return strings.ReplaceAll(text, "|", `\|`)
}
