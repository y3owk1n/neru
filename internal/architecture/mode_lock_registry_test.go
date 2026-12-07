package architecture_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// modeHandlerPackageDir holds modes.Handler. Its lock order is in
// internal/app/modes/AGENTS.md.
const modeHandlerPackageDir = "internal/app/modes"

// modeHandlerSourceFileFloor is the fewest non-test Go files expected in the
// mode handler package. It catches a filter that lost the package.
const modeHandlerSourceFileFloor = 20

// modeLockOrder has one entry per mutex in the lock order
// internal/app/modes/AGENTS.md states, outermost first:
//
//	moveMonitorMu -> h.mu -> StyleResolver.mu
//
// A new mutex fails until it's placed here (ADR 0011). A wrong order only
// shows up as a deadlock.
//
// Keys are "<Type>.<field>" (an embedded mutex uses its type name) or
// "var <name>". Values state the position.
//
// Not checked: locks declared in other packages (StyleResolver.mu, applyMu,
// the Linux overlay renderMu, the event tap mu), and locks not spelled
// sync.Mutex or sync.RWMutex. Place those in the guide by hand.
var modeLockOrder = map[string]string{
	"Handler.mu": "the handler lock, and the middle of the stated order: taken " +
		"below moveMonitorMu and held across the overlay adapter, which is where " +
		"StyleResolver.mu is reached",
	"Handler.moveMonitorMu": "outermost: MoveMonitor holds it across two separate " +
		"h.mu holds — the frame clear and the refresh — with the unlocked cursor " +
		"warp between them, so it sits above h.mu and is never taken beneath it",
	"Handler.snapMu": "above h.mu: Snap holds it across two separate h.mu holds " +
		"with the unlocked scan and cursor move between them, so it is never " +
		"taken beneath h.mu",
	"Handler.seqMu": "a leaf below h.mu: dispatch claims a binding's single-flight " +
		"slot under h.mu, and the sequence's own goroutine releases it holding " +
		"nothing else, so nothing holding it reaches h.mu and no finished sequence " +
		"waits on the keystroke queue to end",
	"hintAutoRefresh.mu": "a leaf below h.mu: activation, exit and the auto-refresh " +
		"timer take it under h.mu, and the UI-change callbacks take it alone on the " +
		"main queue and the observer thread, so nothing holding it reaches h.mu",
}

// Whether the code obeys the stated order is left to review.
func TestModeHandlerLockOrder(t *testing.T) {
	for site, file := range modeHandlerMutexDeclarations(t) {
		if _, registered := modeLockOrder[site]; registered {
			continue
		}

		t.Errorf(
			"%s declares the mutex %s with no position in the lock order; state "+
				"where it sits relative to the locks already there in "+
				"internal/app/modes/AGENTS.md (\"Any new mutex needs a stated "+
				"position in that order\") and mirror that position in modeLockOrder",
			file, site,
		)
	}
}

func TestModeLockOrderEntries(t *testing.T) {
	declared := modeHandlerMutexDeclarations(t)

	for site, position := range modeLockOrder {
		if _, exists := declared[site]; exists {
			continue
		}

		t.Errorf(
			"modeLockOrder registers %s (%q), which %s no longer declares; delete "+
				"the entry so the registered order describes the locks that exist",
			site, position, modeHandlerPackageDir,
		)
	}
}

// modeHandlerMutexDeclarations maps each mutex declared in a non-test file of
// the mode handler package to its file. Test fakes are skipped (the one in
// accessibility_deadline_test.go is only taken under h.mu).
func modeHandlerMutexDeclarations(t *testing.T) map[string]string {
	t.Helper()

	declared := make(map[string]string)

	for _, file := range modeHandlerSourceFiles(t) {
		ast.Inspect(file.syntax, func(node ast.Node) bool {
			switch decl := node.(type) {
			case *ast.TypeSpec:
				for _, site := range mutexFieldSites(decl.Name.Name, decl.Type) {
					declared[site] = file.path
				}
			case *ast.ValueSpec:
				for _, name := range mutexVarNames(decl) {
					declared["var "+name] = file.path
				}
			}

			return true
		})
	}

	if len(declared) < modeMutexFloor {
		t.Fatalf(
			"found %d mutex declarations in %s, want at least %d; either a lock was "+
				"removed — delete its modeLockOrder entry and lower this floor — or "+
				"this has stopped recognizing how the package spells a mutex, and "+
				"every check below it is passing over nothing",
			len(declared), modeHandlerPackageDir, modeMutexFloor,
		)
	}

	return declared
}

// modeMutexFloor is the fewest mutex declarations expected in the mode handler
// package. Below it, either a lock was removed or the matcher broke.
const modeMutexFloor = 2

