//go:build linux

package inject

import (
	"errors"
	"slices"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

// errScrollDeviceGone is the recorder's error for a failed batch.
var errScrollDeviceGone = errors.New("uinput scroll device is gone")

// uinputScrollRecorder fakes the uinput scroll device and records each axis
// batch.
type uinputScrollRecorder struct {
	batches []uinputScrollBatchRecord
	err     error
}

type uinputScrollBatchRecord struct {
	axis   int
	values []int
}

func (r *uinputScrollRecorder) batch(axis int, values []int) error {
	if r.err != nil {
		return r.err
	}

	r.batches = append(r.batches, uinputScrollBatchRecord{
		axis:   axis,
		values: append([]int(nil), values...),
	})

	return nil
}

func withUinputScrollRecorder(t *testing.T, recorder *uinputScrollRecorder) {
	t.Helper()

	original := uinputScrollBatch
	uinputScrollBatch = recorder.batch

	t.Cleanup(func() { uinputScrollBatch = original })
}

// TestHyprlandScrollSession_HoldsModifier wants one press per
// session. Apps read each ctrl press as a new zoom gesture.
func TestHyprlandScrollSession_HoldsModifier(t *testing.T) {
	modifiers := &modifierRecorder{}
	withModifierRecorder(t, modifiers)

	scrolls := &uinputScrollRecorder{}
	withUinputScrollRecorder(t, scrolls)

	session := &hyprlandScrollSession{restore: func() {}}

	pressed, err := pressWaylandModifiers(action.ModCtrl)
	if err != nil {
		t.Fatalf("pressWaylandModifiers() = %v, want no error", err)
	}

	session.pressed = pressed

	for range 3 {
		err = session.Inject(0, -scrollPixelsPerNotch)
		if err != nil {
			t.Fatalf("inject() = %v, want no error", err)
		}
	}

	if len(modifiers.events) != 1 {
		t.Fatalf("key events during the animation = %v, want only the press", modifiers.events)
	}

	session.Close()

	assertEvents(t, modifiers.events, []string{ctrlDown, ctrlUp})

	if len(scrolls.batches) != 3 {
		t.Fatalf("scroll batches = %v, want one per chunk", scrolls.batches)
	}
}

func TestHyprlandScrollSession_Close(t *testing.T) {
	tests := []struct {
		name    string
		pressed action.Modifiers
		want    []string
	}{
		{name: "pressed ctrl", pressed: action.ModCtrl, want: []string{ctrlUp, "restore"}},
		{name: "pressed nothing", pressed: 0, want: []string{"restore"}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			modifiers := &modifierRecorder{}
			withModifierRecorder(t, modifiers)

			session := &hyprlandScrollSession{
				pressed: testCase.pressed,
				restore: func() { modifiers.events = append(modifiers.events, "restore") },
			}

			session.Close()

			assertEvents(t, modifiers.events, testCase.want)
		})
	}
}

// TestHyprlandScrollSession_Inject uses whole notches only. uinput scrolls in
// whole REL_WHEEL clicks.
func TestHyprlandScrollSession_Inject(t *testing.T) {
	granularity := (&hyprlandScrollSession{restore: func() {}}).Granularity()
	if granularity != scrollPixelsPerNotch {
		t.Fatalf("Granularity() = %v, want %v", granularity, float64(scrollPixelsPerNotch))
	}

	tests := []struct {
		name   string
		deltaX float64
		deltaY float64
		want   []uinputScrollBatchRecord
	}{
		{
			name:   "a chunk worth nothing sends nothing",
			want:   nil,
			deltaX: 0,
			deltaY: 0,
		},
		{
			name:   "scrolling down sends one negative vertical notch",
			deltaY: -scrollPixelsPerNotch,
			want: []uinputScrollBatchRecord{
				{axis: uinputScrollAxisVertical, values: []int{-1}},
			},
		},
		{
			name:   "a three-notch chunk sends three events",
			deltaY: 3 * scrollPixelsPerNotch,
			want: []uinputScrollBatchRecord{
				{axis: uinputScrollAxisVertical, values: []int{1, 1, 1}},
			},
		},
		{
			name:   "both axes go out vertical first",
			deltaX: -scrollPixelsPerNotch,
			deltaY: scrollPixelsPerNotch,
			want: []uinputScrollBatchRecord{
				{axis: uinputScrollAxisVertical, values: []int{1}},
				{axis: uinputScrollAxisHorizontal, values: []int{-1}},
			},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := &uinputScrollRecorder{}
			withUinputScrollRecorder(t, recorder)

			session := &hyprlandScrollSession{restore: func() {}}

			err := session.Inject(testCase.deltaX, testCase.deltaY)
			if err != nil {
				t.Fatalf("inject() = %v, want no error", err)
			}

			assertScrollBatches(t, recorder.batches, testCase.want)
		})
	}
}

func TestHyprlandScrollSession_InjectFails(t *testing.T) {
	withUinputScrollRecorder(t, &uinputScrollRecorder{err: errScrollDeviceGone})

	session := &hyprlandScrollSession{restore: func() {}}

	err := session.Inject(0, scrollPixelsPerNotch)
	if !errors.Is(err, errScrollDeviceGone) {
		t.Fatalf("inject() = %v, want the recorder's refusal", err)
	}
}

func assertScrollBatches(t *testing.T, got, want []uinputScrollBatchRecord) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("scroll batches = %v, want %v", got, want)
	}

	for batch := range want {
		if got[batch].axis != want[batch].axis ||
			!slices.Equal(got[batch].values, want[batch].values) {
			t.Fatalf("scroll batches = %v, want %v", got, want)
		}
	}
}
