package architecture_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"testing"
)

// subgridKeyNames are the two names of the subgrid key set: the config option
// and the overlay backend field.
var subgridKeyNames = map[string]bool{
	"SublayerKeys": true,
	"sublayerKeys": true,
}

// subgridKeyDeciders are the two packages allowed to decide a blank key set.
// internal/config resolves and validates it (ResolveSublayerKeys), and
// internal/domain/grid caps and cases it (SubgridKeys). Matched exactly, so
// internal/config/loader isn't exempt.
var subgridKeyDeciders = []string{
	"internal/config",
	"internal/domain/grid",
}

// subgridKeyReaderFloor is the fewest functions outside subgridKeyDeciders
// the test expects to find reading the key set. Eleven do today.
const subgridKeyReaderFloor = 6

// TestSubgridKeySetOnce keeps the drawn keys and the accepted keys
// the same (#1269). It fails on a blank check of the key set outside
// subgridKeyDeciders. Consumers pass the resolved value on.
func TestSubgridKeySetOnce(t *testing.T) {
	fileSet := token.NewFileSet()
	readers := 0

	for _, file := range goFiles(t) {
		if decidesSubgridKeys(file.dir) {
			continue
		}

		parsed, parseErr := parser.ParseFile(
			fileSet,
			file.absPath,
			nil,
			parser.SkipObjectResolution,
		)
		if parseErr != nil {
			t.Fatalf("ParseFile(%s) error = %v", file.relPath, parseErr)
		}

		for _, decl := range parsed.Decls {
			funcDecl, isFunc := decl.(*ast.FuncDecl)
			if !isFunc || funcDecl.Body == nil || !namesAnyOf(funcDecl.Body, subgridKeyNames) {
				continue
			}

			readers++

			if !testsSubgridKeysForBlank(funcDecl.Body) {
				continue
			}

			t.Errorf(
				"%s: %s tests the subgrid key set for blank; "+
					"the blank case is answered once, by config.ResolveSublayerKeys, "+
					"and the keys are capped and cased once, by grid.SubgridKeys — "+
					"a second answer here is a subgrid that draws one key set and "+
					"accepts another",
				file.relPath, funcDecl.Name.Name,
			)
		}
	}

	// Catches a rename of the option or the field.
	assertWalkedAtLeast(
		t,
		"functions outside the deciders that read the subgrid key set",
		readers,
		subgridKeyReaderFloor,
	)
}

// subgridKeyCarriers are the managers that cache the key set in their draw
// surface (the macOS overlay reads config at draw time). The cache goes stale
// when the surface is rebuilt. A draw that can show a subgrid must sync the
// keys first.
var subgridKeyCarriers = []string{
	"internal/adapter/overlay/linux",
	"internal/adapter/overlay/windows",
}

// subgridKeySync syncs the keys to the surface. subgridDraws are the backend
// calls that can show a subgrid. DrawGrid is one because the next ShowSubgrid
// draws on its surface.
const subgridKeySync = "syncSublayerKeysLocked"

var subgridDraws = []string{"ShowSubgrid", "DrawGrid"}

// subgridKeyDrawFloor is the fewest draws the test expects to find in
// subgridKeyCarriers. Four today, two per manager.
const subgridKeyDrawFloor = 3

// TestSubgridDrawKeys fails when a subgridDraws call in subgridKeyCarriers
// doesn't sync the keys. A surface rebuilt between draws otherwise shows a
// subgrid with no keys (#1269).
func TestSubgridDrawKeys(t *testing.T) {
	fileSet := token.NewFileSet()
	checked := 0

	for _, file := range goFiles(t) {
		if !slices.Contains(subgridKeyCarriers, file.dir) {
			continue
		}

		parsed, parseErr := parser.ParseFile(
			fileSet,
			file.absPath,
			nil,
			parser.SkipObjectResolution,
		)
		if parseErr != nil {
			t.Fatalf("ParseFile(%s) error = %v", file.relPath, parseErr)
		}

		for _, decl := range parsed.Decls {
			funcDecl, isFunc := decl.(*ast.FuncDecl)
			if !isFunc || funcDecl.Body == nil || !callsAnyMethod(funcDecl.Body, subgridDraws) {
				continue
			}

			checked++

			if callsAnyMethod(funcDecl.Body, []string{subgridKeySync}) {
				continue
			}

			t.Errorf(
				"%s: %s draws through the surface without calling %s first, so it can "+
					"draw a subgrid the user cannot see but can still act on",
				file.relPath, funcDecl.Name.Name, subgridKeySync,
			)
		}
	}

	// Catches a rename of either backend call.
	assertWalkedAtLeast(
		t,
		"methods in the key-carrying managers that draw a subgrid",
		checked,
		subgridKeyDrawFloor,
	)
}

