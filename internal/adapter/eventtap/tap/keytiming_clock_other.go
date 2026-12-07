//go:build !windows

package tap

import "time"

var keyClockStart = time.Now()

// keyClock reads Go's monotonic clock, which is fine enough here.
func keyClock() time.Duration {
	return time.Since(keyClockStart)
}
