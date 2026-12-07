package architecture_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// compositorIdentityEnv are the variables that say which desktop or
// compositor family the session is. Only the detector may read them
// (internal/adapter/platform/AGENTS.md). Four are unread today and listed so a
// new detector can't use them either.
//
// Left out on purpose:
//
//   - WAYLAND_DISPLAY, DISPLAY: read to check there is something to connect
//     to. They say nothing about which compositor runs.
//   - SWAYSOCK, NIRI_SOCKET, HYPRLAND_INSTANCE_SIGNATURE: allowed by
//     compositor_socket_test.go once the session is known to be wlroots.
var compositorIdentityEnv = []string{
	"XDG_CURRENT_DESKTOP",
	"XDG_SESSION_TYPE",
	"XDG_SESSION_DESKTOP",
	"DESKTOP_SESSION",
	"GDMSESSION",
}

// compositorDetectorFile is where internal/adapter/platform/AGENTS.md says the
// live compositor is detected.
const compositorDetectorFile = "internal/adapter/platform/backend_linux.go"

// compositorIdentityEchoes maps each file that mentions one of these
// variables but decides nothing from it to why that's allowed.
// TestCompositorIdentityEchoes keeps the list from going stale.
var compositorIdentityEchoes = map[string]string{
	"internal/adapter/platform/factory_messages_linux.go": "quotes the value back " +
		"to the user in the unsupported-compositor error, after the detector has " +
		"already read it and decided; it branches on nothing",
}

// A second reader of XDG_SESSION_TYPE once ran the X11 adapter while
// `neru info` reported wayland.
func TestCompositorFamilyOnePlace(t *testing.T) {
	reads := compositorIdentityReads(t)

	if len(reads[compositorDetectorFile]) == 0 {
		t.Fatalf(
			"%s reads none of %v; either the detector moved and this guardrail "+
				"now names the wrong file, or the match is broken and every check "+
				"below would pass vacuously",
			compositorDetectorFile, compositorIdentityEnv,
		)
	}

	for file, variables := range reads {
		if file == compositorDetectorFile {
			continue
		}

		if _, echoes := compositorIdentityEchoes[file]; echoes {
			continue
		}

		t.Errorf(
			"%s reads %s; the compositor family is decided in %s and nowhere else, "+
				"so ask platform.DetectLinuxBackend for it "+
				"(internal/adapter/platform/AGENTS.md: never probe the compositor elsewhere)",
			file, strings.Join(variables, ", "), compositorDetectorFile,
		)
	}
}

func TestCompositorIdentityEchoes(t *testing.T) {
	reads := compositorIdentityReads(t)

	for file, reason := range compositorIdentityEchoes {
		if len(reads[file]) > 0 {
			continue
		}

		t.Errorf(
			"compositorIdentityEchoes names %s, which reads none of %v; drop the "+
				"entry (%s)",
			file, compositorIdentityEnv, reason,
		)
	}
}

// compositorIdentityReads returns, per non-test Go file, the compositor
// identity variables it names.
func compositorIdentityReads(t *testing.T) map[string][]string {
	t.Helper()

	return envNameReads(t, compositorIdentityEnv)
}

// envNameReads returns, per non-test Go file, which of names it uses as a
// whole string literal. Error text like "XDG_CURRENT_DESKTOP=%q" doesn't
// count. compositor_socket_test.go uses it too.
func envNameReads(t *testing.T, names []string) map[string][]string {
	t.Helper()

	repoRoot := findRepoRoot(t)
	fileSet := token.NewFileSet()
	reads := map[string][]string{}
	checked := 0

	walkRepoFiles(t, repoRoot, func(file repoFile) {
		if filepath.Ext(file.name) != goExt || strings.HasSuffix(file.name, "_test.go") {
			return
		}

		parsed, parseErr := parser.ParseFile(fileSet, file.abs, nil, 0)
		if parseErr != nil {
			t.Fatalf("ParseFile(%s) error = %v", file.rel, parseErr)
		}

		checked++

		ast.Inspect(parsed, func(node ast.Node) bool {
			literal, isLiteral := node.(*ast.BasicLit)
			if !isLiteral || literal.Kind != token.STRING {
				return true
			}

			value, unquoteErr := strconv.Unquote(literal.Value)
			if unquoteErr != nil || !slices.Contains(names, value) {
				return true
			}

			if !slices.Contains(reads[file.rel], value) {
				reads[file.rel] = append(reads[file.rel], value)
			}

			return true
		})
	})

	assertWalkedAtLeast(t, "Go files that could read the environment", checked, bulkWalkFloor)

	for _, variables := range reads {
		slices.Sort(variables)
	}

	return reads
}
