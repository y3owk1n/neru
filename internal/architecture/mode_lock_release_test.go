package architecture_test

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"testing"
)

// modeReleaseFloor is the fewest lock releases expected in the mode handler
// package, source and tests. It catches a walk that stopped finding unlocks.
const modeReleaseFloor = 20

// lockAcquireMethods are the calls that always take the lock.
var lockAcquireMethods = []string{"Lock", "RLock"}

// lockTryAcquireMethods may fail to take the lock. They count as acquisitions
// only where the scope reads the answer (see checkedTryAcquisitionsIn).
var lockTryAcquireMethods = []string{"TryLock", "TryRLock"}

// lockReleaseMethods are the calls that release a lock.
var lockReleaseMethods = []string{"Unlock", "RUnlock"}

// knownModeLockReleaseExceptions are release sites in internal/app/modes that
// break the contract and are not fixed yet, keyed by "<file>:<scope>:<lock>",
// each with its reason. Keep it empty.
var knownModeLockReleaseExceptions = map[string]string{}

// Unlocking to make a blocking call lets the mode or grid manager change
// (#1277), and the relock can invert the order. internal/app/modes/AGENTS.md
// lists the alternatives.
func TestModeHandlerDeferredUnlocks(t *testing.T) {
	for _, release := range modeHandlerLockReleases(t) {
		// Handed off releases are reported by the next test.
		if release.isTest || release.deferred || release.handedOff {
			continue
		}

		if _, known := knownModeLockReleaseExceptions[release.site()]; known {
			continue
		}

		t.Errorf(
			"%s: %s releases %s without a defer; release every lock via defer in "+
				"the method that took it, and never unlock mid-method to make a "+
				"blocking call safe — compute a plan under the lock and run it after "+
				"release, or hand the call to a goroutine that re-enters through the "+
				"outer locked surface (internal/app/modes/AGENTS.md, the mode-handler "+
				"locking contract)",
			release.position, release.scope, release.lock,
		)
	}
}

// Not covered: whether a TryLock's false branch gives up, and hints.go passing
// &h.outer.mu to domainHint.NewManager, which locks it inside the hint package.
func TestModeHandlerOwnLocksOnly(t *testing.T) {
	for _, release := range modeHandlerLockReleases(t) {
		if _, known := knownModeLockReleaseExceptions[release.site()]; known {
			continue
		}

		if release.handedOff {
			t.Errorf(
				"%s: %s hands the release of %s to another frame as a method value; "+
					"no method releases a lock it did not take — take and release each "+
					"lock in one scope (internal/app/modes/AGENTS.md, the mode-handler "+
					"locking contract)",
				release.position, release.scope, release.lock,
			)

			continue
		}

		if release.acquired {
			continue
		}

		if release.triedUnchecked {
			t.Errorf(
				"%s: %s releases %s but only tries for it, without reading whether it "+
					"got it; a contended TryLock answers false and the scope runs on "+
					"holding nothing, so this releases a lock the scope may never have "+
					"taken — branch on the answer and give up when it is false, the way "+
					"planIndicatorTick does (internal/app/modes/AGENTS.md, the "+
					"mode-handler locking contract)",
				release.position, release.scope, release.lock,
			)

			continue
		}

		t.Errorf(
			"%s: %s releases %s but never takes it; no method releases a lock it "+
				"did not take — take and release each lock in one scope "+
				"(internal/app/modes/AGENTS.md, the mode-handler locking contract)",
			release.position, release.scope, release.lock,
		)
	}
}

func TestModeLockReleaseExceptions(t *testing.T) {
	violating := make(map[string]bool)

	for _, release := range modeHandlerLockReleases(t) {
		if release.breaksTheContract() {
			violating[release.site()] = true
		}
	}

	for site, reason := range knownModeLockReleaseExceptions {
		if violating[site] {
			continue
		}

		t.Errorf(
			"known exception %s no longer breaks the locking contract (%q); delete "+
				"its entry",
			site, reason,
		)
	}
}

