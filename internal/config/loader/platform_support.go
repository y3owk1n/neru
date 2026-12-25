package loader

import (
	"fmt"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain/parity"
)

// listedInertWords is how many inert words a warning names before it just
// counts the rest. `neru doctor` lists them all.
const listedInertWords = 10

// warnInertWords adds one warning that lists the written settings that do
// nothing on platform, and returns those settings. It doesn't refuse because the
// file is often shared with macOS (ADR 0002, ADR 0013). platform is a parameter
// for tests that render other platforms' warnings.
func warnInertWords(
	warnings *config.Warnings,
	written config.Written,
	platform parity.Platform,
) parity.Declaration {
	inert := config.InertWords(written, platform)
	if len(inert) == 0 {
		return nil
	}

	warnings.Addf(
		"%d %s in this configuration %s nothing on %s and %s ignored: %s. "+
			"They load and the daemon runs. `neru doctor` lists each one and why",
		len(inert),
		plural(len(inert), "setting", "settings"),
		plural(len(inert), "does", "do"),
		platform,
		plural(len(inert), "is", "are"),
		listInert(inert),
	)

	return inert
}

// warnBackendInert adds one warning that lists the written settings the
// current display backend can't honor, and returns those settings. The warning
// quotes the first setting's note for all of them.
func warnBackendInert(warnings *config.Warnings, inert parity.Declaration) parity.Declaration {
	if len(inert) == 0 {
		return nil
	}

	warnings.Addf(
		"%d %s in this configuration %s nothing here and %s ignored: %s, because %s. "+
			"They load and the daemon runs",
		len(inert),
		plural(len(inert), "setting", "settings"),
		plural(len(inert), "does", "do"),
		plural(len(inert), "is", "are"),
		listInert(inert),
		inert[0].Note,
	)

	return inert
}

// listInert joins the names of the findings. Past listedInertWords it gives a
// count of the rest.
func listInert(inert parity.Declaration) string {
	names := inert.Names()
	if len(names) <= listedInertWords {
		return strings.Join(names, ", ")
	}

	return fmt.Sprintf(
		"%s and %d more",
		strings.Join(names[:listedInertWords], ", "),
		len(names)-listedInertWords,
	)
}

// plural picks the singular or plural word for count.
func plural(count int, one, many string) string {
	if count == 1 {
		return one
	}

	return many
}

// writtenConfiguration collects the TOML paths and step strings in the user's
// config and override files. It reads the files, since the merged config can't
// tell a default from a typed line.
func writtenConfiguration(raw map[string]any, overridePath string) config.Written {
	written := config.Written{Options: make(map[string]string)}

	collectWritten(raw, "", &written)

	if overridePath != "" {
		var overrideRaw map[string]any

		// Ignore parse errors. applyOverrideFile reports them.
		_, decodeErr := toml.DecodeFile(overridePath, &overrideRaw)
		if decodeErr == nil {
			collectWritten(overrideRaw, "", &written)
		}
	}

	return written
}

// collectWritten walks a decoded TOML tree and records each key path and each
// string. Taking all strings avoids copying the binding walk's list of tables.
// Strings that aren't steps match nothing.
func collectWritten(node map[string]any, prefix string, into *config.Written) {
	for key, value := range node {
		path := key
		if prefix != "" {
			path = prefix + "." + key
		}

		switch typed := value.(type) {
		case map[string]any:
			into.Options[path] = ""

			collectWritten(typed, path, into)
		case []map[string]any:
			into.Options[path] = ""

			for _, entry := range typed {
				collectWritten(entry, path, into)
			}
		case []any:
			into.Options[path] = ""

			for _, entry := range typed {
				switch element := entry.(type) {
				case map[string]any:
					collectWritten(element, path, into)
				case string:
					into.Steps = append(into.Steps, element)
				}
			}
		case string:
			into.Options[path] = typed
			into.Steps = append(into.Steps, typed)
		default:
			into.Options[path] = ""
		}
	}
}
