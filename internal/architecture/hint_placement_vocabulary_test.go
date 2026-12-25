package architecture_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/config"
)

// Where macOS turns a configured placement into the HINT_PLACEMENT_* constant
// it hands the overlay.
const (
	hintPlacementTranslator  = "internal/adapter/overlay/render/hints/overlay_darwin.go"
	hintPlacementFunc        = "hintPlacementValue"
	hintPlacementConstPrefix = "HintPlacement"
	hintPlacementMacroPrefix = "HINT_PLACEMENT_"
)

// Swapped arms in hintPlacementValue would compile and draw hints in the wrong
// place. The switch is parsed since the function is darwin and cgo only.
func TestHintPlacementVocabulary(t *testing.T) {
	t.Parallel()

	translated := parseHintPlacementSwitch(t)

	for _, placement := range config.HintPlacements() {
		constant := hintPlacementConstPrefix + pascalCase(placement)

		macro, translatedHere := translated[constant]
		if !translatedHere {
			t.Errorf(
				"%s: %s has no `case config.%s:`, so %q is refused by the overlay "+
					"instead of drawing at its own placement",
				hintPlacementTranslator, hintPlacementFunc, constant, placement,
			)

			continue
		}

		want := hintPlacementMacroPrefix + strings.ToUpper(placement)
		if macro != want {
			t.Errorf(
				"%s: %s translates config.%s to C.%s, want C.%s",
				hintPlacementTranslator, hintPlacementFunc, constant, macro, want,
			)
		}
	}
}

// parseHintPlacementSwitch maps each config constant in hintPlacementValue's
// cases ("HintPlacementTop") to the macro it returns ("HINT_PLACEMENT_TOP").
// The default case is skipped (the renderer's darwin tests check it).
func parseHintPlacementSwitch(t *testing.T) map[string]string {
	t.Helper()

	fileSet := token.NewFileSet()

	parsed, err := parser.ParseFile(
		fileSet,
		filepath.Join(findRepoRoot(t), filepath.FromSlash(hintPlacementTranslator)),
		nil,
		parser.SkipObjectResolution,
	)
	if err != nil {
		t.Fatalf("%s: cannot parse (renamed?): %v", hintPlacementTranslator, err)
	}

	translated := make(map[string]string)
	found := false

	ast.Inspect(parsed, func(node ast.Node) bool {
		funcDecl, isFunc := node.(*ast.FuncDecl)
		if !isFunc || funcDecl.Name.Name != hintPlacementFunc {
			return true
		}

		found = true

		ast.Inspect(funcDecl, func(inner ast.Node) bool {
			clause, isClause := inner.(*ast.CaseClause)
			if !isClause {
				return true
			}

			collectHintPlacementCase(clause, translated)

			return true
		})

		return false
	})

	if !found {
		t.Fatalf(
			"%s: no func %s (renamed?); the placement translation is unpinned",
			hintPlacementTranslator, hintPlacementFunc,
		)
	}

	return translated
}

// collectHintPlacementCase records one `case config.HintPlacementX: return
// int(C.HINT_PLACEMENT_Y), nil` clause.
func collectHintPlacementCase(clause *ast.CaseClause, into map[string]string) {
	macro := ""

	ast.Inspect(clause, func(node ast.Node) bool {
		selector, isSelector := node.(*ast.SelectorExpr)
		if !isSelector {
			return true
		}

		if ident, isIdent := selector.X.(*ast.Ident); isIdent && ident.Name == "C" {
			macro = selector.Sel.Name
		}

		return true
	})

	if macro == "" {
		return
	}

	for _, expr := range clause.List {
		selector, isSelector := expr.(*ast.SelectorExpr)
		if !isSelector {
			continue
		}

		if ident, isIdent := selector.X.(*ast.Ident); isIdent && ident.Name == "config" {
			into[selector.Sel.Name] = macro
		}
	}
}
