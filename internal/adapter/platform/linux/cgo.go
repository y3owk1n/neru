//go:build linux && cgo

// Builds the C sources in this directory. Other packages link them by blank
// importing this package. The package comment is in doc.go.

package linux

/*
#cgo linux pkg-config: x11 xtst xrandr wayland-client xkbcommon cairo xrender xfixes xext fontconfig
*/
import "C"
