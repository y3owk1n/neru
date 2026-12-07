package element

import (
	"fmt"
	"runtime"
	"strings"
)

// vocabularySeparator splits a vocabulary prefix from a native role name, as
// in "atspi:page tab list". No native role name contains a colon.
const vocabularySeparator = ":"

// RoleDiagnosticKind classifies a problem found while resolving configured
// roles into native role names.
type RoleDiagnosticKind int

const (
	// RoleDiagnosticUnknownName marks a bare entry that is not a semantic role,
	// a typo or an unprefixed native name. Fatal.
	RoleDiagnosticUnknownName RoleDiagnosticKind = iota
	// RoleDiagnosticUnknownVocabulary marks an entry with an unknown prefix.
	// Fatal.
	RoleDiagnosticUnknownVocabulary
	// RoleDiagnosticForeignVocabulary marks a valid native entry for another
	// platform. Informational, since one config may be shared across machines.
	RoleDiagnosticForeignVocabulary
	// RoleDiagnosticNoNativeEquivalent marks a semantic role with no
	// counterpart on the running platform. Informational.
	RoleDiagnosticNoNativeEquivalent
)

// RoleDiagnostic describes one config entry that didn't resolve to a usable
// native role.
type RoleDiagnostic struct {
	// Entry is the configuration entry verbatim.
	Entry string
	// Kind classifies the problem.
	Kind RoleDiagnosticKind
	// Suggestion is a replacement entry, when one can be derived.
	Suggestion string
	// GOOS is the platform the entry was resolved against.
	GOOS string
}

// IsFatal reports whether the diagnostic rejects the config. Only malformed or
// unknown entries are fatal.
func (d RoleDiagnostic) IsFatal() bool {
	return d.Kind == RoleDiagnosticUnknownName || d.Kind == RoleDiagnosticUnknownVocabulary
}

// Message returns a human-readable explanation of the diagnostic.
func (d RoleDiagnostic) Message() string {
	switch d.Kind {
	case RoleDiagnosticUnknownName:
		if d.Suggestion != "" {
			return fmt.Sprintf("unknown role %q: use %q", d.Entry, d.Suggestion)
		}

		return fmt.Sprintf("unknown role %q", d.Entry)
	case RoleDiagnosticUnknownVocabulary:
		return fmt.Sprintf(
			"unknown role vocabulary in %q: expected a semantic role or one of %q, %q, %q",
			d.Entry, VocabularyAX, VocabularyATSPI, VocabularyUIA,
		)
	case RoleDiagnosticForeignVocabulary:
		return fmt.Sprintf("%q does not apply on %s and is ignored", d.Entry, d.GOOS)
	case RoleDiagnosticNoNativeEquivalent:
		return fmt.Sprintf("%q has no equivalent on %s and is ignored", d.Entry, d.GOOS)
	default:
		return fmt.Sprintf("invalid role %q", d.Entry)
	}
}

// ResolvedRoleEntry records how one config entry resolved. Also backs
// `neru roles` output.
type ResolvedRoleEntry struct {
	// Entry is the configuration entry verbatim.
	Entry string
	// Semantic is set when the entry named a semantic role.
	Semantic SemanticRole
	// Vocabulary is set when the entry carried a native vocabulary prefix.
	Vocabulary NativeVocabulary
	// Native lists the native role names the entry adds on this platform.
	// Empty when it doesn't apply here.
	Native []string
	// Diagnostic is set when the entry could not be fully resolved.
	Diagnostic *RoleDiagnostic
}

// RoleResolution is the outcome of resolving a configured role list.
type RoleResolution struct {
	// GOOS is the platform the entries were resolved against.
	GOOS string
	// Native is the deduplicated union of native role names, in entry order.
	Native []string
	// Entries records the per-entry outcome, in configuration order.
	Entries []ResolvedRoleEntry
	// Diagnostics lists every problem found, in configuration order.
	Diagnostics []RoleDiagnostic
}

// HasFatal reports whether any diagnostic should reject the configuration.
func (r RoleResolution) HasFatal() bool {
	for _, diagnostic := range r.Diagnostics {
		if diagnostic.IsFatal() {
			return true
		}
	}

	return false
}

// FatalMessages returns the messages of every fatal diagnostic.
func (r RoleResolution) FatalMessages() []string {
	var messages []string

	for _, diagnostic := range r.Diagnostics {
		if diagnostic.IsFatal() {
			messages = append(messages, diagnostic.Message())
		}
	}

	return messages
}

// IgnoredMessages returns the messages of every non-fatal diagnostic, the
// valid entries that don't apply on this platform.
func (r RoleResolution) IgnoredMessages() []string {
	var messages []string

	for _, diagnostic := range r.Diagnostics {
		if !diagnostic.IsFatal() {
			messages = append(messages, diagnostic.Message())
		}
	}

	return messages
}