// lockRelease is one Unlock or RUnlock call site in the mode handler package.
type lockRelease struct {
	// file is the slash-relative path of the file holding the call.
	file string
	// position is that path with the line number, so a failure is clickable.
	position string
	// scope is the function or function literal the call sits in.
	scope string
	// lock is the expression the release was called on, "h.mu" or "h.outer.mu".
	lock string
	// deferred reports whether the release is the call of a defer statement in
	// its own scope.
	deferred bool
	// acquired reports whether the same scope also takes the same lock.
	acquired bool
	// triedUnchecked marks a scope that only try-acquired the lock and dropped
	// the answer. It picks the failure message.
	triedUnchecked bool
	// handedOff marks a release named but not called, such as h.mu.Unlock as a
	// method value.
	handedOff bool
	// isTest marks a release in a _test.go file.
	isTest bool
}

// site is the exception list key. It has no line number, so it survives edits
// above the release.
func (r lockRelease) site() string {
	return fmt.Sprintf("%s:%s:%s", r.file, r.scope, r.lock)
}

// breaksTheContract reports whether this release fails either check.
func (r lockRelease) breaksTheContract() bool {
	if r.handedOff || !r.acquired {
		return true
	}

	return !r.deferred && !r.isTest
}

// modeHandlerLockReleases returns every lock release in the mode handler
// package, tests included, with what its own scope did about it.
func modeHandlerLockReleases(t *testing.T) []lockRelease {
	t.Helper()

	var releases []lockRelease

	files := modeHandlerSourceFiles(t)
	files = append(files, modeHandlerTestFiles(t)...)

	for _, file := range files {
		forEachLockScope(file.syntax, func(scope lockScope) {
			acquired := locksTakenIn(scope.body)
			deferred := deferredCallsIn(scope.body)
			called := calledSelectorsIn(scope.body)

			inspectScope(scope.body, func(node ast.Node) {
				selector, isSelector := node.(*ast.SelectorExpr)
				if !isSelector || !slices.Contains(lockReleaseMethods, selector.Sel.Name) {
					return
				}

				call, isCalled := called[selector]
				lock := types.ExprString(selector.X)

				release := lockRelease{
					file: file.path,
					position: fmt.Sprintf(
						"%s:%d",
						file.path,
						file.fileSet.Position(selector.Pos()).Line,
					),
					scope:     scope.name,
					lock:      lock,
					deferred:  isCalled && (scope.runsDeferred || deferred[call]),
					acquired:  acquired.held[lock] || scope.outer.held[lock],
					handedOff: !isCalled,
					isTest:    file.isTest,
					triedUnchecked: acquired.triedUnchecked[lock] ||
						scope.outer.triedUnchecked[lock],
				}

				releases = append(releases, release)
			})
		})
	}

	assertWalkedAtLeast(
		t, "lock releases in "+modeHandlerPackageDir, len(releases), modeReleaseFloor,
	)

	return releases
}

// calledSelectorsIn maps each method selector a scope calls to its call. A
// selector missing from it is a method value, named but not called.
func calledSelectorsIn(body *ast.BlockStmt) map[*ast.SelectorExpr]*ast.CallExpr {
	called := make(map[*ast.SelectorExpr]*ast.CallExpr)

	inspectScope(body, func(node ast.Node) {
		call, isCall := node.(*ast.CallExpr)
		if !isCall {
			return
		}

		if selector, isSelector := call.Fun.(*ast.SelectorExpr); isSelector {
			called[selector] = call
		}
	})

	return called
}

// lockAcquisitions is what one scope did about taking locks.
type lockAcquisitions struct {
	// held are locks taken with Lock, RLock, or a try-acquire whose answer the
	// scope reads.
	held map[string]bool
	// triedUnchecked are locks try-acquired without reading the answer.
	triedUnchecked map[string]bool
}

