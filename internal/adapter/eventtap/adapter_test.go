package eventtap_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/adapter/eventtap"
	"github.com/y3owk1n/neru/v2/internal/adapter/eventtap/tap"
)

// blockedCallTimeout bounds a call that must not block. A lock inversion parks
// its caller forever, so timing out is the only way to see one.
const blockedCallTimeout = 2 * time.Second

// fakeTap is a fake platform tap that records each method called. Real
// backends wait in Destroy for the key dispatcher to drain. onDestroy runs in
// that wait, like a key the dispatcher is delivering.
type fakeTap struct {
	mu     sync.Mutex
	counts map[string]int

	onDestroy func()
}

func newFakeTap() *fakeTap {
	return &fakeTap{counts: map[string]int{}}
}

func (f *fakeTap) Enable()  { f.record("Enable") }
func (f *fakeTap) Disable() { f.record("Disable") }

func (f *fakeTap) Destroy() {
	f.record("Destroy")

	if f.onDestroy != nil {
		f.onDestroy()
	}
}

func (f *fakeTap) SetHotkeys(_ []string)                     { f.record("SetHotkeys") }
func (f *fakeTap) SetModifierPassthrough(_ bool, _ []string) { f.record("SetModifierPassthrough") }

func (f *fakeTap) SetInterceptedModifierKeys(
	_ []string,
) {
	f.record("SetInterceptedModifierKeys")
}
func (f *fakeTap) SetStickyModifierToggle(_ bool) { f.record("SetStickyModifierToggle") }
func (f *fakeTap) SetPassthroughCallback(_ tap.PassthroughCallback) {
	f.record("SetPassthroughCallback")
}

func (f *fakeTap) SetKeyboardLayout(_ string) bool { f.record("SetKeyboardLayout"); return true }
func (f *fakeTap) PostModifierEvent(_ string, _ bool) {
	f.record("PostModifierEvent")
}

func (f *fakeTap) record(method string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.counts[method]++
}

// count reports how many times a method was called.
func (f *fakeTap) count(method string) int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.counts[method]
}

// total reports how many tap methods were called in all.
func (f *fakeTap) total() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	sum := 0
	for _, calls := range f.counts {
		sum += calls
	}

	return sum
}

var _ tap.Tap = (*fakeTap)(nil)

// TestAdapter_DestroyDrainUnlocked tests the lock order in
// `internal/app/modes/AGENTS.md`. Nothing holding the adapter's mu may wait on
// anything that takes the handler's mu.
//
// The tap's dispatcher delivers into HandleKeyPress, which takes h.mu and pushes
// passthrough lists back through this adapter. Holding the adapter lock across
// the drain deadlocks a shutdown that races a focus change.
func TestAdapter_DestroyDrainUnlocked(t *testing.T) {
	t.Parallel()

	fake := newFakeTap()
	adapter := eventtap.NewAdapter(fake, nil)

	fake.onDestroy = func() {
		pushed := make(chan struct{})

		go func() {
			defer close(pushed)

			adapter.SetModifierPassthrough(true, nil)
		}()

		select {
		case <-pushed:
		case <-time.After(blockedCallTimeout):
			t.Error(
				"a passthrough push blocked while the tap was being torn down: " +
					"Destroy is holding the adapter lock across the dispatcher wait",
			)
		}
	}

	adapter.Destroy()
}

func TestAdapter_DestroySecondCaller(t *testing.T) {
	t.Parallel()

	fake := newFakeTap()
	adapter := eventtap.NewAdapter(fake, nil)

	teardownEntered := make(chan struct{})
	releaseTeardown := make(chan struct{})

	fake.onDestroy = func() {
		close(teardownEntered)
		<-releaseTeardown
	}

	firstReturned := make(chan struct{})

	go func() {
		defer close(firstReturned)

		adapter.Destroy()
	}()

	<-teardownEntered

	secondReturned := make(chan struct{})

	go func() {
		defer close(secondReturned)

		adapter.Destroy()
	}()

	select {
	case <-secondReturned:
		t.Fatal("a second Destroy returned while the tap was still being torn down")
	case <-time.After(50 * time.Millisecond):
	}

	close(releaseTeardown)

	select {
	case <-secondReturned:
	case <-time.After(blockedCallTimeout):
		t.Fatal("the second Destroy never returned after the teardown finished")
	}

	<-firstReturned

	adapter.Destroy()

	if got := fake.count("Destroy"); got != 1 {
		t.Fatalf("tap torn down %d times, want 1", got)
	}
}

// TestAdapter_CallsAfterDestroy matters on macOS, where
// a late call would use the handle Destroy freed.
func TestAdapter_CallsAfterDestroy(t *testing.T) {
	t.Parallel()

	fake := newFakeTap()
	adapter := eventtap.NewAdapter(fake, nil)

	adapter.Destroy()

	err := adapter.Enable(context.Background())
	if err != nil {
		t.Fatalf("Enable after Destroy reported %v, want no error", err)
	}

	err = adapter.Disable(context.Background())
	if err != nil {
		t.Fatalf("Disable after Destroy reported %v, want no error", err)
	}

	adapter.SetHotkeys([]string{"a"})
	adapter.SetModifierPassthrough(true, []string{"cmd+q"})
	adapter.SetInterceptedModifierKeys([]string{"cmd+q"})
	adapter.SetStickyModifierToggle(true)
	adapter.SetPassthroughCallback(func() {})

	if adapter.IsEnabled() {
		t.Fatal("adapter reports enabled after Destroy")
	}

	if got := fake.total(); got != 1 {
		t.Fatalf("tap reached %d times, want 1 (the teardown itself)", got)
	}
}
