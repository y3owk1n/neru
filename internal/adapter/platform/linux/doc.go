//go:build linux

// Package linux implements ports.SystemPort for X11, wlroots Wayland and KDE
// Wayland, plus the cgo bridge for the C sources here. The live backend is
// picked at runtime by platform.DetectLinuxBackend, since build tags can't
// tell KDE from wlroots. File layout is in docs/contributing/porting.md.
//
// Tagged plain `linux` so CGO_ENABLED=0 builds still get a package comment.
// Untagged would break analysis on other hosts, since the .c files need cgo.
package linux
