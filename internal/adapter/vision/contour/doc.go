// Package contour finds button, icon and text boxes in an RGBA frame. It is a
// port of wl-kbptr's detector (https://github.com/moverest/wl-kbptr, MIT),
// heuristics included. Pure Go, so it builds with CGO_ENABLED=0. Callers
// supply the frame and map boxes back to global coordinates.
//
// The frame is screen content. Nothing here logs, copies or keeps the pixels.
package contour
