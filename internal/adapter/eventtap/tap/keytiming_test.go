package tap_test

import (
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/y3owk1n/neru/internal/adapter/eventtap/tap"
	"github.com/y3owk1n/neru/internal/domain/keyvocab"
)

// TestKeyTimer_End_LogsOnlyTimedKeysAndNeverTheKey pins what the Linux and
// Windows taps log per key. Only a key pressed while debug logging is on is
// timed. A release and a modifier transition are not. The entry carries
// durations and nothing that names the key, because Neru never logs a
// keystream.
func TestKeyTimer_End_LogsOnlyTimedKeysAndNeverTheKey(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		level  zapcore.Level
		key    string
		logged bool
	}{
		{name: "key pressed at debug", level: zapcore.DebugLevel, key: "secretkey", logged: true},
		{name: "key pressed at info", level: zapcore.InfoLevel, key: "secretkey", logged: false},
		{
			name:   "release",
			level:  zapcore.DebugLevel,
			key:    keyvocab.KeyUpEvent("secretkey"),
			logged: false,
		},
		{
			name:   "modifier transition",
			level:  zapcore.DebugLevel,
			key:    keyvocab.ModifierToggleEvent("shift", true),
			logged: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			core, logs := observer.New(test.level)
			timer := tap.NewKeyTimer(zap.New(core))

			read := timer.Stamp(test.key)
			timer.End(read, timer.Begin(read))

			if got := logs.Len() == 1; got != test.logged {
				t.Fatalf("logged %d entries, want logged = %v", logs.Len(), test.logged)
			}

			if !test.logged {
				return
			}

			entry := logs.All()[0]
			if entry.Message != "Key timed" {
				t.Errorf("message = %q, want %q", entry.Message, "Key timed")
			}

			fields := entry.ContextMap()

			queue, queueOK := fields["queue"].(time.Duration)
			handle, handleOK := fields["handle"].(time.Duration)

			if !queueOK || !handleOK {
				t.Fatalf("entry lacks the queue and handle durations: %v", fields)
			}

			if queue < 0 || handle < queue {
				t.Errorf("queue = %v, handle = %v, want 0 <= queue <= handle", queue, handle)
			}

			for name, value := range fields {
				if s, ok := value.(string); ok && strings.Contains(s, "secretkey") {
					t.Errorf("field %q carries the key", name)
				}
			}
		})
	}
}
