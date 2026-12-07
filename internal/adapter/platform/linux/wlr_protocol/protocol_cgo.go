//go:build linux && cgo

// Package wlr_protocol compiles the wayland-scanner generated .c files once.
// `just generate-all-protocols` regenerates them from protocol/*.xml. Go code
// whose C uses these symbols must blank-import this package. The pkg-config
// line lets the .c files find wayland-util.h.
package wlr_protocol

/*
#cgo linux pkg-config: wayland-client
*/
import "C"
