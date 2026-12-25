//go:build darwin

package overlayutil

import (
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/logonce"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/darwin"
)

// WarnLatch re-exports logonce.Latch for the darwin render components.
// Importing logonce directly there makes goimports and gci disagree.
type WarnLatch = logonce.Latch

const (
	// DefaultCallbackMapSize is the default size for callback maps.
	DefaultCallbackMapSize = 8
	// DefaultCallbackTimeout is the default timeout for callbacks.
	DefaultCallbackTimeout = 2 * time.Second
	// DefaultCallbackIDStoreCapacity is the default initial capacity for the callback ID pool.
	DefaultCallbackIDStoreCapacity = 1024
	// StaleCallbackGracePeriod is how long a timed out or canceled callback ID
	// stays allocated, so a late C callback still hits a generation mismatch.
	StaleCallbackGracePeriod = 30 * time.Second
)

// registryEntry holds the manager and its generation for validation.
type registryEntry struct {
	manager    *CallbackManager
	generation uint64
}

var (
	// globalGeneration is process wide, so a reused callback ID never matches
	// a stale C callback from another manager.
	globalGeneration atomic.Uint64

	// Global registry mapping callback IDs to registryEntry (manager + generation).
	callbackManagerRegistry   = make(map[uint64]registryEntry)
	callbackManagerRegistryMu sync.RWMutex

	// freeCallbackIDs is a pool of available callback IDs for reuse.
	freeCallbackIDs   []uint64
	freeCallbackIDsMu sync.Mutex

	// allocatedCallbackIDs prevents releasing an ID twice.
	allocatedCallbackIDs   = make(map[uint64]bool)
	allocatedCallbackIDsMu sync.Mutex
)

// CallbackContext holds both the callback ID and its generation for validation.
type CallbackContext struct {
	CallbackID uint64
	Generation uint64
}

func init() {
	freeCallbackIDs = make([]uint64, 0, DefaultCallbackIDStoreCapacity)
	for i := range uint64(DefaultCallbackIDStoreCapacity) {
		freeCallbackIDs = append(freeCallbackIDs, i)
	}
}

// releaseCallbackID returns callbackID to the free pool and drops it from the
// registry. Releasing an unallocated ID does nothing.
func releaseCallbackID(callbackID uint64) {
	allocatedCallbackIDsMu.Lock()

	if !allocatedCallbackIDs[callbackID] {
		allocatedCallbackIDsMu.Unlock()
		return
	}

	delete(allocatedCallbackIDs, callbackID)
	allocatedCallbackIDsMu.Unlock()

	callbackManagerRegistryMu.Lock()
	delete(callbackManagerRegistry, callbackID)
	callbackManagerRegistryMu.Unlock()

	freeCallbackIDsMu.Lock()

	freeCallbackIDs = append(freeCallbackIDs, callbackID)

	freeCallbackIDsMu.Unlock()
}

// deferredReleaseCallbackID releases callbackID after StaleCallbackGracePeriod.
// Used on timeout and cancel. If the C callback completes first, the release
// does nothing.
func deferredReleaseCallbackID(callbackID uint64) {
	time.AfterFunc(StaleCallbackGracePeriod, func() {
		releaseCallbackID(callbackID)
	})
}

// CompleteGlobalCallback completes a callback from C by ID. A stale
// generation is ignored.
func CompleteGlobalCallback(callbackID uint64, expectedGeneration uint64) {
	callbackManagerRegistryMu.Lock()

	entry, ok := callbackManagerRegistry[callbackID]

	if !ok {
		callbackManagerRegistryMu.Unlock()

		return
	}

	// ID was reused.
	if entry.generation != expectedGeneration {
		callbackManagerRegistryMu.Unlock()

		return
	}

	delete(callbackManagerRegistry, callbackID)
	callbackManagerRegistryMu.Unlock()

	entry.manager.CompleteCallback(callbackID)

	releaseCallbackID(callbackID)
}

// CallbackIDToPointer allocates a CallbackContext on the C heap, so C can keep
// it across async dispatch. Native code only passes it back, so this struct is
// the only layout declaration. The C callback must call FreeCallbackContext.
func CallbackIDToPointer(callbackID uint64, generation uint64) unsafe.Pointer {
	ptr := darwin.Malloc(unsafe.Sizeof(CallbackContext{}))
	if ptr == nil {
		return nil
	}

	*(*CallbackContext)(ptr) = CallbackContext{CallbackID: callbackID, Generation: generation}

	return ptr
}

// FreeCallbackContext frees a context from CallbackIDToPointer. Call it once
// per allocation. Nil is fine.
func FreeCallbackContext(ptr unsafe.Pointer) {
	darwin.Free(ptr)
}

// CallbackManager manages asynchronous callbacks for overlay operations.
type CallbackManager struct {
	component   string
	logger      *zap.Logger
	callbackMap map[uint64]chan struct{}
	callbackMu  sync.Mutex
	cancelCh    chan struct{}
	cleanupOnce sync.Once
}

