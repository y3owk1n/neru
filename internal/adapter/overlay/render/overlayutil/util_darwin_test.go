//go:build darwin

package overlayutil

import (
	"runtime"
	"testing"
	"time"

	"go.uber.org/zap"
)

func TestCallbackManagerCleanup_LockOrder(t *testing.T) {
	manager := NewCallbackManager(zap.NewNop())

	var allocatedID uint64
	if started := manager.StartResizeOperation(func(id uint64, _ uint64) {
		allocatedID = id
	}); !started {
		t.Fatal("expected resize operation to start")
	}

	// Release the ID now so the 30 second release timer doesn't leak state
	// into other tests. releaseCallbackID is idempotent.
	t.Cleanup(func() { releaseCallbackID(allocatedID) })

	// Hold registry lock to force Cleanup to wait at the registry phase.
	callbackManagerRegistryMu.Lock()
	// Hold callbackMu so Cleanup goroutine lines up on this lock first.
	manager.callbackMu.Lock()

	done := make(chan struct{})
	go func() {
		manager.Cleanup()
		close(done)
	}()

	// Let Cleanup proceed past callbackMu.
	manager.callbackMu.Unlock()
	// We still hold callbackManagerRegistryMu, so Cleanup blocks there after
	// releasing callbackMu. TryLock succeeding proves that order. The
	// deadline is only a safety net.
	acquired := false

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if manager.callbackMu.TryLock() {
			manager.callbackMu.Unlock()

			acquired = true

			break
		}

		runtime.Gosched()
	}

	if !acquired {
		t.Fatal("cleanup appears to hold callbackMu while waiting for registry lock")
	}
	callbackManagerRegistryMu.Unlock()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("cleanup did not complete after releasing registry lock")
	}
}
