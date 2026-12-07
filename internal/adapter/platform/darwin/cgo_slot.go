//go:build darwin

package darwin

import (
	"reflect"
	"sync"
	"sync/atomic"
)

// cgoSlot holds the process-global target for a C-exported callback, shared by
// tests and every App lifetime. Each Set bumps a generation so dispatches drop
// events after a clear or replace.
type cgoSlot[T any] struct {
	mu     sync.RWMutex
	target T
	gen    atomic.Uint64
}

func (s *cgoSlot[T]) zero() T {
	var z T

	return z
}

func (s *cgoSlot[T]) isZero(v T) bool {
	return isEmptyValue(v)
}

// isEmptyValue reports whether v is unset. Nil interfaces return before
// reflect, since ValueOf(nil) is invalid.
func isEmptyValue[T any](v T) bool {
	valueAsAny := any(v)
	if valueAsAny == nil {
		return true
	}

	reflected := reflect.ValueOf(valueAsAny)
	if !reflected.IsValid() {
		return true
	}

	kind := reflected.Kind()

	if kind == reflect.Chan || kind == reflect.Func || kind == reflect.Interface ||
		kind == reflect.Map || kind == reflect.Pointer || kind == reflect.Slice {
		return reflected.IsNil()
	}

	return reflected.IsZero()
}

// Set replaces the slot target and invalidates in-flight dispatches.
func (s *cgoSlot[T]) Set(target T) {
	s.mu.Lock()
	s.target = target
	s.gen.Add(1)
	s.mu.Unlock()
}

func (s *cgoSlot[T]) snapshot() (T, uint64, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.isZero(s.target) {
		return s.zero(), 0, false
	}

	return s.target, s.gen.Load(), true
}

func (s *cgoSlot[T]) stillValid(gen uint64) bool {
	return s.gen.Load() == gen
}

// withValid invokes callback with the current target when the snapshot is still valid.
func (s *cgoSlot[T]) withValid(callback func(T)) {
	target, gen, ok := s.snapshot()
	if !ok || !s.stillValid(gen) {
		return
	}

	callback(target)
}

// dispatchIfValid invokes callback when gen is still live. It re-checks after
// the goroutine starts, in case a clear landed in between. Named so a test can
// drive that window.
func (s *cgoSlot[T]) dispatchIfValid(target T, gen uint64, callback func(T)) {
	if !s.stillValid(gen) {
		return
	}

	callback(target)
}

// withValidAsync invokes callback in a new goroutine when the snapshot is still valid.
func (s *cgoSlot[T]) withValidAsync(callback func(T)) {
	target, gen, ok := s.snapshot()
	if !ok || !s.stillValid(gen) {
		return
	}

	go s.dispatchIfValid(target, gen, callback)
}
