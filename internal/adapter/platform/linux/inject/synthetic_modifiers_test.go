//go:build linux

package inject

import (
	"sync"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/eventtap/tap"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

// recordedModifier is one announcement the sink received.
type recordedModifier struct {
	modifier action.Modifiers
	isDown   bool
}

// fakeSink fakes the event tap, recording what injection announces.
type fakeSink struct {
	mu       sync.Mutex
	recorded []recordedModifier
}

func (f *fakeSink) RememberSyntheticModifier(modifier action.Modifiers, isDown bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.recorded = append(f.recorded, recordedModifier{modifier: modifier, isDown: isDown})
}

func (f *fakeSink) events() []recordedModifier {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]recordedModifier(nil), f.recorded...)
}

// wireSink installs sink for one test and restores the previous one. The slot
// is process global.
func wireSink(t *testing.T, sink tap.SyntheticModifierSink) {
	t.Helper()

	syntheticModifierMu.Lock()
	previous := syntheticModifierSink
	syntheticModifierMu.Unlock()

	SetSyntheticModifierSink(sink)

	t.Cleanup(func() { SetSyntheticModifierSink(previous) })
}

// TestRecordSyntheticModifier_ToSink is the
// injection side of #1484.
func TestRecordSyntheticModifier_ToSink(t *testing.T) {
	sink := &fakeSink{}
	wireSink(t, sink)

	recordSyntheticModifier(action.ModCtrl, true)
	recordSyntheticModifier(action.ModCtrl, false)

	want := []recordedModifier{
		{modifier: action.ModCtrl, isDown: true},
		{modifier: action.ModCtrl, isDown: false},
	}

	got := sink.events()
	if len(got) != len(want) {
		t.Fatalf("sink saw %v, want the press and the release %v", got, want)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sink saw %v, want %v", got, want)
		}
	}

	// Unwiring releases the sink so a torn down tap stops hearing about
	// injections. Injecting with no sink still works.
	SetSyntheticModifierSink(nil)
	recordSyntheticModifier(action.ModShift, true)

	if got := sink.events(); len(got) != len(want) {
		t.Fatalf("the unwired sink was still told about %v", got[len(want):])
	}
}