// ResolveRoles expands configured role entries into native role names for
// goos. An entry is a semantic role ("button") or a prefixed native name
// ("atspi:page tab list"). Entries for other platforms resolve to nothing with
// an informational diagnostic. Blank entries are skipped.
func ResolveRoles(entries []string, goos string) RoleResolution {
	current, hasVocabulary := VocabularyForGOOS(goos)

	resolution := RoleResolution{GOOS: goos}
	seen := make(map[string]struct{}, len(entries))

	for _, raw := range entries {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}

		resolved := resolveRoleEntry(entry, current, hasVocabulary, goos)

		for _, native := range resolved.Native {
			if _, duplicate := seen[native]; duplicate {
				continue
			}

			seen[native] = struct{}{}

			resolution.Native = append(resolution.Native, native)
		}

		if resolved.Diagnostic != nil {
			resolution.Diagnostics = append(resolution.Diagnostics, *resolved.Diagnostic)
		}

		resolution.Entries = append(resolution.Entries, resolved)
	}

	return resolution
}

// ResolveRolesForCurrentPlatform resolves entries against the running platform.
func ResolveRolesForCurrentPlatform(entries []string) RoleResolution {
	return ResolveRoles(entries, runtime.GOOS)
}

// resolveRoleEntry resolves a single non-empty configuration entry.
func resolveRoleEntry(
	entry string,
	current NativeVocabulary,
	hasVocabulary bool,
	goos string,
) ResolvedRoleEntry {
	if vocab, native, prefixed := splitVocabularyEntry(entry); prefixed {
		return resolveNativeEntry(entry, vocab, native, current, hasVocabulary, goos)
	}

	return resolveSemanticEntry(entry, current, hasVocabulary, goos)
}

// splitVocabularyEntry splits a prefixed entry into vocabulary and native
// name. The bool reports whether there was a separator, even with an unknown
// prefix, so the caller reports it.
func splitVocabularyEntry(entry string) (NativeVocabulary, string, bool) {
	prefix, native, found := strings.Cut(entry, vocabularySeparator)
	if !found {
		return "", "", false
	}

	return NativeVocabulary(strings.TrimSpace(prefix)), strings.TrimSpace(native), true
}

// resolveNativeEntry resolves an entry that carried a vocabulary prefix.
func resolveNativeEntry(
	entry string,
	vocab NativeVocabulary,
	native string,
	current NativeVocabulary,
	hasVocabulary bool,
	goos string,
) ResolvedRoleEntry {
	resolved := ResolvedRoleEntry{Entry: entry, Vocabulary: vocab}

	if !knownVocabulary(vocab) || native == "" {
		resolved.Diagnostic = &RoleDiagnostic{
			Entry: entry,
			Kind:  RoleDiagnosticUnknownVocabulary,
			GOOS:  goos,
		}

		return resolved
	}

	if !hasVocabulary || vocab != current {
		resolved.Diagnostic = &RoleDiagnostic{
			Entry: entry,
			Kind:  RoleDiagnosticForeignVocabulary,
			GOOS:  goos,
		}

		return resolved
	}

	resolved.Native = []string{native}

	return resolved
}

// resolveSemanticEntry resolves a bare entry, which must name a semantic role.
func resolveSemanticEntry(
	entry string,
	current NativeVocabulary,
	hasVocabulary bool,
	goos string,
) ResolvedRoleEntry {
	semantic := SemanticRole(entry)

	mapping, ok := LookupSemantic(semantic)
	if !ok {
		return ResolvedRoleEntry{
			Entry: entry,
			Diagnostic: &RoleDiagnostic{
				Entry:      entry,
				Kind:       RoleDiagnosticUnknownName,
				Suggestion: suggestionForBareEntry(entry),
				GOOS:       goos,
			},
		}
	}

	resolved := ResolvedRoleEntry{Entry: entry, Semantic: semantic}

	if hasVocabulary {
		resolved.Native = mapping.Native(current)
	}

	if len(resolved.Native) == 0 {
		resolved.Diagnostic = &RoleDiagnostic{
			Entry: entry,
			Kind:  RoleDiagnosticNoNativeEquivalent,
			GOOS:  goos,
		}
	}

	return resolved
}

// knownVocabulary reports whether vocab is one of the native vocabularies.
func knownVocabulary(vocab NativeVocabulary) bool {
	switch vocab {
	case VocabularyAX, VocabularyATSPI, VocabularyUIA:
		return true
	default:
		return false
	}
}

// suggestionForBareEntry suggests the semantic role covering a bare native
// role name, as older configs wrote them.
func suggestionForBareEntry(entry string) string {
	for _, vocab := range []NativeVocabulary{VocabularyAX, VocabularyATSPI, VocabularyUIA} {
		semantic, ok := SemanticForNative(vocab, entry)
		if !ok {
			continue
		}

		return string(semantic)
	}

	return ""
}
