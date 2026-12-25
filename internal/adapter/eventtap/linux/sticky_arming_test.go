//go:build linux && cgo

package linux

import (
	"slices"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
)

// stickyStep is one key a sticky arming case presses or releases. Key 0 is a
// mode switch, which disarms detection until nothing is held.
type stickyStep struct {
	key  uint16
	down bool
}

// Evdev and X11 each arm sticky detection their own way. Both must dispatch
// the same toggles for the same keys.
func TestStickyArming(t *testing.T) {
	t.Parallel()

	press := func(key uint16) stickyStep { return stickyStep{key: key, down: true} }
	release := func(key uint16) stickyStep { return stickyStep{key: key} }
	modeSwitch := stickyStep{}
	shiftTap := []stickyStep{press(evdevKeyLeftShift), release(evdevKeyLeftShift)}
	shiftToggles := []string{
		keyvocab.ModifierToggleEvent(evdevModifierShift, true),
		keyvocab.ModifierToggleEvent(evdevModifierShift, false),
	}

	tests := []struct {
		name string
		// held is down when the mode starts.
		held  []uint16
		steps []stickyStep
		want  []string
	}{
		{name: "lone tap", steps: shiftTap, want: shiftToggles},
		{
			name:  "under the activation chord",
			held:  []uint16{evdevKeyLeftMeta},
			steps: slices.Concat(shiftTap, []stickyStep{release(evdevKeyLeftMeta)}, shiftTap),
			want:  shiftToggles,
		},
		{
			name: "both sides",
			steps: []stickyStep{
				press(evdevKeyLeftShift), press(evdevKeyRightShift),
				release(evdevKeyLeftShift), release(evdevKeyRightShift),
			},
			want: shiftToggles,
		},
		{
			name:  "mode switch",
			steps: slices.Concat([]stickyStep{modeSwitch}, shiftTap),
			want:  shiftToggles,
		},
		{
			name: "mode switch under its chord",
			steps: slices.Concat(
				[]stickyStep{press(evdevKeyLeftMeta), modeSwitch}, shiftTap,
				[]stickyStep{release(evdevKeyLeftMeta)}, shiftTap,
			),
			want: slices.Concat(
				[]string{keyvocab.ModifierToggleEvent(evdevModifierCmd, true)}, shiftToggles,
			),
		},
	}

	runners := map[string]func(*EventTap, []uint16, []stickyStep){
		"evdev": func(tap *EventTap, held []uint16, steps []stickyStep) {
			proxy := newTestProxy()
			for _, key := range held {
				proxy.handle(keyEvent(key, evdevValuePress))
			}

			beginSession(proxy, tap)

			for _, step := range steps {
				switch {
				case step.key == 0:
					tap.SetStickyModifierToggle(true)
				case step.down:
					proxy.handle(keyEvent(step.key, evdevValuePress))
				default:
					proxy.handle(keyEvent(step.key, evdevValueRelease))
				}
			}
		},
		"x11": func(tap *EventTap, held []uint16, steps []stickyStep) {
			var start linuxModifierState
			for _, key := range held {
				start.update(evdevModifierNames[key], true)
			}

			track := tap.x11BeginModifiers(start)

			for _, step := range steps {
				if step.key == 0 {
					tap.SetStickyModifierToggle(true)

					continue
				}

				tap.x11ModifierKey(&track, evdevModifierNames[step.key], step.down)
			}
		},
	}

	for _, test := range tests {
		for path, run := range runners {
			t.Run(path+"/"+test.name, func(t *testing.T) {
				t.Parallel()

				tap, keys := collectKeys(t)
				tap.SetStickyModifierToggle(true)
				run(tap, test.held, test.steps)

				for _, want := range test.want {
					if got := nextKey(t, keys); got != want {
						t.Fatalf("dispatched %q, want %q", got, want)
					}
				}

				noKey(t, keys)
			})
		}
	}
}
