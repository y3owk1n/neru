//go:build darwin

package darwin

/*
#include "keytiming.h"
*/
import "C"

import (
	"sync/atomic"
	"time"

	"go.uber.org/zap"
)

// keyTimingHotkey is the report kind for a hotkey's activation, matching
// kKindHotkey in keytiming_darwin.m. The other kind is a key in a mode.
const keyTimingHotkey = 1

// KeyStamp is where a key was on its way to the screen, in nanoseconds on the
// clock of a CGEvent's timestamp. A zero Event means timing was off.
type KeyStamp struct {
	Event  uint64
	Entry  uint64
	Queued uint64
}

var keyTimingEnabled atomic.Bool

// SetKeyTimingEnabled turns key timing on or off. Off, it costs a few atomic
// reads per key and per frame.
func SetKeyTimingEnabled(enabled bool) {
	keyTimingEnabled.Store(enabled)
	C.NeruSetKeyTimingEnabled(C.bool(enabled))
}

// TakeKeyStamp returns the stamp of the key the running tap callback is
// handling. Call it only from Go code a tap callback calls, on that thread.
func TakeKeyStamp() KeyStamp {
	if !keyTimingEnabled.Load() {
		return KeyStamp{}
	}

	stamp := C.NeruKeyTimingTake()

	return KeyStamp{
		Event:  uint64(stamp.eventNs),
		Entry:  uint64(stamp.entryNs),
		Queued: uint64(C.NeruKeyTimingNow()),
	}
}

// KeyHandled reports a key in a mode that Go finished handling. The report is
// logged once the frame the key asked for is built, or at once when it asked
// for none. A zero stamp, taken while timing was off, reports nothing.
func KeyHandled(stamp KeyStamp) {
	if stamp.Event == 0 {
		return
	}

	C.NeruKeyTimingHandled(
		C.uint64_t(stamp.Event),
		C.uint64_t(stamp.Entry),
		C.uint64_t(stamp.Queued),
		C.NeruKeyTimingNow(),
	)
}

//export neruKeyTimingReport
func neruKeyTimingReport(kind C.int, eventNs, entryNs, queuedNs, handledNs, renderedNs C.uint64_t) {
	logger := Logger()
	if logger == nil {
		return
	}

	logger = logger.Named("keytiming")

	since := func(from, to C.uint64_t) time.Duration {
		if to < from {
			return 0
		}

		return time.Duration(to - from)
	}

	if kind == keyTimingHotkey {
		logger.Debug(
			"Hotkey timed",
			zap.Duration("tap_wait", since(eventNs, entryNs)),
			zap.Duration("to_overlay", since(entryNs, handledNs)),
			zap.Duration("render", since(handledNs, renderedNs)),
			zap.Duration("total", since(eventNs, renderedNs)),
		)

		return
	}

	fields := []zap.Field{
		zap.Duration("tap_wait", since(eventNs, entryNs)),
		zap.Duration("to_go", since(entryNs, queuedNs)),
		zap.Duration("handle", since(queuedNs, handledNs)),
		zap.Bool("drew", renderedNs != 0),
	}

	end := handledNs
	if renderedNs != 0 {
		end = renderedNs
		fields = append(fields, zap.Duration("render", since(handledNs, renderedNs)))
	}

	fields = append(fields, zap.Duration("total", since(eventNs, end)))

	logger.Debug("Key timed", fields...)
}
