//go:build windows

package windows

// Windows silently removes a WH_KEYBOARD_LL hook whose procedure overruns
// LowLevelHooksTimeout, and keys then reach the focused app while Neru thinks a
// mode has them. So the hook procedure classifies and returns, and one
// dispatcher goroutine delivers to the handler in order, like the macOS and
// Linux taps. A regression shows only on a Windows desktop with a slow hint
// refresh (ADR 0011).

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/y3owk1n/neru/internal/domain/keyvocab"
)

// newTestTap builds a tap whose dispatcher is stopped when the test ends.
func newTestTap(t *testing.T) *EventTap {
	t.Helper()

	eventTap := NewEventTap(nil, nil)
	t.Cleanup(eventTap.Destroy)

	return eventTap
}

func TestEventTap_BlockedHandler(t *testing.T) {
	t.Parallel()

	eventTap := newTestTap(t)

	handlerEntered := make(chan struct{})
	releaseHandler := make(chan struct{})

	eventTap.SetHandler(func(string) {
		close(handlerEntered)
		<-releaseHandler
	})

	t.Cleanup(func() { close(releaseHandler) })

	returned := make(chan bool, 1)

	go func() { returned <- eventTap.handleKey("a", "", false) }()

	select {
	case <-handlerEntered:
	case <-time.After(time.Second):
		t.Fatal("the key never reached the handler")
	}

	select {
	case consumed := <-returned:
		if !consumed {
			t.Error("a bare key was handed to the application instead of consumed")
		}
	case <-time.After(time.Second):
		t.Fatal("handleKey waited on the handler: Windows would have removed the hook")
	}
}

func TestEventTap_DispatchKeyOrder(t *testing.T) {
	t.Parallel()

	eventTap := newTestTap(t)

	keys := []string{"h", "i", "n", "t", "s"}
	arrived := make(chan string, len(keys))

	var inFlight atomic.Int32

	eventTap.SetHandler(func(key string) {
		if inFlight.Add(1) != 1 {
			t.Error("the handler was entered concurrently")
		}

		time.Sleep(time.Millisecond)
		inFlight.Add(-1)

		arrived <- key
	})

	for _, key := range keys {
		eventTap.handleKey(key, "", false)
	}

	for index, want := range keys {
		select {
		case got := <-arrived:
			if got != want {
				t.Fatalf("key %d arrived as %q, want %q: order was not kept", index, got, want)
			}
		case <-time.After(time.Second):
			t.Fatalf("key %d never arrived", index)
		}
	}
}

// A key carries the character the hook read for it to the typed handler.
// German Shift+2 types ", where the US table says @.
func TestEventTap_SetTypedHandler(t *testing.T) {
	t.Parallel()

	eventTap := newTestTap(t)

	type typed struct{ key, text string }

	arrived := make(chan typed, 1)

	eventTap.SetHandler(
		func(string) { t.Error("the plain handler ran while a typed handler was set") },
	)
	eventTap.SetTypedHandler(func(key, text string) { arrived <- typed{key, text} })

	eventTap.handleKey("shift+2", `"`, false)

	select {
	case got := <-arrived:
		if want := (typed{"shift+2", `"`}); got != want {
			t.Errorf("typed handler got %+v, want %+v", got, want)
		}
	case <-time.After(time.Second):
		t.Fatal("the key never reached the typed handler")
	}
}

