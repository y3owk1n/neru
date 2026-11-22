// Package vision implements ports.VisionPort, OCR-based element detection for
// hints.
//
// Used only when hints.strategy is "vision". adapter_darwin.go captures with
// ScreenCaptureKit and adapter_linux.go with wlr-screencopy or XGetImage. Both
// read text with yomi (yomi_read.go) and find buttons with the contour
// detector (detect_elements.go, rectangles.go), then heuristics.go assigns
// roles. adapter_windows.go uses BitBlt and Windows.Media.Ocr and finds
// buttons the same way. adapter_other.go refuses everything.
//
// The contour and segment subpackages are pure Go detectors fed a frame from
// each platform's capture (targets.go).
//
// Pixels and recognized text are screen content. Never log them, write them
// to disk, or keep them past the call. Native buffers are wiped before release.
package vision
