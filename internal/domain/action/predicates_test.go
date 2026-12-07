package action_test

import (
	"runtime"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/action"
	"github.com/y3owk1n/neru/internal/domain/modecmd"
)

// namedPredicate pairs a predicate with the single action name it must accept.
type namedPredicate struct {
	name      action.Name
	predicate func(string) bool
}

func namedPredicates() []namedPredicate {
	return []namedPredicate{
		{action.NameReset, action.IsResetAction},
		{action.NameBackspace, action.IsBackspaceAction},
		{action.NameWaitForModeExit, action.IsWaitForModeExitAction},
		{action.NameSaveCursorPos, action.IsSaveCursorPosAction},
		{action.NameRestoreCursorPos, action.IsRestoreCursorPosAction},
		{action.NameHideCursor, action.IsHideCursorAction},
		{action.NameShowCursor, action.IsShowCursorAction},
		{action.NameMoveMonitor, action.IsMoveMonitorAction},
		{action.NameCycleHint, action.IsCycleHintAction},
		{action.NameSearchHints, action.IsSearchHintsAction},
		{action.NameRefreshHints, action.IsRefreshHintsAction},
		{action.NameSnap, action.IsSnapAction},
		{action.NameFeed, action.IsFeedAction},
	}
}

func TestActionPredicates(t *testing.T) {
	predicates := namedPredicates()

	// Known names, the names the predicates claim, and values that match nothing.
	candidates := make(map[action.Name]bool)

	for _, name := range action.KnownNames() {
		candidates[name] = true
	}

	for _, entry := range predicates {
		candidates[entry.name] = true
	}

	for _, extra := range []action.Name{"", "not_an_action", "RESET", "reset ", " reset"} {
		candidates[extra] = true
	}

	for _, entry := range predicates {
		t.Run(string(entry.name), func(t *testing.T) {
			if !entry.predicate(string(entry.name)) {
				t.Errorf("predicate for %q rejected its own name", entry.name)
			}

			for candidate := range candidates {
				if candidate == entry.name {
					continue
				}

				if entry.predicate(string(candidate)) {
					t.Errorf(
						"predicate for %q also matched %q; it must accept only its own name",
						entry.name, candidate,
					)
				}
			}
		})
	}
}

func TestModeActionNamesString(t *testing.T) {
	listed := strings.Split(action.ModeActionNamesString(), ", ")

	inList := make(map[string]bool, len(listed))
	for _, name := range listed {
		trimmed := strings.TrimSpace(name)
		if trimmed == "" {
			continue
		}

		if inList[trimmed] {
			t.Errorf("action %q is listed more than once", trimmed)
		}

		inList[trimmed] = true
	}

	if len(inList) == 0 {
		t.Fatal("ModeActionNamesString() listed no actions")
	}

	for name := range inList {
		_, err := modecmd.Parse(domain.ModeHints, []string{"--action=" + name})
		if err != nil {
			t.Errorf("ModeActionNamesString() lists %q, but a mode refuses it: %v", name, err)
		}
	}

	// Every known name a mode accepts is listed. Refused ones, like scroll, fail
	// the loop above.
	for _, name := range action.KnownNames() {
		_, err := modecmd.Parse(domain.ModeHints, []string{"--action=" + string(name)})
		if err == nil && !inList[string(name)] {
			t.Errorf("ModeActionNamesString() omits %q, which a mode accepts", name)
		}
	}
}

func TestPrimaryModifier(t *testing.T) {
	want := action.ModCtrl
	if runtime.GOOS == "darwin" {
		want = action.ModCmd
	}

	if got := action.PrimaryModifier(); got != want {
		t.Errorf("PrimaryModifier() on %s = %v, want %v", runtime.GOOS, got, want)
	}

	// The two must differ or the check above proves nothing.
	if action.ModCmd == action.ModCtrl {
		t.Fatal("ModCmd and ModCtrl are equal; the platform assertion is vacuous")
	}
}