// locksTakenIn returns the locks a single scope acquires. A try-acquire counts
// only where the answer is read (see TestModeHandlerOwnLocksOnly).
func locksTakenIn(body *ast.BlockStmt) lockAcquisitions {
	acquisitions := lockAcquisitions{
		held:           make(map[string]bool),
		triedUnchecked: make(map[string]bool),
	}

	checked := checkedTryAcquisitionsIn(body)

	inspectScope(body, func(node ast.Node) {
		call, isCall := node.(*ast.CallExpr)
		if !isCall {
			return
		}

		lock, method := lockCallTarget(call)

		switch {
		case slices.Contains(lockAcquireMethods, method), checked[call]:
			acquisitions.held[lock] = true
		case slices.Contains(lockTryAcquireMethods, method):
			acquisitions.triedUnchecked[lock] = true
		}
	})

	return acquisitions
}

// checkedTryAcquisitionsIn returns the try-acquires whose answer the scope
// reads, in a branch condition (if !h.mu.TryLock()) or through a variable a
// condition reads. Other shapes count as unchecked.
func checkedTryAcquisitionsIn(body *ast.BlockStmt) map[*ast.CallExpr]bool {
	checked := make(map[*ast.CallExpr]bool)
	conditions := branchConditionsIn(body)

	for _, condition := range conditions {
		inspectNode(condition, func(node ast.Node) {
			if call, isTry := tryAcquireCall(node); isTry {
				checked[call] = true
			}
		})
	}

	branchedOn := identsIn(conditions)

	inspectScope(body, func(node ast.Node) {
		assign, isAssign := node.(*ast.AssignStmt)
		if !isAssign || len(assign.Lhs) != len(assign.Rhs) {
			return
		}

		for index, rhs := range assign.Rhs {
			call, isTry := tryAcquireCall(rhs)
			if !isTry {
				continue
			}

			if name, isName := assign.Lhs[index].(*ast.Ident); isName && branchedOn[name.Name] {
				checked[call] = true
			}
		}
	})

	return checked
}

// tryAcquireCall reports whether a node is a call to TryLock or TryRLock.
func tryAcquireCall(node ast.Node) (*ast.CallExpr, bool) {
	call, isCall := node.(*ast.CallExpr)
	if !isCall {
		return nil, false
	}

	if _, method := lockCallTarget(call); !slices.Contains(lockTryAcquireMethods, method) {
		return nil, false
	}

	return call, true
}

// branchConditionsIn returns the if and for conditions, switch tags and case
// expressions in a scope.
func branchConditionsIn(body *ast.BlockStmt) []ast.Expr {
	var conditions []ast.Expr

	inspectScope(body, func(node ast.Node) {
		switch stmt := node.(type) {
		case *ast.IfStmt:
			conditions = append(conditions, stmt.Cond)
		case *ast.ForStmt:
			if stmt.Cond != nil {
				conditions = append(conditions, stmt.Cond)
			}
		case *ast.SwitchStmt:
			if stmt.Tag != nil {
				conditions = append(conditions, stmt.Tag)
			}
		case *ast.CaseClause:
			conditions = append(conditions, stmt.List...)
		}
	})

	return conditions
}

// identsIn returns the identifiers the given expressions read.
func identsIn(exprs []ast.Expr) map[string]bool {
	names := make(map[string]bool)

	for _, expr := range exprs {
		inspectNode(expr, func(node ast.Node) {
			if ident, isIdent := node.(*ast.Ident); isIdent {
				names[ident.Name] = true
			}
		})
	}

	return names
}

// deferredCallsIn returns the calls a single scope defers.
func deferredCallsIn(body *ast.BlockStmt) map[*ast.CallExpr]bool {
	deferred := make(map[*ast.CallExpr]bool)

	inspectScope(body, func(node ast.Node) {
		if deferStmt, isDefer := node.(*ast.DeferStmt); isDefer {
			deferred[deferStmt.Call] = true
		}
	})

	return deferred
}

// lockCallTarget splits a method call into its receiver expression and method
// name, such as "h.mu" and "Unlock" for h.mu.Unlock(). Other calls return
// empty strings.
func lockCallTarget(call *ast.CallExpr) (string, string) {
	selector, isSelector := call.Fun.(*ast.SelectorExpr)
	if !isSelector {
		return "", ""
	}

	return types.ExprString(selector.X), selector.Sel.Name
}

