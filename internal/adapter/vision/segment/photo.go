package segment

// At the UI threshold a photo is one dense blob that swallows what is drawn
// on it. Such blobs are read again at a threshold where only overlays
// (desktop icons, buttons, player controls) count as ink.
const (
	// overlayStep is the per-channel step that still counts as ink on a photo.
	overlayStep = 56
	// photoFill is the fill ratio that makes an oversized blob a photo.
	// Layout containers are outlines and far sparser.
	photoFill = 0.5
)

// densePhotos marks oversized dense blobs as photos and reports whether any
// were found.
//
//nolint:varnamelen // blob indices and box sides read as the geometry writes them
func densePhotos(blobs []blob, lim limits) ([]bool, bool) {
	photos := make([]bool, len(blobs))
	found := false

	for i := range blobs {
		b := &blobs[i]
		w, h := b.width(), b.height()

		if (w > lim.maxPictureSide || h > lim.maxPictureSide) &&
			float64(b.count) >= photoFill*float64(w*h) {
			photos[i], found = true, true
		}
	}

	return photos, found
}

// remaskPhotos re-marks photo pixels, keeping only steps of at least
// overlayStep. Overlays clear it, photo texture mostly doesn't. A window on a
// wallpaper is separate blobs and keeps its mask.
//
//nolint:varnamelen // pixel kernel: coordinates read as the algorithm writes them
func remaskPhotos(steps []uint8, mask []bool, width int, ink runMap, photos []bool) {
	for y := range len(ink.rowStart) - 1 {
		for _, r := range ink.runs[ink.rowStart[y]:ink.rowStart[y+1]] {
			if !photos[r.label] {
				continue
			}

			for x := int(r.x0); x <= int(r.x1); x++ {
				mask[y*width+x] = steps[y*width+x] >= overlayStep
			}
		}
	}
}
