package tap

import (
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
)

// KeyTimer logs, at debug level, how long each mode key took from tap read to
// end of handling. Used by Linux and Windows. macOS times keys in its native
// bridge. The zero value times nothing.
type KeyTimer struct {
	logger *zap.Logger
}

// NewKeyTimer returns a timer for logger, or a no-op one when debug is off.
func NewKeyTimer(logger *zap.Logger) KeyTimer {
	if logger == nil || !logger.Core().Enabled(zap.DebugLevel) {
		return KeyTimer{}
	}

	return KeyTimer{logger: logger.Named("keytiming")}
}

// Stamp returns the read time of key. Zero when timing is off and for key
// releases and modifier toggles. Call it on the reading thread.
func (t KeyTimer) Stamp(key string) time.Duration {
	if t.logger == nil ||
		strings.HasPrefix(key, keyvocab.KeyUpPrefix) ||
		strings.HasPrefix(key, keyvocab.ModifierTogglePrefix) {
		return 0
	}

	return keyClock()
}

// Begin returns the time handling began, or zero when read is zero.
func (t KeyTimer) Begin(read time.Duration) time.Duration {
	if read == 0 {
		return 0
	}

	return keyClock()
}

// End logs the key's timing. A zero read logs nothing.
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
