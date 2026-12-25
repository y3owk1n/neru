//go:build darwin

package darwin

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/darwin"
)

func TestEventTapEnqueueKey_FullQueue(t *testing.T) {
	blockCh := make(chan struct{})

	var callbackStarted atomic.Int32

	eventTap := &EventTap{
		logger:       zap.NewNop(),
		callback:     func(string) { callbackStarted.Add(1); <-blockCh },
		queue:        newUnboundedQueue(),
		stopDispatch: make(chan struct{}),
	}
	eventTap.startDispatcher()

	defer eventTap.stopDispatcher()

	eventTap.enqueueKey("first", "", darwin.KeyStamp{})

	deadline := time.Now().Add(200 * time.Millisecond)

	for callbackStarted.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(1 * time.Millisecond)
	}

	if callbackStarted.Load() == 0 {
		t.Fatal("callback did not start in time")
	}

	// Enqueueing into the unbounded queue never blocks, even with the consumer
	// blocked.
	eventTap.enqueueKey("second", "", darwin.KeyStamp{})

	start := time.Now()

	eventTap.enqueueKey("third", "", darwin.KeyStamp{})

	if time.Since(start) > 25*time.Millisecond {
		t.Fatal("enqueueKey blocked")
	}

	close(blockCh)
}

func TestEventTapEnqueuePassthrough_Order(t *testing.T) {
	var (
		receivedMu sync.Mutex
		received   []string
		done       = make(chan struct{})
	)

	eventTap := &EventTap{
		logger:       zap.NewNop(),
		queue:        newUnboundedQueue(),
		stopDispatch: make(chan struct{}),
	}
	eventTap.startDispatcher()

	defer eventTap.stopDispatcher()

	appendEvent := func(value string) {
		receivedMu.Lock()
		defer receivedMu.Unlock()

		received = append(received, value)
		if len(received) == 6 {
			select {
			case <-done:
			default:
				close(done)
			}
		}
	}

	eventTap.callback = func(key string) {
		appendEvent("key:" + key)
	}

	eventTap.enqueueKey("u", "", darwin.KeyStamp{})
	eventTap.enqueuePassthrough(func() {
		appendEvent("passthrough:first")
	})
	eventTap.enqueueKey("i", "", darwin.KeyStamp{})
	eventTap.enqueuePassthrough(func() {
		appendEvent("passthrough:second")
	})
	eventTap.enqueueKey("j", "", darwin.KeyStamp{})
	eventTap.enqueueKey("k", "", darwin.KeyStamp{})

	select {
	case <-done:
	case <-time.After(300 * time.Millisecond):
		t.Fatal("did not receive all callbacks in time")
	}

	receivedMu.Lock()
	defer receivedMu.Unlock()

	expected := []string{
		"key:u",
		"passthrough:first",
		"key:i",
		"passthrough:second",
		"key:j",
		"key:k",
	}

	if len(received) != len(expected) {
		t.Fatalf("received %d callbacks, want %d", len(received), len(expected))
	}

	for index := range expected {
		if received[index] != expected[index] {
			t.Fatalf(
				"callback order mismatch at index %d: got %q, want %q",
				index,
				received[index],
				expected[index],
			)
		}
	}
}

// TestEventTap_DestroyInFlightKey is the darwin side of
// eventtap.Adapter.Destroy's lock rule. stopDispatcher joins the dispatch
// goroutine, so Destroy lasts as long as the key being delivered into the mode
// handler under its lock. The adapter must not hold its lock across this call.
//
// Unlike the Linux twin, this doesn't re-enter the tap from the callback.
// handleKeyCallback releases callbackMu before invoking, and Destroy takes it
// only after the join, so the dispatcher takes no tap lock.
func TestEventTap_DestroyInFlightKey(t *testing.T) {
	for _, test := range []struct {
		name  string
		typed bool
	}{{name: "plain"}, {name: "typed", typed: true}} {
		t.Run(test.name, func(t *testing.T) {
			callbackEntered := make(chan struct{})
			releaseCallback := make(chan struct{})

			deliver := func() {
				close(callbackEntered)
				<-releaseCallback
			}

			eventTap := &EventTap{
				logger:       zap.NewNop(),
				callback:     func(string) { deliver() },
				queue:        newUnboundedQueue(),
				stopDispatch: make(chan struct{}),
			}
			if test.typed {
				eventTap.typedCallback = func(_, _ string) { deliver() }
			}

			eventTap.startDispatcher()

			eventTap.enqueueKey("u", "", darwin.KeyStamp{})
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
				t.Fatal("Destroy never returned after the key finished being delivered")
			}
		})
	}
}

// A Shift chord carries the character it types to the typed handler. German
// Shift+2 types ", where the US table says @.
func TestEventTap_SetTypedHandler(t *testing.T) {
	type typed struct{ key, text string }

	arrived := make(chan typed, 1)

	eventTap := &EventTap{
		logger:       zap.NewNop(),
		callback:     func(string) { t.Error("the plain callback ran while a typed handler was set") },
		queue:        newUnboundedQueue(),
		stopDispatch: make(chan struct{}),
	}
	eventTap.SetTypedHandler(func(key, text string) { arrived <- typed{key, text} })
	eventTap.startDispatcher()

	defer eventTap.stopDispatcher()

	eventTap.enqueueKey("Shift+2", `"`, darwin.KeyStamp{})

	select {
	case got := <-arrived:
		if want := (typed{"Shift+2", `"`}); got != want {
			t.Errorf("typed handler got %+v, want %+v", got, want)
		}
	case <-time.After(time.Second):
		t.Fatal("the key never reached the typed handler")
	}
}

func TestPrintableText(t *testing.T) {
	tests := []struct {
		name, text, want string
	}{
		{"quote", `"`, `"`},
		{"umlaut", "Ü", "Ü"},
		{"none", "", ""},
		{"tab", "\t", ""},
		{"return", "\r", ""},
		{"space", " ", ""},
		{"escape", "\x1b", ""},
		{"delete", "\x7f", ""},
		{"key name", "Return", ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := printableText(test.text); got != test.want {
				t.Errorf("printableText(%q) = %q, want %q", test.text, got, test.want)
			}
		})
	}
}
