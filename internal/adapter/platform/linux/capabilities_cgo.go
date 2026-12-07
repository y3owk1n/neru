//go:build linux && cgo

package linux

// nativeBackendsCompiledIn reports whether the X11 and wlroots client stacks
// are in this binary. Without cgo the screen, cursor and process capabilities
// are _nocgo stubs returning CodeNotSupported, and Capabilities reports that.
const nativeBackendsCompiledIn = true
