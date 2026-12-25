package vision

import (
	"runtime"
	"runtime/debug"
	"sync"
	"time"
)

// releaseDelay is the wait between the last read and returning its memory to
// the OS. ForgetLastRead skips the wait.
const releaseDelay = 2 * time.Second

// idleRelease returns freed memory to the OS once reads stop. A read allocates
// over 100 MB, and the Go runtime can keep it for minutes afterwards.
type idleRelease struct {
	mu    sync.Mutex
	timer *time.Timer
}

// schedule releases memory after delay, off the caller's goroutine. It replaces
// a release that waits.
func (r *idleRelease) schedule(delay time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.timer == nil {
		r.timer = time.AfterFunc(delay, releaseMemory)

		return
	}

	r.timer.Reset(delay)
}

// releaseMemory collects twice, since yomi's sync.Pool buffers outlive the
// first collection.
func releaseMemory() {
	runtime.GC()
	debug.FreeOSMemory()
}
