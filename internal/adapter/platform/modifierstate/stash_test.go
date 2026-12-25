package modifierstate_test

import (
	"sync"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/modifierstate"
)

// button numbers are arbitrary. A stash only ever passes them back.
const (
	leftButton  = 1
	rightButton = 3
)

// stashScenario is a run of presses followed by the releases that match them.
// A Put is only observable through its Take.
//
// why explains the expectation and prints when the case fails.
type stashScenario struct {
	name     string
	why      string
	presses  []stashedPress
	releases []expectedRelease
}

// stashedPress is one Put, a button going down with the plan it used.
type stashedPress struct {
	button uint32
	plan   modifierstate.Plan
}

// expectedRelease is one Take and what it should get back.
type expectedRelease struct {
	button       uint32
	wantHeld     bool
	wantSuppress []modifierstate.Edit
	wantPress    []modifierstate.Edit
}

func TestStash_TakeMatchesPress(t *testing.T) {
	runStashScenarios(t, []stashScenario{
		{
			name: "reports the plan the press stashed",
			why: "This is what the stash exists for: a press and its release " +
				"are two separate calls, so the edits that undo the press have " +
				"to outlive the call that made them.",
			presses: []stashedPress{{
				button: leftButton,
				plan: modifierstate.Plan{
					Suppress: edits(controlLeft),
					Press:    edits(shiftLeft),
				},
			}},
			releases: []expectedRelease{{
				button:       leftButton,
				wantHeld:     true,
				wantSuppress: edits(controlLeft),
				wantPress:    edits(shiftLeft),
			}},
		},
		{
			name: "answers nothing for a release with no press",
			why: "A release this process never made the press for — a bare " +
				"mouse_up action, or a daemon restarted mid-drag — has nothing " +
				"to undo, and reporting so is how the caller knows to present " +
				"the release's own modifiers instead.",
			releases: []expectedRelease{{button: leftButton, wantHeld: false}},
		},
		{
			name: "forgets the plan it handed back",
			why: "A second release must not undo the same press twice: " +
				"pressing a suppressed key back a second time leaves a hold " +
				"nothing answers.",
			presses: []stashedPress{{
				button: leftButton,
				plan:   modifierstate.Plan{Suppress: edits(controlLeft)},
			}},
			releases: []expectedRelease{
				{
					button:       leftButton,
					wantHeld:     true,
					wantSuppress: edits(controlLeft),
				},
				{button: leftButton, wantHeld: false},
			},
		},
		{
			name: "keeps each button apart",
			why: "Two buttons can be held at once: the release of one must " +
				"not undo the hold the other is still relying on.",
			presses: []stashedPress{
				{
					button: leftButton,
					plan:   modifierstate.Plan{Suppress: edits(controlLeft)},
				},
				{
					button: rightButton,
					plan:   modifierstate.Plan{Suppress: edits(altLeft)},
				},
			},
			releases: []expectedRelease{
				{
					button:       rightButton,
					wantHeld:     true,
					wantSuppress: edits(altLeft),
				},
				{
					button:       leftButton,
					wantHeld:     true,
					wantSuppress: edits(controlLeft),
				},
			},
		},
	})
}