// mutexVarNames returns the variables a var declaration binds to a mutex, whether
// the type is written out (var mu sync.Mutex) or left to the value
// (var mu = sync.Mutex{}, var mu = new(sync.Mutex)).
func mutexVarNames(spec *ast.ValueSpec) []string {
	declaresMutex := isMutexType(spec.Type)

	for _, value := range spec.Values {
		if isMutexValue(value) {
			declaresMutex = true
		}
	}

	if !declaresMutex {
		return nil
	}

	names := make([]string, 0, len(spec.Names))
	for _, name := range spec.Names {
		names = append(names, name.Name)
	}

	return names
}

// isMutexValue reports whether expr constructs a mutex: sync.Mutex{},
// &sync.Mutex{} or new(sync.Mutex).
func isMutexValue(expr ast.Expr) bool {
	switch value := expr.(type) {
	case *ast.UnaryExpr:
		return value.Op == token.AND && isMutexValue(value.X)
	case *ast.CompositeLit:
		return isMutexType(value.Type)
	case *ast.CallExpr:
		ident, isIdent := value.Fun.(*ast.Ident)
		if !isIdent || ident.Name != "new" || len(value.Args) != 1 {
			return false
		}

		return isMutexType(value.Args[0])
	default:
		return false
	}
}

// mutexFieldSites returns the registry sites for one type's mutex fields,
// prefixed by the type name. An embedded mutex uses its type name. Inline
// struct fields are included.
func mutexFieldSites(typeName string, typeExpr ast.Expr) []string {
	structType, isStruct := typeExpr.(*ast.StructType)
	if !isStruct {
		return nil
	}

	var sites []string

	for _, field := range structType.Fields.List {
		if !isMutexType(field.Type) {
			for _, name := range fieldNames(field) {
				sites = append(sites, mutexFieldSites(typeName+"."+name, field.Type)...)
			}

			continue
		}

		if len(field.Names) == 0 {
			sites = append(sites, typeName+"."+mutexTypeName(field.Type))

			continue
		}

		for _, name := range field.Names {
			sites = append(sites, typeName+"."+name.Name)
		}
	}

	return sites
}

// fieldNames returns what a struct field is called, using the embedded type's
// own name when the field has none.
func fieldNames(field *ast.Field) []string {
	if len(field.Names) == 0 {
		return []string{receiverTypeName(field.Type)}
	}

	names := make([]string, 0, len(field.Names))
	for _, name := range field.Names {
		names = append(names, name.Name)
	}

	return names
}

// isMutexType reports whether expr is a sync mutex type, pointer or not. A
// *sync.Mutex still puts this package in an order, so it counts.
func isMutexType(expr ast.Expr) bool {
	return mutexTypeName(expr) != ""
}

// mutexTypeName returns the sync mutex type expr names, or the empty string.
func mutexTypeName(expr ast.Expr) string {
	if pointer, isPointer := expr.(*ast.StarExpr); isPointer {
		expr = pointer.X
	}

	selector, isSelector := expr.(*ast.SelectorExpr)
	if !isSelector {
		return ""
	}

	pkg, isIdent := selector.X.(*ast.Ident)
	if !isIdent || pkg.Name != "sync" {
		return ""
	}

	switch selector.Sel.Name {
	case "Mutex", "RWMutex":
		return selector.Sel.Name
	default:
		return ""
	}
}

// modeHandlerFile is one parsed Go file of the mode handler package.
type modeHandlerFile struct {
	// path is the slash-relative path, as a failure message spells it.
	path string
	// isTest marks a _test.go file.
	isTest bool
	// syntax is the parsed file.
	syntax *ast.File
	// fileSet resolves the positions inside syntax.
	fileSet *token.FileSet
}

// modeHandlerSourceFiles parses the non-test Go files of the mode handler
// package from goFiles. Files are parsed without building, so build tags
// don't matter.
func modeHandlerSourceFiles(t *testing.T) []modeHandlerFile {
	t.Helper()

	fileSet := token.NewFileSet()

	var files []modeHandlerFile

	for _, file := range goFiles(t) {
		if file.dir != modeHandlerPackageDir {
			continue
		}

		files = append(files, modeHandlerFile{
			path:    file.relPath,
			syntax:  parseRepoGoFile(t, fileSet, file.absPath, file.relPath),
			fileSet: fileSet,
		})
	}

	assertWalkedAtLeast(
		t, "source files in "+modeHandlerPackageDir, len(files), modeHandlerSourceFileFloor,
	)

	return files
}

// parseRepoGoFile parses one Go file of the checkout, failing the test on a
// parse error.
func parseRepoGoFile(
	t *testing.T,
	fileSet *token.FileSet,
	absPath, relPath string,
) *ast.File {
	t.Helper()

	parsed, parseErr := parser.ParseFile(fileSet, absPath, nil, parser.SkipObjectResolution)
	if parseErr != nil {
		t.Fatalf("ParseFile(%s) error = %v", relPath, parseErr)
	}

	return parsed
}
