//go:build darwin

package darwin

/*
#include <stdlib.h>
*/
import "C"

import "unsafe"

// FreeCString frees a C string from C.CString. Nil your pointer after.
func FreeCString(ptr unsafe.Pointer) {
	if ptr != nil {
		C.free(ptr)
	}
}

// Malloc allocates size bytes on the C heap, outside the GC, so C can keep it
// across async dispatch. Release with Free.
func Malloc(size uintptr) unsafe.Pointer {
	return C.malloc(C.size_t(size))
}

// Free releases memory allocated by Malloc. Safe to call with nil.
func Free(ptr unsafe.Pointer) {
	if ptr != nil {
		C.free(ptr)
	}
}