func TestStash_PutSecondPress(t *testing.T) {
	runStashScenarios(t, []stashScenario{
		{
			name: "carries both presses forward for one button",
			why: "Dropping the first plan would strand both of its halves: " +
				"nothing would release the key it pressed, and nothing would " +
				"press back the key it suppressed — the second press cannot " +
				"see that key held, because the first one released it.",
			presses: []stashedPress{
				{
					button: leftButton,
					plan: modifierstate.Plan{
						Suppress: edits(controlLeft),
						Press:    edits(shiftLeft),
					},
				},
				{
					button: leftButton,
					plan: modifierstate.Plan{
						Suppress: edits(altLeft),
						Press:    edits(superLeft),
					},
				},
			},
			releases: []expectedRelease{{
				button:       leftButton,
				wantHeld:     true,
				wantSuppress: edits(controlLeft, altLeft),
				wantPress:    edits(shiftLeft, superLeft),
			}},
		},
		{
			name: "drops a key the earlier press already answers",
			why: "The crossing case: the second press reads a key the first " +
				"one pressed as held, so a naive union would both release it " +
				"and press it back. Whichever half of the pair the later plan " +
				"repeats, the earlier one already describes what the key was " +
				"before Neru touched it, and that is the state the release has " +
				"to land on.",
			// The first press pressed shift and released the user's ctrl. The
			// second sees the opposite.
			presses: []stashedPress{
				{
					button: leftButton,
					plan: modifierstate.Plan{
						Suppress: edits(controlLeft),
						Press:    edits(shiftLeft),
					},
				},
				{
					button: leftButton,
					plan: modifierstate.Plan{
						Suppress: edits(shiftLeft),
						Press:    edits(controlLeft),
					},
				},
			},
			// Restore the user's ctrl and release Neru's shift, the state
			// before either press.
			releases: []expectedRelease{{
				button:       leftButton,
				wantHeld:     true,
				wantSuppress: edits(controlLeft),
				wantPress:    edits(shiftLeft),
			}},
		},
	})
}

func TestStash_ForgetReleasedKey(t *testing.T) {
	var stash modifierstate.Stash
	for _, button := range []uint32{leftButton, rightButton} {
		stash.Put(button, modifierstate.Plan{
			Suppress: edits(shiftLeft, controlRight),
			Press:    edits(altLeft),
		})
	}

	stash.ForgetReleasedKey(shiftLeft)
	stash.ForgetReleasedKey(altLeft)

	for _, button := range []uint32{leftButton, rightButton} {
		plan, held := stash.Take(button)
		if !held || !equalEdits(plan.Suppress, edits(controlRight)) {
			t.Errorf("button %d: plan = %+v, want only the right Ctrl to restore", button, plan)
		}

		if !equalEdits(plan.Press, edits(altLeft)) {
			t.Errorf("button %d: keys to release = %v, want Alt", button, plan.Press)
		}
	}
}

func TestStash_PutConcurrent(t *testing.T) {
	var (
		stash modifierstate.Stash
		wait  sync.WaitGroup
	)

	const buttons = 8

	// One slot per goroutine, to show which button lost its plan.
	restored := make([]bool, buttons)

	for button := range uint32(buttons) {
		wait.Go(func() {
			stash.Put(button, modifierstate.Plan{Suppress: edits(controlLeft)})

			plan, held := stash.Take(button)
			restored[button] = held && equalEdits(plan.Suppress, edits(controlLeft))
		})
	}

	wait.Wait()

	for button, ok := range restored {
		if !ok {
			t.Fatalf("button %d did not get its own plan back", button)
		}
	}
}

// runStashScenarios plays each scenario on a fresh stash, presses then
// releases, checking each result.
func runStashScenarios(t *testing.T, scenarios []stashScenario) {
	t.Helper()

	for _, testCase := range scenarios {
		t.Run(testCase.name, func(t *testing.T) {
			// Log the rationale only when the case fails.
			t.Cleanup(func() {
				if t.Failed() {
					t.Log(testCase.why)
				}
			})

			var stash modifierstate.Stash

			for _, press := range testCase.presses {
				stash.Put(press.button, press.plan)
			}

			for step, release := range testCase.releases {
				plan, held := stash.Take(release.button)
				if held != release.wantHeld {
					t.Fatalf(
						"Take #%d on button %d reported plan %v, held=%t, want held=%t",
						step+1, release.button, plan, held, release.wantHeld,
					)
				}

				if !held {
					continue
				}

				if !equalEdits(plan.Suppress, release.wantSuppress) {
					t.Fatalf(
						"Take #%d on button %d returned suppress %v, want %v",
						step+1, release.button, plan.Suppress, release.wantSuppress,
					)
				}

				if !equalEdits(plan.Press, release.wantPress) {
					t.Fatalf(
						"Take #%d on button %d returned press %v, want %v",
						step+1, release.button, plan.Press, release.wantPress,
					)
				}
			}
		})
	}
}
