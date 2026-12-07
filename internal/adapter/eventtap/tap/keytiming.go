package tap

import (
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/domain/keyvocab"
)

// KeyTimer logs how long each key pressed in a mode took from the tap reading
// it to the end of its handling, when debug logging is on. The Linux and
// Windows taps use it. macOS times keys in its native bridge, from the key
// event's own timestamp to the frame. The zero value times nothing.
type KeyTimer struct {
	logger *zap.Logger
}

// NewKeyTimer returns a timer that logs to logger when it logs at debug, and
// one that times nothing otherwise.
func NewKeyTimer(logger *zap.Logger) KeyTimer {
	if logger == nil || !logger.Core().Enabled(zap.DebugLevel) {
		return KeyTimer{}
	}

	return KeyTimer{logger: logger.Named("keytiming")}
}

// Stamp is when the tap read key, on the timer's own clock. It is zero when
// timing is off, and for a release or a modifier transition, which are not
// timed. A tap calls it on the thread that read the key, so with timing off it
// reads one field.
func (t KeyTimer) Stamp(key string) time.Duration {
	if t.logger == nil ||
		strings.HasPrefix(key, keyvocab.KeyUpPrefix) ||
		strings.HasPrefix(key, keyvocab.ModifierTogglePrefix) {
		return 0
	}

	return keyClock()
}

// Begin is when the handling of a key stamped at read began. It is zero when
// read is.
func (t KeyTimer) Begin(read time.Duration) time.Duration {
	if read == 0 {
		return 0
	}

	return keyClock()
}

// End logs the timing of a key stamped at read whose handling began at began.
// A zero read logs nothing.
func (t KeyTimer) End(read, began time.Duration) {
	if read == 0 {
		return
	}

	t.logger.Debug(
		"Key timed",
		zap.Duration("queue", began-read),
		zap.Duration("handle", keyClock()-read),
	)
}
