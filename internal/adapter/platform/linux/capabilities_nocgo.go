//go:build linux && !cgo

package linux

// nativeBackendsCompiledIn reports whether the X11 and wlroots client stacks
// are in this binary. See capabilities_cgo.go.
const nativeBackendsCompiledIn = false
