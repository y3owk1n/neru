package architecture_test

import (
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// darwinBridgeDir is the darwin bridge directory, as the shared walker spells
// it. cgo_includes_test.go resolves includes against the same directory.
const darwinBridgeDir = bridgePackageDirPrefix + "darwin"

const (
	// nativeHeaderExt is the extension of a subsystem header, the bridge
	// interface per ADR 0009.
	nativeHeaderExt = ".h"

	// darwinSourceInfix is the platform token in a bridge .m file name. It is
	// not part of the subsystem name.
	darwinSourceInfix = "_darwin"
)

// darwinBridgeFileFloor is the fewest native files the darwin bridge holds.
// There are 35 today. Fewer than 15 means the walk broke.
const darwinBridgeFileFloor = 15

// darwinEntryPointFloor is the fewest non-static Neru* entry points the bridge
// defines (131 today). A scanner that stopped matching would otherwise pass
// while reading none.
const darwinEntryPointFloor = 60

// darwinSubsystemHeaderExemptions maps bridge .m files whose name doesn't
// derive their subsystem header to the header that declares their entry
// points. The list can only shrink.
var darwinSubsystemHeaderExemptions = map[string]string{
	// The monitor select panels draw into the overlay windows, so they belong
	// to the overlay subsystem. Both entry points are declared in overlay.h.
	"monitor_select_overlay_darwin.m": "overlay.h",
}

// darwinEntryPointRule is the rule a failure states, with the docs behind it.
// See ADR 0009 and ADR 0011.
const darwinEntryPointRule = "declare every non-static Neru* entry point in its own " +
	"subsystem's header, not in the calling .m, a cgo preamble or another " +
	"subsystem's header (internal/adapter/platform/darwin/AGENTS.md, " +
	"docs/adr/0009-a-bridge-interface-is-its-headers.md)"

// A missing prototype already fails the build (clang 16+ and cgo). One in the
// wrong file compiles, and that is what this catches.
func TestDarwinEntryPoints_Declared(t *testing.T) {
	t.Parallel()

	bridge := readDarwinBridge(t)

	problems, entryPoints := darwinEntryPointProblems(bridge)

	reportOffenders(t, problems, "prototype of a darwin bridge entry point is not "+
		"in its subsystem's header")

	assertWalkedAtLeast(
		t,
		"non-static Neru* entry points in the darwin bridge",
		entryPoints,
		darwinEntryPointFloor,
	)
}

func TestDarwinEntryPoints_Exemptions(t *testing.T) {
	t.Parallel()

	bridge := readDarwinBridge(t)

	for sourceName, headerName := range darwinSubsystemHeaderExemptions {
		if _, present := bridge[sourceName]; !present {
			t.Errorf(
				"%s is exempt but the darwin bridge holds no such file; drop the entry",
				sourceName,
			)

			continue
		}

		if _, present := bridge[headerName]; !present {
			t.Errorf(
				"%s is exempt to %s, which the darwin bridge does not hold; name the "+
					"header its entry points are declared in",
				sourceName, headerName,
			)

			continue
		}

		if derived, found := bridge.derivedSubsystemHeader(sourceName); found {
			t.Errorf(
				"%s is exempt to %s, but its name now derives %s; drop the entry and "+
					"let the subsystem be derived",
				sourceName, headerName, derived,
			)
		}

		assertExemptHeaderStillDeclares(t, bridge, sourceName, headerName)
	}
}

// assertExemptHeaderStillDeclares fails when an exemption's header declares
// none of the entry points the exempt file defines.
func assertExemptHeaderStillDeclares(
	t *testing.T,
	bridge darwinBridge,
	sourceName, headerName string,
) {
	t.Helper()

	declared := bridge.declarations(headerName)

	for _, entryPoint := range bridge.entryPoints(sourceName) {
		if declared[entryPoint] {
			return
		}
	}

	t.Errorf(
		"%s is exempt to %s, which declares none of its entry points; the exemption "+
			"points a whole file at a header that publishes something else",
		sourceName, headerName,
	)
}

// darwinBridge is the darwin bridge's native source, keyed by file base name.
type darwinBridge map[string]string

// definesNativeSymbols reports whether a bridge file defines symbols. It reuses
// compiledNativeExtensions (cgo_includes_test.go) so both guardrails agree on
// which files compile.
func definesNativeSymbols(name string) bool {
	return compiledNativeExtensions[filepath.Ext(name)]
}

// readDarwinBridge reads the darwin bridge's definitions and headers,
// subdirectories included. Two files sharing a base name fail, since that is
// the map key.
func readDarwinBridge(t *testing.T) darwinBridge {
	t.Helper()

	bridge := darwinBridge{}

	walkRepoFiles(t, findRepoRoot(t), func(file repoFile) {
		if file.dir != darwinBridgeDir &&
			!strings.HasPrefix(file.dir, darwinBridgeDir+"/") {
			return
		}

		if !definesNativeSymbols(file.name) &&
			!strings.HasSuffix(file.name, nativeHeaderExt) {
			return
		}

		if _, taken := bridge[file.name]; taken {
			t.Fatalf(
				"the darwin bridge holds two files named %s; this pin pairs a "+
					"definition with its header by base name and cannot say which is which",
				file.name,
			)
		}

		bridge[file.name] = readNativeSource(t, file.rel)
	})

	assertWalkedAtLeast(
		t,
		"native files in the darwin bridge",
		len(bridge),
		darwinBridgeFileFloor,
	)

	return bridge
}

// darwinEntryPointProblems reports every entry point whose prototype is not in
// its subsystem's header, and how many entry points it checked. The count
// feeds the floor.
func darwinEntryPointProblems(bridge darwinBridge) ([]string, int) {
	var problems []string

	entryPoints := 0

	for _, sourceName := range slices.Sorted(maps.Keys(bridge)) {
		if !definesNativeSymbols(sourceName) {
			continue
		}

		defined := bridge.entryPoints(sourceName)
		entryPoints += len(defined)

		if len(defined) == 0 {
			continue
		}

		headerName, found := bridge.subsystemHeader(sourceName)
		if !found {
			problems = append(problems, fmt.Sprintf(
				"%s\tdefines %d entry point(s) (%s) and the bridge holds no header for "+
					"its subsystem; %s",
				bridgePath(sourceName), len(defined), strings.Join(defined, ", "),
				darwinEntryPointRule,
			))

			continue
		}

		declared := bridge.declarations(headerName)

		for _, entryPoint := range defined {
			if declared[entryPoint] {
				continue
			}

			problems = append(problems, fmt.Sprintf(
				"%s\tdefines %s and %s does not declare it; %s",
				bridgePath(sourceName), entryPoint, headerName, darwinEntryPointRule,
			))
		}
	}

	return problems, entryPoints
}

// bridgePath returns a bridge file's path relative to the repo root.
func bridgePath(name string) string {
	return darwinBridgeDir + "/" + name
}

// entryPoints returns the non-static Neru* functions the named file defines, in
// source order.
func (bridge darwinBridge) entryPoints(sourceName string) []string {
	var defined []string

	for _, signature := range nativeSignatures(bridge[sourceName]) {
		if signature.defines && !signature.static {
			defined = append(defined, signature.name)
		}
	}

	return defined
}

// declarations returns the Neru* functions the named header declares.
func (bridge darwinBridge) declarations(headerName string) map[string]bool {
	declared := map[string]bool{}

	for _, signature := range nativeSignatures(bridge[headerName]) {
		if !signature.defines {
			declared[signature.name] = true
		}
	}

	return declared
}

// subsystemHeader returns the header a .m publishes its entry points through.
func (bridge darwinBridge) subsystemHeader(sourceName string) (string, bool) {
	if exempt, isExempt := darwinSubsystemHeaderExemptions[sourceName]; isExempt {
		return exempt, true
	}

	return bridge.derivedSubsystemHeader(sourceName)
}

// derivedSubsystemHeader finds a .m file's subsystem header from its name. It
// drops the platform token, then trailing `_word` parts until a header exists
// (longest match wins). accessibility_element_darwin.m maps to accessibility.h.
func (bridge darwinBridge) derivedSubsystemHeader(sourceName string) (string, bool) {
	stem := strings.TrimSuffix(
		strings.TrimSuffix(sourceName, filepath.Ext(sourceName)),
		darwinSourceInfix,
	)

	for stem != "" {
		if _, found := bridge[stem+nativeHeaderExt]; found {
			return stem + nativeHeaderExt, true
		}

		cut := strings.LastIndex(stem, "_")
		if cut < 0 {
			break
		}

		stem = stem[:cut]
	}

	return "", false
}

// nativeSignature is one Neru* function in a native source.
type nativeSignature struct {
	name string

	// defines is true when a body follows. A call statement reads as a
	// prototype, which is harmless since only headers are asked for
	// declarations.
	defines bool

	// static is true for a file-local definition, which needs no prototype.
	static bool
}

// nativeEntryPointOpening matches a Neru* name and the parenthesis opening its
// parameter list. The leading word boundary skips names like
// _NeruEnableCursorInBackground.
var nativeEntryPointOpening = regexp.MustCompile(`\bNeru[A-Za-z0-9_]*[ \t\r\n]*\(`)

// nativeStaticSpecifier matches the keyword that makes a definition file-local.
var nativeStaticSpecifier = regexp.MustCompile(`\bstatic\b`)

// nativeSignatures reads every Neru* signature in a native source.
//
// It reads raw text with comments and literals stripped, so it can't see
// inactive #if blocks. A `{` after the parameter list is a definition, a `;`
// is a prototype, and anything else (a call) is skipped. A prototype with a
// trailing attribute (API_AVAILABLE) reads as undeclared and fails loudly.
func nativeSignatures(source string) []nativeSignature {
	readable := stripNativeCommentsAndLiterals(source)

	var signatures []nativeSignature

	for _, span := range nativeEntryPointOpening.FindAllStringIndex(readable, -1) {
		openParen := span[1] - 1

		closeParen := balancedParenEnd(readable, openParen)
		if closeParen < 0 {
			continue
		}

		rest := strings.TrimLeft(readable[closeParen+1:], " \t\r\n")

		defines := strings.HasPrefix(rest, "{")
		if !defines && !strings.HasPrefix(rest, ";") {
			continue
		}

		signatures = append(signatures, nativeSignature{
			name:    strings.TrimRight(readable[span[0]:openParen], " \t\r\n"),
			defines: defines,
			static:  hasStaticSpecifier(readable, span[0]),
		})
	}

	return signatures
}

// hasStaticSpecifier reports whether the specifiers before the signature at
// nameStart include `static`. Specifiers run back to the previous `;`, `{` or
// `}`, so line wrapping doesn't matter.
func hasStaticSpecifier(readable string, nameStart int) bool {
	boundary := strings.LastIndexAny(readable[:nameStart], ";{}")

	return nativeStaticSpecifier.MatchString(readable[boundary+1 : nameStart])
}

// balancedParenEnd returns the index of the parenthesis closing the one at
// openParen, or -1 when the source has none.
func balancedParenEnd(readable string, openParen int) int {
	depth := 0

	for index := openParen; index < len(readable); index++ {
		switch readable[index] {
		case '(':
			depth++
		case ')':
			depth--

			if depth == 0 {
				return index
			}
		}
	}

	return -1
}

// stripNativeCommentsAndLiterals blanks comments and string and character
// literals in C or Objective-C source, keeping offsets. A prototype in a
// comment must not count, and a parenthesis in a literal must not unbalance a
// parameter list.
func stripNativeCommentsAndLiterals(source string) string {
	var stripped strings.Builder

	for index := 0; index < len(source); index++ {
		switch {
		case strings.HasPrefix(source[index:], "//"):
			index = skipPast(source, index, "\n") - 1
		case strings.HasPrefix(source[index:], "/*"):
			index = skipPast(source, index+2, "*/") - 1
		case source[index] == '"' || source[index] == '\'':
			stripped.WriteByte(source[index])
			index = skipLiteral(source, index)
			stripped.WriteByte(source[index])
		default:
			stripped.WriteByte(source[index])
		}
	}

	return stripped.String()
}

// skipPast returns the index just past the next occurrence of end at or after
// from, or the length of the source when there is none.
func skipPast(source string, from int, end string) int {
	offset := strings.Index(source[from:], end)
	if offset < 0 {
		return len(source)
	}

	return from + offset + len(end)
}

// skipLiteral returns the index of the quote closing the one at openQuote,
// honoring backslash escapes, or the last index when the literal never closes.
func skipLiteral(source string, openQuote int) int {
	for index := openQuote + 1; index < len(source); index++ {
		switch source[index] {
		case '\\':
			index++
		case source[openQuote]:
			return index
		}
	}

	return len(source) - 1
}
