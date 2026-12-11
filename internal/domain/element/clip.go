package element

import "image"

// ClipToFrame returns the part of bounds inside frame, so a half-visible
// element is labeled, hit tested and clicked where it shows. The bool is false
// when nothing of it shows. An empty frame means unknown and returns bounds
// unchanged.
func ClipToFrame(bounds, frame image.Rectangle) (image.Rectangle, bool) {
	if frame.Empty() {
		return bounds, !bounds.Empty()
	}

	clipped := bounds.Intersect(frame)

	return clipped, !clipped.Empty()
}
