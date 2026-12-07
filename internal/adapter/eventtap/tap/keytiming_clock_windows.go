//go:build windows

package tap

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32                      = windows.NewLazySystemDLL("kernel32.dll")
	procQueryPerformanceCounter   = kernel32.NewProc("QueryPerformanceCounter")
	procQueryPerformanceFrequency = kernel32.NewProc("QueryPerformanceFrequency")

	counterFrequency = queryCounter(procQueryPerformanceFrequency)
)

// keyClock reads the performance counter, which moves in tens of nanoseconds.
// Go's clock on Windows moves in steps of 0.34 ms or more, coarser than the
// segments a key is split into.
func keyClock() time.Duration {
	count := queryCounter(procQueryPerformanceCounter)

	return time.Duration(count/counterFrequency*int64(time.Second) +
		count%counterFrequency*int64(time.Second)/counterFrequency)
}

func queryCounter(proc *windows.LazyProc) int64 {
	var value int64

	discardCall(proc.Call(uintptr(unsafe.Pointer(&value))))

	return value
}

// discardCall drops a proc's results. The counter cannot fail on any Windows
// Neru runs on.
func discardCall(uintptr, uintptr, error) {}
