//go:build linux || windows

package vision

import (
	"bytes"
	"context"
	"image"
	"math"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// readFrame is a GC-owned RGBA capture.
type readFrame = *image.RGBA

func retainFrame(frame readFrame) readFrame { return frame }

func releaseFrame(readFrame) {}

// sameFrame reports two captures of the same pixels.
func sameFrame(a, b readFrame) bool {
	return a.Rect == b.Rect && bytes.Equal(a.Pix, b.Pix)
}

// The probe band is 1/probeBandDivisor of the region's height, at least
// probeBandMin. It's inset 1/probeInsetDivisor of the width on each side, at
// least probeInsetMin. The settle watch captures only the band to copy fewer
// pixels.
const (
	probeBandDivisor  = 8
	probeBandMin      = 32
	probeInsetDivisor = 20
	probeInsetMin     = 24
	// bandHalves halves a size to center the band.
	bandHalves = 2
)

// probeBand is the band through the middle of region that the watch captures.
// It skips both sides, where a fading scroll bar would keep it changing.
func probeBand(region image.Rectangle) image.Rectangle {
	height := min(max(region.Dy()/probeBandDivisor, probeBandMin), region.Dy())
	top := region.Min.Y + (region.Dy()-height)/bandHalves

	inset := max(region.Dx()/probeInsetDivisor, probeInsetMin)
	if region.Dx() <= bandHalves*inset {
		inset = 0
	}

	return image.Rect(region.Min.X+inset, top, region.Max.X-inset, top+height)
}

// bandOf copies the part of frame (a capture of region) under band, scaled
// for HiDPI. A size mismatch with the probe compares as changed, which only
// reads sooner.
func bandOf(frame readFrame, region, band image.Rectangle) readFrame {
	scaleX := float64(frame.Rect.Dx()) / float64(region.Dx())
	scaleY := float64(frame.Rect.Dy()) / float64(region.Dy())

	pixels := image.Rect(
		frame.Rect.Min.X+int(float64(band.Min.X-region.Min.X)*scaleX),
		frame.Rect.Min.Y+int(float64(band.Min.Y-region.Min.Y)*scaleY),
		frame.Rect.Min.X+int(float64(band.Max.X-region.Min.X)*scaleX),
		frame.Rect.Min.Y+int(float64(band.Max.Y-region.Min.Y)*scaleY),
	).Intersect(frame.Rect)

	copied := image.NewRGBA(image.Rect(0, 0, pixels.Dx(), pixels.Dy()))
	for row := range pixels.Dy() {
		from := frame.PixOffset(pixels.Min.X, pixels.Min.Y+row)
		copy(
			copied.Pix[row*copied.Stride:(row+1)*copied.Stride],
			frame.Pix[from:from+copied.Stride],
		)
	}

	return copied
}

// maskEdge is how far past each rect maskOut clears, for antialiased edges.
const maskEdge = 1

// maskOut zeroes the pixels of frame (a capture of shown) under drawnOn,
// given in global pixels and scaled to the frame.
func maskOut(frame readFrame, shown image.Rectangle, drawnOn []image.Rectangle) {
	if shown.Empty() {
		return
	}

	scaleX := float64(frame.Rect.Dx()) / float64(shown.Dx())
	scaleY := float64(frame.Rect.Dy()) / float64(shown.Dy())

	for _, rect := range drawnOn {
		rect = rect.Inset(-maskEdge).Intersect(shown)
		if rect.Empty() {
			continue
		}

		pixels := image.Rect(
			frame.Rect.Min.X+int(math.Floor(float64(rect.Min.X-shown.Min.X)*scaleX)),
			frame.Rect.Min.Y+int(math.Floor(float64(rect.Min.Y-shown.Min.Y)*scaleY)),
			frame.Rect.Min.X+int(math.Ceil(float64(rect.Max.X-shown.Min.X)*scaleX)),
			frame.Rect.Min.Y+int(math.Ceil(float64(rect.Max.Y-shown.Min.Y)*scaleY)),
		).Intersect(frame.Rect)

		for y := pixels.Min.Y; y < pixels.Max.Y; y++ {
			clear(frame.Pix[frame.PixOffset(pixels.Min.X, y):frame.PixOffset(pixels.Max.X, y)])
		}
	}
}

// DetectSegmentsAsRead runs the segment detector on the last fast read's frame
// for region, skipping a capture (on Linux that hides the overlay). Without a
// read it falls back to DetectSegments.
func (a *Adapter) DetectSegmentsAsRead(
	ctx context.Context,
	region image.Rectangle,
	cfg config.HintsSegmentConfig,
) ([]*element.Element, error) {
	defer a.release.schedule(releaseDelay)

	frame, _, remembered := a.lastRead.recall(region)
	if !remembered {
		return a.DetectSegments(ctx, region, cfg)
	}

	_, err := detectionRegion(ctx, region, "segment")
	if err != nil {
		return nil, err
	}

	return detectSegmentsIn(ctx, detectionFrameOf(frame, region), cfg)
}

// ReadLinesOnceChanged waits for region to change from the last fast read and
// stop changing, then reads it fast. If it never changes, it returns the last
// lines.
// The watch captures a band. The whole region is captured once at the end.
func (a *Adapter) ReadLinesOnceChanged(
	ctx context.Context,
	region image.Rectangle,
) ([][]ports.TextPiece, error) {
	defer a.release.schedule(releaseDelay)

	if region.Empty() {
		return a.ReadLines(ctx, region, ports.TextFast)
	}

	started := time.Now()
	band := probeBand(region)

	before, lines, remembered := a.lastRead.recall(region)

	var beforeBand readFrame
	if remembered {
		beforeBand = bandOf(before, region, band)
	}

	// Probes run with the overlay up, so mask what it drew on both sides.
	same := func(x, y readFrame) bool {
		drawnOn := a.overlayDrawnOn()
		maskOut(x, band, drawnOn)
		maskOut(y, band, drawnOn)

		return sameFrame(x, y)
	}

	_, unchanged, err := captureOnceChanged(ctx, beforeBand, remembered, settleFrames[readFrame]{
		capture: func() (readFrame, error) { return a.captureProbe(ctx, band) },
		same:    same,
		release: releaseFrame,
	})
	if err != nil {
		return nil, err
	}

	// A scroll outside the band (a short panel) leaves it unchanged, so
	// compare the whole region before reusing the last lines.
	frame, captureErr := a.captureRegion(ctx, region)
	if captureErr != nil {
		return nil, captureErr
	}

	if unchanged = unchanged && sameFrame(frame, before); !unchanged {
		lines, err = a.readFrameLines(ctx, region, frame, ports.TextFast)
		if err != nil {
			return nil, err
		}

		a.lastRead.remember(region, frame, lines)
	}

	a.logger.Debug("Read lines once changed",
		zap.Bool("unchanged", unchanged),
		zap.Int("line_count", len(lines)),
		zap.Duration("duration", time.Since(started)))

	return lines, nil
}
