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

// keyClock reads the performance counter (tens of ns). Go's Windows clock
// ticks at 0.34 ms or coarser, too coarse for key timing.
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

// discardCall drops a proc's results. The counter can't fail on supported
// Windows versions.
func discardCall(uintptr, uintptr, error) {}
