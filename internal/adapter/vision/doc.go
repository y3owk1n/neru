// Package vision implements ports.VisionPort, OCR-based element detection for
// hints.
//
// Used only when hints.strategy is "vision". adapter_darwin.go runs the macOS
// Vision framework (text, rectangles, saliency) and heuristics.go assigns
// roles. adapter_linux.go captures with wlr-screencopy or XGetImage and reads
// with tesseract (platform/linux/ocr.c). adapter_windows.go uses BitBlt and
// Windows.Media.Ocr. Both find buttons with the contour detector
// (rectangles.go). adapter_other.go refuses everything.
//
// The contour and segment subpackages are pure Go detectors fed a frame from
// each platform's capture (targets.go).
//
// Pixels and recognized text are screen content. Never log them, write them
// to disk, or keep them past the call. Native buffers are wiped before release.
package vision
