// Package segment finds hint targets from a frame's pixels alone, with no
// accessibility tree, OCR or model. UI is flat color plus glyphs, so it skips
// blur and dilation. It marks sharp color steps, joins touching ink into
// blobs, drops rules, treats a shell around something as one control, and
// groups glyphs into words split by gap and ink color. Photos are read again
// at a higher threshold to find what is drawn on them.
//
// Pure Go, so it builds with CGO_ENABLED=0. Callers supply the frame and map
// boxes back to global coordinates.
//
// The frame is screen content. Nothing here logs or keeps the pixels.
package segment