// lockScope is one span of code a lock can be taken and released in.
type lockScope struct {
	// name is what a failure message calls it.
	name string
	// body is the block to read.
	body *ast.BlockStmt
	// runsDeferred marks a literal deferred into its enclosing function
	// (defer func() { ... }()). Its releases count as that function's deferred
	// releases. Literals passed to go or time.AfterFunc stay separate scopes.
	runsDeferred bool
	// outer is the enclosing scope's acquisitions, set only for runsDeferred.
	outer lockAcquisitions
}

// forEachLockScope calls visit for each function body in a file and each
// function literal inside one, named for the function it was written in.
func forEachLockScope(file *ast.File, visit func(scope lockScope)) {
	for _, decl := range file.Decls {
		funcDecl, isFunc := decl.(*ast.FuncDecl)
		if !isFunc || funcDecl.Body == nil {
			continue
		}

		visitLockScope(lockScope{name: funcName(funcDecl), body: funcDecl.Body}, visit)
	}
}

// visitLockScope hands scope to visit, then visits each function literal in
// its body as a separate scope.
func visitLockScope(scope lockScope, visit func(lockScope)) {
	visit(scope)

	deferredLiterals := deferredLiteralsIn(scope.body)
	takenHere := locksTakenIn(scope.body)

	inspectScope(scope.body, func(node ast.Node) {
		literal, isLiteral := node.(*ast.FuncLit)
		if !isLiteral {
			return
		}

		nested := lockScope{name: scope.name + "'s function literal", body: literal.Body}

		if deferredLiterals[literal] {
			nested.name = scope.name + "'s deferred function literal"
			nested.runsDeferred = true
			nested.outer = takenHere
		}

		visitLockScope(nested, visit)
	})
}

// deferredLiteralsIn returns the function literals a scope defers into itself.
func deferredLiteralsIn(body *ast.BlockStmt) map[*ast.FuncLit]bool {
	literals := make(map[*ast.FuncLit]bool)

	inspectScope(body, func(node ast.Node) {
		deferStmt, isDefer := node.(*ast.DeferStmt)
		if !isDefer {
			return
		}

		if literal, isLiteral := deferStmt.Call.Fun.(*ast.FuncLit); isLiteral {
			literals[literal] = true
		}
	})

	return literals
}

// inspectScope walks the nodes of one lock scope: the body handed in, with
// nested function literals reported but not entered.
func inspectScope(body *ast.BlockStmt, visit func(node ast.Node)) {
	inspectNode(body, visit)
}

// inspectNode walks everything under root, stopping at nested function
// literals. It takes any node so conditions read like bodies.
func inspectNode(root ast.Node, visit func(node ast.Node)) {
	ast.Inspect(root, func(node ast.Node) bool {
		if node == nil {
			return false
		}

		visit(node)

		_, isLiteral := node.(*ast.FuncLit)

		return !isLiteral
	})
}

// funcName returns a function's name for failure messages, with its receiver
// type when it has one (Handler.HandleKeyPress).
func funcName(funcDecl *ast.FuncDecl) string {
	if funcDecl.Recv == nil || len(funcDecl.Recv.List) == 0 {
		return funcDecl.Name.Name
	}

	return receiverTypeName(funcDecl.Recv.List[0].Type) + "." + funcDecl.Name.Name
}

// modeHandlerTestFileFloor is the fewest test files expected in the mode
// handler package. It catches a filter that lost the package.
const modeHandlerTestFileFloor = 8

// modeHandlerTestFiles returns the parsed test files of the mode handler
// package, from forEachTestFile.
func modeHandlerTestFiles(t *testing.T) []modeHandlerFile {
	t.Helper()

	var files []modeHandlerFile

	forEachTestFile(t, func(source repoFile, fileSet *token.FileSet, parsed *ast.File) {
		if source.dir != modeHandlerPackageDir {
			return
		}

		files = append(files, modeHandlerFile{
			path:    source.rel,
			isTest:  true,
			syntax:  parsed,
			fileSet: fileSet,
		})
	})

	assertWalkedAtLeast(
		t, "test files in "+modeHandlerPackageDir, len(files), modeHandlerTestFileFloor,
	)

	return files
}