// callsAnyMethod reports whether the body calls a method with one of the given
// names on anything.
func callsAnyMethod(body *ast.BlockStmt, names []string) bool {
	found := false

	ast.Inspect(body, func(node ast.Node) bool {
		call, isCall := node.(*ast.CallExpr)
		if !isCall {
			return !found
		}

		switch called := call.Fun.(type) {
		case *ast.SelectorExpr:
			if slices.Contains(names, called.Sel.Name) {
				found = true
			}
		case *ast.Ident:
			if slices.Contains(names, called.Name) {
				found = true
			}
		}

		return !found
	})

	return found
}

// decidesSubgridKeys reports whether the file's package may decide a blank
// key set.
func decidesSubgridKeys(dir string) bool {
	return slices.Contains(subgridKeyDeciders, dir)
}

// testsSubgridKeysForBlank reports whether the body compares the subgrid key
// set to blank: directly (`o.sublayerKeys != ""`), through a local copy
// (`keys := ...; if keys == ""`), or by length (`len(keys) == 0`). A blank test
// written another way isn't caught.
func testsSubgridKeysForBlank(body *ast.BlockStmt) bool {
	names := subgridKeyLocals(body)
	found := false

	ast.Inspect(body, func(node ast.Node) bool {
		binary, isBinary := node.(*ast.BinaryExpr)
		if !isBinary || (binary.Op != token.EQL && binary.Op != token.NEQ) {
			return !found
		}

		if isBlank(binary.X) && namesAnyOf(binary.Y, names) ||
			isBlank(binary.Y) && namesAnyOf(binary.X, names) {
			found = true
		}

		return !found
	})

	return found
}

// subgridKeyLocals returns the identifiers holding the key set in this body:
// the two field names plus each local assigned from one. One pass in source
// order is enough.
func subgridKeyLocals(body *ast.BlockStmt) map[string]bool {
	names := map[string]bool{}
	for name := range subgridKeyNames {
		names[name] = true
	}

	ast.Inspect(body, func(node ast.Node) bool {
		assign, isAssign := node.(*ast.AssignStmt)
		if !isAssign {
			return true
		}

		for index, rhs := range assign.Rhs {
			if index >= len(assign.Lhs) || !namesAnyOf(rhs, names) {
				continue
			}

			target, isIdent := assign.Lhs[index].(*ast.Ident)
			if isIdent {
				names[target.Name] = true
			}
		}

		return true
	})

	return names
}

// namesAnyOf reports whether the expression mentions any of the given names,
// including inside a call like strings.TrimSpace(keys).
func namesAnyOf(expr ast.Node, names map[string]bool) bool {
	found := false

	ast.Inspect(expr, func(node ast.Node) bool {
		switch named := node.(type) {
		case *ast.SelectorExpr:
			if names[named.Sel.Name] {
				found = true
			}
		case *ast.Ident:
			if names[named.Name] {
				found = true
			}
		}

		return !found
	})

	return found
}

// isBlank reports whether the expression is "" or 0, the blank side of a
// comparison.
func isBlank(expr ast.Expr) bool {
	literal, isLiteral := expr.(*ast.BasicLit)
	if !isLiteral {
		return false
	}

	return literal.Kind == token.STRING && literal.Value == `""` ||
		literal.Kind == token.INT && literal.Value == "0"
}
