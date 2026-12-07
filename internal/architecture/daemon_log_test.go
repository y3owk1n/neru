package architecture_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
	"testing"
)

// visibleLogLevels are the zap logger methods at or above the default info
// threshold, which a default install writes to disk. Debug is opt in.
var visibleLogLevels = map[string]bool{
	"Info": true, "Warn": true, "Error": true,
	"DPanic": true, "Panic": true, "Fatal": true,
}

// contentFieldNames are zap field names for content AGENTS.md forbids logging
// (config values, shell command lines, their output). Matching is exact, so
// cmd_length and output_bytes pass.
var contentFieldNames = map[string]bool{
	"cmd": true, "command": true, "output": true, "value": true,
}

// Only the call site is read. A field built elsewhere and passed by variable
// slips through.
func TestNoSensitiveLogFields(t *testing.T) {
	var offenders []string

	fset := token.NewFileSet()
	inspected := 0

	for _, file := range goFiles(t) {
		parsed, parseErr := parser.ParseFile(fset, file.absPath, nil, 0)
		if parseErr != nil {
			t.Fatalf("ParseFile(%s) error = %v", file.relPath, parseErr)
		}

		ast.Inspect(parsed, func(node ast.Node) bool {
			call, isCall := node.(*ast.CallExpr)
			if !isCall {
				return true
			}

			selector, isSelector := call.Fun.(*ast.SelectorExpr)
			if !isSelector || !visibleLogLevels[selector.Sel.Name] {
				return true
			}

			names := zapFieldNames(call.Args)
			if len(names) == 0 {
				return true
			}

			inspected++

			for _, name := range names {
				if !contentFieldNames[name] {
					continue
				}

				offenders = append(offenders,
					fset.Position(call.Pos()).String()+"\t"+
						selector.Sel.Name+"("+strconv.Quote(name)+")")
			}

			return true
		})
	}

	assertWalkedAtLeast(t, "log calls above debug level", inspected, bulkWalkFloor)

	reportOffenders(t, offenders,
		"log call names the content itself rather than a fact about it; "+
			"log a length, a count or an exit code instead, and let the error "+
			"returned to the caller carry the detail")
}

// outputRedirectMarkers are how this repo routes the daemon's stdout and
// stderr: the two launchd plist keys and the macOS installer's detached launch.
var outputRedirectMarkers = []string{
	"StandardOutPath", "StandardErrorPath", "nohup",
}

// sharedTempPaths are directories any local user can write. A log there is
// readable by others and its name can be planted (macOS /tmp is 1777, unlike
// the per-user $TMPDIR).
var sharedTempPaths = []string{"/tmp/", "/var/tmp/"}

func TestNoSharedServiceLogPath(t *testing.T) {
	subjects := 0

	walkRepoFiles(t, findRepoRoot(t), func(file repoFile) {
		// This package's files mention the markers to describe the rule.
		if file.dir == architecturePackageDir {
			return
		}

		// Test files install no service, and one quotes the shared directory to
		// assert the plist avoids it.
		if strings.HasSuffix(file.name, "_test.go") {
			return
		}

		// The walk doesn't follow symlinks, and .claude/skills points at a
		// directory.
		info, statErr := os.Lstat(file.abs)
		if statErr != nil {
			t.Fatalf("Lstat(%s) error = %v", file.rel, statErr)
		}

		if !info.Mode().IsRegular() {
			return
		}

		content, readErr := os.ReadFile(file.abs)
		if readErr != nil {
			t.Fatalf("ReadFile(%s) error = %v", file.rel, readErr)
		}

		text := string(content)

		if !containsAny(text, outputRedirectMarkers) {
			return
		}

		subjects++

		for _, shared := range sharedTempPaths {
			if !strings.Contains(text, shared) {
				continue
			}

			t.Errorf(
				"%s decides where the daemon's output goes and names %s, which "+
					"every local user can read and plant a symlink in; use the "+
					"per-user log directory the logger already resolves",
				file.rel, shared,
			)
		}
	})

	assertWalkedAtLeast(t, "files redirecting daemon output", subjects, serviceDefinitionFloor)
}

// serviceDefinitionFloor is the fewest files expected to redirect the daemon's
// output. Four do today (the generated plist, the shipped template, the
// installer script and the home-manager module).
const serviceDefinitionFloor = 3

// containsAny reports whether text contains any of the needles.
func containsAny(text string, needles []string) bool {
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}

	return false
}

// zapFieldNames returns the field names of the zap.X("name", …) constructors
// among args.
func zapFieldNames(args []ast.Expr) []string {
	var names []string

	for _, arg := range args {
		call, isCall := arg.(*ast.CallExpr)
		if !isCall || len(call.Args) == 0 {
			continue
		}

		selector, isSelector := call.Fun.(*ast.SelectorExpr)
		if !isSelector {
			continue
		}

		pkg, isIdent := selector.X.(*ast.Ident)
		if !isIdent || pkg.Name != "zap" {
			continue
		}

		literal, isLiteral := call.Args[0].(*ast.BasicLit)
		if !isLiteral || literal.Kind != token.STRING {
			continue
		}

		name, unquoteErr := strconv.Unquote(literal.Value)
		if unquoteErr != nil {
			continue
		}

		names = append(names, name)
	}

	return names
}