// NewCallbackManager creates a new callback manager.
func NewCallbackManager(logger *zap.Logger) *CallbackManager {
	return &CallbackManager{
		logger:      logger,
		callbackMap: make(map[uint64]chan struct{}, DefaultCallbackMapSize),
		cancelCh:    make(chan struct{}),
	}
}

// SetComponent sets the component name used in cleanup logs.
func (c *CallbackManager) SetComponent(name string) {
	c.component = name
}

// StartResizeOperation starts a resize with callback tracking. It returns
// false when the ID pool is empty, and the caller should resize without a
// callback.
func (c *CallbackManager) StartResizeOperation(callbackFunc func(uint64, uint64)) bool {
	done := make(chan struct{})

	freeCallbackIDsMu.Lock()

	if len(freeCallbackIDs) == 0 {
		freeCallbackIDsMu.Unlock()

		if c.logger != nil {
			c.logger.Warn("Overlay resize callback pool exhausted; resizing without a callback")
		}

		return false
	}

	callbackID := freeCallbackIDs[len(freeCallbackIDs)-1]
	freeCallbackIDs = freeCallbackIDs[:len(freeCallbackIDs)-1]

	freeCallbackIDsMu.Unlock()

	allocatedCallbackIDsMu.Lock()

	allocatedCallbackIDs[callbackID] = true

	allocatedCallbackIDsMu.Unlock()

	currentGeneration := globalGeneration.Add(1)

	c.callbackMu.Lock()
	c.callbackMap[callbackID] = done
	c.callbackMu.Unlock()

	callbackManagerRegistryMu.Lock()

	callbackManagerRegistry[callbackID] = registryEntry{
		manager:    c,
		generation: currentGeneration,
	}

	callbackManagerRegistryMu.Unlock()

	if c.logger != nil {
		c.logger.Debug(
			"Overlay resize started",
			zap.Uint64("callback_id", callbackID),
			zap.Uint64("generation", currentGeneration),
		)
	}

	callbackFunc(callbackID, currentGeneration)

	go c.handleResizeCallback(callbackID, currentGeneration, done)

	return true
}

// CompleteCallback marks a callback as complete.
func (c *CallbackManager) CompleteCallback(callbackID uint64) {
	c.callbackMu.Lock()

	if done, ok := c.callbackMap[callbackID]; ok {
		close(done)
		delete(c.callbackMap, callbackID)
	}

	c.callbackMu.Unlock()
}

// Cleanup cancels pending callbacks and stops background goroutines. Call it
// when the overlay is destroyed. Safe to call more than once.
func (c *CallbackManager) Cleanup() {
	c.cleanupOnce.Do(func() {
		close(c.cancelCh)

		// Take callbackMu, then the registry lock, never both at once.
		var callbackIDs []uint64

		c.callbackMu.Lock()
		callbackIDs = make([]uint64, 0, len(c.callbackMap))

		for id := range c.callbackMap {
			callbackIDs = append(callbackIDs, id)
		}

		c.callbackMap = make(map[uint64]chan struct{})
		c.callbackMu.Unlock()

		callbackManagerRegistryMu.Lock()
		for _, id := range callbackIDs {
			if entry, ok := callbackManagerRegistry[id]; ok && entry.manager == c {
				delete(callbackManagerRegistry, id)
			}
		}
		callbackManagerRegistryMu.Unlock()

		if c.logger != nil {
			c.logger.Debug("Overlay callback manager cleaned up",
				zap.String("component", c.component))
		}
	})
}

// handleResizeCallback manages the callback lifecycle.
func (c *CallbackManager) handleResizeCallback(
	callbackID uint64,
	generation uint64,
	done chan struct{},
) {
	timer := time.NewTimer(DefaultCallbackTimeout)
	defer timer.Stop()

	select {
	case <-done:
		// Completed. The callback already cleaned up.
	case <-timer.C:
		// The callback likely failed.
		c.callbackMu.Lock()
		delete(c.callbackMap, callbackID)
		c.callbackMu.Unlock()

		deferredReleaseCallbackID(callbackID)

		if c.logger != nil {
			c.logger.Debug(
				"Overlay resize callback timed out; deferring its ID release",
				zap.Uint64("callback_id", callbackID),
				zap.Uint64("generation", generation),
			)
		}
	case <-c.cancelCh:
		c.callbackMu.Lock()
		delete(c.callbackMap, callbackID)
		c.callbackMu.Unlock()

		deferredReleaseCallbackID(callbackID)

		if c.logger != nil {
			c.logger.Debug(
				"Overlay resize callback canceled during cleanup; deferring its ID release",
				zap.Uint64("callback_id", callbackID),
				zap.Uint64("generation", generation),
			)
		}
	}
}
