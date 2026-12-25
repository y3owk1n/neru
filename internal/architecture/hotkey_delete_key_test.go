package architecture_test

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
)

// Where each platform maps a [hotkeys] chord's base key to the physical key it
// grabs. macOS goes through its keymap, checked by
// TestParseKeyString_NamedKeys
// (internal/adapter/platform/darwin).
const (
	hotkeyKeyWindowsSource = "internal/adapter/platform/windows/keys.go"
	hotkeyKeyWindowsFunc   = "nameToVirtualKey"

	hotkeyKeyX11Source = "internal/adapter/hotkeys/linux/x11_cgo.go"
	hotkeyKeyX11Func   = "x11KeysymFor"

	// Wayland folds a chord twice. The binding fold gives "Delete" its
	// meaning, then the base fold is shared with live keys.
	hotkeyKeyEvdevSource      = "internal/adapter/eventtap/linux/global_hotkey_keys.go"
	hotkeyKeyEvdevBindingFunc = "canonicalBindingBaseKey"
	hotkeyKeyEvdevBaseFunc    = "canonicalBaseKey"

	// hotkeyKeyVocabPackage and hotkeyKeyVocabPrefix spell a case that
	// compares against a keyvocab constant such as keyvocab.KeyDelete.
	hotkeyKeyVocabPackage = "keyvocab"
	hotkeyKeyVocabPrefix  = "Key"
)

// hotkeyKeyGoTable is one platform's Go-side lookup: the file, and the
// functions whose switch cases spell it, searched in order.
type hotkeyKeyGoTable struct {
	platform string
	source   string
	funcs    []string
}

var hotkeyKeyGoTables = []hotkeyKeyGoTable{
	{platform: osWindows, source: hotkeyKeyWindowsSource, funcs: []string{hotkeyKeyWindowsFunc}},
	{platform: "linux/x11", source: hotkeyKeyX11Source, funcs: []string{hotkeyKeyX11Func}},
	{
		platform: "linux/wayland",
		source:   hotkeyKeyEvdevSource,
		funcs:    []string{hotkeyKeyEvdevBindingFunc, hotkeyKeyEvdevBaseFunc},
	},
}

// Matches macOS kVK_Delete. Mode keys already alias them in the vocabulary.
func TestHotkeyDeleteBackspace(t *testing.T) {
	t.Parallel()

	tables := make(map[string]map[string]string, len(hotkeyKeyGoTables))

	for _, table := range hotkeyKeyGoTables {
		tables[table.platform] = readHotkeyKeyGoTable(t, table)
	}

	deleteName := strings.ToLower(keyvocab.KeyDelete)
	backspaceName := strings.ToLower(keyvocab.KeyBackspace)

	for platform, table := range tables {
		deleteSymbol, deleteKnown := table[deleteName]
		backspaceSymbol, backspaceKnown := table[backspaceName]

		switch {
		case !deleteKnown || !backspaceKnown:
			t.Errorf(
				"%s: hotkey table resolves Delete=%t Backspace=%t; both names must reach a key",
				platform, deleteKnown, backspaceKnown,
			)
		case deleteSymbol != backspaceSymbol:
			t.Errorf(
				"%s: a [hotkeys] Delete grabs %s and Backspace grabs %s; both must name the backspace key",
				platform,
				deleteSymbol,
				backspaceSymbol,
			)
		}
	}
}

// readHotkeyKeyGoTable maps each lowercased case name in the named functions'
// switches to the first expression its clause returns.
func readHotkeyKeyGoTable(t *testing.T, table hotkeyKeyGoTable) map[string]string {
	t.Helper()

	fileSet := token.NewFileSet()
	absPath := filepath.Join(findRepoRoot(t), filepath.FromSlash(table.source))
	file := parseRepoGoFile(t, fileSet, absPath, table.source)
	consts := stringConstants(file)

	resolved := make(map[string]string)

	for _, funcName := range table.funcs {
		decl := funcDeclNamed(file, funcName)
		if decl == nil {
			t.Fatalf("%s: %s not found (renamed?)", table.source, funcName)
		}

		ast.Inspect(decl.Body, func(node ast.Node) bool {
			clause, isClause := node.(*ast.CaseClause)
			if !isClause {
				return true
			}

			returned := firstReturnedExpr(clause.Body)
			if returned == "" {
				return true
			}

			for _, expr := range clause.List {
				name, isName := hotkeyKeyCaseName(expr, consts)
				if !isName {
					continue
				}

				if _, seen := resolved[name]; !seen {
					resolved[name] = returned
				}
			}

			return true
		})
	}

	return resolved
}

// hotkeyKeyCaseName reads the name one case expression matches, from a string
// literal, a file level string constant or a keyvocab.Key* reference.
func hotkeyKeyCaseName(expr ast.Expr, consts map[string]string) (string, bool) {
	switch expr := expr.(type) {
	case *ast.BasicLit:
		if expr.Kind != token.STRING {
			return "", false
		}

		value, err := strconv.Unquote(expr.Value)
		if err != nil {
			return "", false
		}

		return strings.ToLower(value), true
	case *ast.Ident:
		value, isConst := consts[expr.Name]
		if !isConst {
			return "", false
		}

		return strings.ToLower(value), true
	case *ast.SelectorExpr:
		pkg, isIdent := expr.X.(*ast.Ident)
		if !isIdent || pkg.Name != hotkeyKeyVocabPackage ||
			!strings.HasPrefix(expr.Sel.Name, hotkeyKeyVocabPrefix) {
			return "", false
		}

		return strings.ToLower(strings.TrimPrefix(expr.Sel.Name, hotkeyKeyVocabPrefix)), true
	default:
		return "", false
	}
}

// firstReturnedExpr renders the first result of the first return statement
// among the given statements, or "" when there is none.
func firstReturnedExpr(body []ast.Stmt) string {
	for _, stmt := range body {
		ret, isReturn := stmt.(*ast.ReturnStmt)
		if isReturn && len(ret.Results) > 0 {
			return types.ExprString(ret.Results[0])
		}
	}

	return ""
}

// stringConstants collects the file-level constants declared with a string
// literal, by name.
func stringConstants(file *ast.File) map[string]string {
	consts := make(map[string]string)

	for _, decl := range file.Decls {
		gen, isGen := decl.(*ast.GenDecl)
		if !isGen || gen.Tok != token.CONST {
			continue
		}

		for _, spec := range gen.Specs {
			value, isValue := spec.(*ast.ValueSpec)
			if !isValue {
				continue
			}

			for i, name := range value.Names {
				if i >= len(value.Values) {
					break
				}

				lit, isLit := value.Values[i].(*ast.BasicLit)
				if !isLit || lit.Kind != token.STRING {
					continue
				}

				unquoted, err := strconv.Unquote(lit.Value)
				if err != nil {
					continue
				}

				consts[name.Name] = unquoted
			}
		}
	}

	return consts
}

// funcDeclNamed finds a top-level function by name.
func funcDeclNamed(file *ast.File, name string) *ast.FuncDecl {
	for _, decl := range file.Decls {
		fn, isFunc := decl.(*ast.FuncDecl)
		if isFunc && fn.Recv == nil && fn.Name.Name == name {
			return fn
		}
	}

	return nil
}
