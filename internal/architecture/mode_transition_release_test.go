package architecture_test

import (
	"fmt"
	"go/ast"
	"testing"
)

// transitionExitMethod keeps the keyboard captured for the next mode.
// transitionReleaseMethod is the release it returns.
const (
	transitionExitMethod    = "exitModeForTransition"
	transitionReleaseMethod = "releaseKeyboardIfNoModeEntered"
)

// transitionExitFloor is the fewest transition exits expected in the mode
// handler package (four today). It catches a walk that found no call sites.
const transitionExitFloor = 3

// The exit keeps the keyboard captured, and a path that enters no mode must
// release it. The one-expression form can't be half-written (ADR 0011).
func TestModeTransitionDeferRelease(t *testing.T) {
	exits := modeTransitionExits(t)

	for _, exit := range exits {
		if exit.deferredWithRelease {
			continue
		}

		t.Errorf(
			"%s: %s calls %s without deferring the release it returns; write it as "+
				"`defer h.%s()()` so the exit runs now and the release runs at return "+
				"— an activation that gives up after this must not leave idle holding "+
				"the keyboard (internal/app/modes/AGENTS.md, the mode-transition "+
				"keyboard contract)",
			exit.position, exit.scope, transitionExitMethod, transitionExitMethod,
		)
	}
}

func TestModeTransitionReleaseViaExit(t *testing.T) {
	for _, file := range modeHandlerSourceFiles(t) {
		forEachLockScope(file.syntax, func(scope lockScope) {
			// The exit itself returns the release by name. That's the one
			// allowed reference.
			if scope.name == "handlerState."+transitionExitMethod {
				return
			}

			inspectScope(scope.body, func(node ast.Node) {
				selector, isSelector := node.(*ast.SelectorExpr)
				if !isSelector || selector.Sel.Name != transitionReleaseMethod {
					return
				}

				t.Errorf(
					"%s:%d: %s names %s directly; it is what %s returns and is reached "+
						"only through it, so the exit and its release cannot be paired by "+
						"hand or run without one (internal/app/modes/AGENTS.md, the "+
						"mode-transition keyboard contract)",
					file.path,
					file.fileSet.Position(selector.Pos()).Line,
					scope.name,
					transitionReleaseMethod,
					transitionExitMethod,
				)
			})
		})
	}
}

// transitionExit is one call to exitModeForTransition in the mode handler
// package, with what its call site did about the release.
type transitionExit struct {
	// position is the slash-relative path and line, so a failure is clickable.
	position string
	// scope is the function the call sits in.
	scope string
	// deferredWithRelease reports whether the call is written as
	// `defer h.exitModeForTransition()()`.
	deferredWithRelease bool
}

// modeTransitionExits returns every call to exitModeForTransition in the mode
// handler package's source, tests excluded.
func modeTransitionExits(t *testing.T) []transitionExit {
	t.Helper()

	var exits []transitionExit

	for _, file := range modeHandlerSourceFiles(t) {
		forEachLockScope(file.syntax, func(scope lockScope) {
			deferredInnerCalls := deferredInnerCallsIn(scope.body)

			inspectScope(scope.body, func(node ast.Node) {
				call, isCall := node.(*ast.CallExpr)
				if !isCall {
					return
				}

				selector, isSelector := call.Fun.(*ast.SelectorExpr)
				if !isSelector || selector.Sel.Name != transitionExitMethod {
					return
				}

				exits = append(exits, transitionExit{
					position: fmt.Sprintf(
						"%s:%d",
						file.path,
						file.fileSet.Position(call.Pos()).Line,
					),
					scope:               scope.name,
					deferredWithRelease: deferredInnerCalls[call],
				})
			})
		})
	}

	assertWalkedAtLeast(
		t,
		transitionExitMethod+" calls in "+modeHandlerPackageDir,
		len(exits),
		transitionExitFloor,
	)

	return exits
}

// deferredInnerCallsIn returns the inner calls of a scope's deferred double
// calls. For `defer f()()` it holds the `f()`.
func deferredInnerCallsIn(body *ast.BlockStmt) map[*ast.CallExpr]bool {
	inner := make(map[*ast.CallExpr]bool)

	inspectScope(body, func(node ast.Node) {
		deferStmt, isDefer := node.(*ast.DeferStmt)
		if !isDefer {
			return
		}

		if call, isCall := deferStmt.Call.Fun.(*ast.CallExpr); isCall {
			inner[call] = true
		}
	})

	return inner
}
