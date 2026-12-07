//go:build darwin

package darwin

/*
#include <CoreFoundation/CoreFoundation.h>
#include <dispatch/dispatch.h>

// Runs the main run loop for at most `seconds` and returns the CFRunLoopRunResult.
static int neruRunMainLoopSlice(double seconds) {
	return (int)CFRunLoopRunInMode(kCFRunLoopDefaultMode, seconds, false);
}

static void neruStopMainLoop(void) {
	CFRunLoopStop(CFRunLoopGetMain());
}

// Queues a block that holds the main thread until neruReleaseMainQueue is
// called with the returned handle, or `limitSeconds` pass. The handle owns a +1
// reference that neruReleaseMainQueue takes back, so call it exactly once.
static void *neruBlockMainQueue(double limitSeconds) {
	dispatch_semaphore_t released = dispatch_semaphore_create(0);
	dispatch_async(dispatch_get_main_queue(), ^{
		dispatch_semaphore_wait(released, dispatch_time(DISPATCH_TIME_NOW, (int64_t)(limitSeconds * NSEC_PER_SEC)));
	});
	return (__bridge_retained void *)released;
}

static void neruReleaseMainQueue(void *handle) {
	dispatch_semaphore_t released = (__bridge_transfer dispatch_semaphore_t)handle;
	dispatch_semaphore_signal(released);
}
*/
import "C"

import (
	"sync"
	"time"
)

// mainLoopSlice bounds one run loop pump before re-checking if tests finished.
const mainLoopSlice = 100 * time.Millisecond

// blockMainQueueLimit caps how long BlockMainQueueForTesting holds the main
// thread if a failed test never releases it.
const blockMainQueueLimit = 30 * time.Second

// cfRunLoopRunFinished mirrors kCFRunLoopRunFinished, returned at once when the
// mode has no sources.
const cfRunLoopRunFinished = 1

// RunMainLoopForTesting runs testMain on a goroutine while the caller runs the
// CoreFoundation main run loop. Native work (keymaps, CGEventTap) goes to the
// main queue, which only drains while that loop runs. A `go test` binary never
// starts it, so dispatch_async times out and dispatch_sync deadlocks. Use from
// TestMain with the main thread locked in an init:
//
//	func init() { runtime.LockOSThread() }
//
//	func TestMain(m *testing.M) { os.Exit(darwin.RunMainLoopForTesting(m.Run)) }
func RunMainLoopForTesting(testMain func() int) int {
	result := make(chan int, 1)

	go func() {
		result <- testMain()

		// Cut the current pump short so the exit code is seen at once.
		C.neruStopMainLoop()
	}()

	for {
		select {
		case code := <-result:
			return code
		default:
		}

		// An empty run loop returns at once. Sleep so we don't spin.
		if C.neruRunMainLoopSlice(C.double(mainLoopSlice.Seconds())) == cfRunLoopRunFinished {
			time.Sleep(mainLoopSlice)
		}
	}
}

// BlockMainQueueForTesting stalls the main queue until the returned release
// runs, so a test can see how off-main callers behave. Returns at once. Release
// is safe to call more than once (call it and also pass it to t.Cleanup). The
// thread frees itself after blockMainQueueLimit.
func BlockMainQueueForTesting() func() {
	handle := C.neruBlockMainQueue(C.double(blockMainQueueLimit.Seconds()))

	var once sync.Once

	return func() { once.Do(func() { C.neruReleaseMainQueue(handle) }) }
}