func TestEventTap_DisableFromHandler(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name  string
		typed bool
	}{{name: "plain"}, {name: "typed", typed: true}} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			// A bare letter, so key normalization leaves it as written.
			const exitKey = "q"

			eventTap := newTestTap(t)
			eventTap.mu.Lock()
			eventTap.enabled = true
			eventTap.mu.Unlock()

			arrived := make(chan string, 8)
			exitDone := make(chan struct{})

			handler := func(key string) {
				arrived <- key

				if key != exitKey {
					return
				}

				hookReturned := make(chan struct{})

				go func() {
					defer close(hookReturned)

					eventTap.handleKey("x", "", false)
				}()

				select {
				case <-hookReturned:
				case <-time.After(time.Second):
					t.Error("the hook thread waited on the handler during a mode exit")
				}

				eventTap.Disable()
				close(exitDone)
			}

			if test.typed {
				eventTap.SetTypedHandler(func(key, _ string) { handler(key) })
			} else {
				eventTap.SetHandler(handler)
			}

			eventTap.handleKey(exitKey, "", false)

			select {
			case <-exitDone:
			case <-time.After(2 * time.Second):
				t.Fatal(
					"Disable from the handler never returned: the dispatcher deadlocked against itself",
				)
			}

			if got := <-arrived; got != exitKey {
				t.Fatalf("first delivery was %q, want %q", got, exitKey)
			}

			select {
			case got := <-arrived:
				t.Fatalf("%q was delivered after the mode exited", got)
			case <-time.After(50 * time.Millisecond):
			}

			if eventTap.IsEnabled() {
				t.Error("the tap reports enabled after Disable")
			}
		})
	}
}

func TestEventTap_DestroyInFlightKey(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name  string
		typed bool
	}{{name: "plain"}, {name: "typed", typed: true}} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var eventTap *EventTap

			callbackEntered := make(chan struct{})
			releaseCallback := make(chan struct{})

			deliver := func() {
				close(callbackEntered)
				<-releaseCallback

				// Blocks forever if Destroy holds et.mu across its wait.
				eventTap.SetHotkeys(nil)
			}

			eventTap = NewEventTap(func(string) { deliver() }, nil)
			if test.typed {
				eventTap.SetTypedHandler(func(_, _ string) { deliver() })
			}

			eventTap.dispatchKey("u")
			<-callbackEntered

			destroyReturned := make(chan struct{})

			go func() {
				defer close(destroyReturned)

				eventTap.Destroy()
			}()

			select {
			case <-destroyReturned:
				t.Fatal("Destroy returned while a key was still being delivered")
			case <-time.After(50 * time.Millisecond):
			}

			close(releaseCallback)

			select {
			case <-destroyReturned:
			case <-time.After(2 * time.Second):
				t.Fatal("Destroy never returned: the dispatcher is parked on a lock Destroy holds")
			}
		})
	}
}

func TestEventTap_ModifierRepeat(t *testing.T) {
	t.Parallel()

	eventTap := newTestTap(t)
	eventTap.SetStickyModifierToggle(true)

	arrived := make(chan string, 8)
	eventTap.SetHandler(func(key string) { arrived <- key })

	// Windows repeats a held modifier's down.
	for range 3 {
		eventTap.handleKey("Ctrl", "", false)
	}

	eventTap.handleKey("Ctrl", "", true)

	want := []string{"__modifier_ctrl_down", "__modifier_ctrl_up"}
	for index, wantKey := range want {
		select {
		case got := <-arrived:
			if got != wantKey {
				t.Fatalf("event %d = %q, want %q", index, got, wantKey)
			}
		case <-time.After(time.Second):
			t.Fatalf("event %d never arrived", index)
		}
	}

	select {
	case extra := <-arrived:
		t.Fatalf("got %q after the release, want each repeat dropped", extra)
	case <-time.After(50 * time.Millisecond):
	}
}

// A dead key has no name. It goes to the app but still ends a modifier tap.
func TestEventTap_UnnamedKey(t *testing.T) {
	t.Parallel()

	dispatched, consumed := routedKey(t, newTestTap(t), "")

	if consumed {
		t.Fatal("an unnamed key was consumed, want it passed to the app")
	}

	if len(dispatched) != 1 || dispatched[0] != keyvocab.UnnamedKeyEvent {
		t.Fatalf("dispatched = %v, want only %q", dispatched, keyvocab.UnnamedKeyEvent)
	}
}
