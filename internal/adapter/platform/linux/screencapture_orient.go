//go:build linux

package linux

import "image"

// wl_output.transform bits. The low two count quarter turns, the third is a
// horizontal flip applied before the turn.
const (
	outputTransformTurns   = 3
	outputTransformFlipped = 4

	quarterTurn       = 1
	halfTurn          = 2
	threeQuarterTurns = 3
)

// orientToOutput rotates or mirrors a wlr-screencopy frame from buffer
// orientation to how it looks on screen. Untransformed frames return as is.
func orientToOutput(img *image.RGBA, transform int) *image.RGBA {
	turns := transform & outputTransformTurns
	flipped := transform&outputTransformFlipped != 0

	if turns == 0 && !flipped {
		return img
	}

	bufferWidth := img.Rect.Dx()
	bufferHeight := img.Rect.Dy()

	width, height := bufferWidth, bufferHeight
	if turns == quarterTurn || turns == threeQuarterTurns {
		width, height = bufferHeight, bufferWidth
	}

	out := image.NewRGBA(image.Rect(0, 0, width, height))

	for row := range height {
		for col := range width {
			sourceX, sourceY := col, row
			if flipped {
				sourceX = width - 1 - col
			}

			switch turns {
			case quarterTurn:
				sourceX, sourceY = sourceY, width-1-sourceX
			case halfTurn:
				sourceX, sourceY = width-1-sourceX, height-1-sourceY
			case threeQuarterTurns:
				sourceX, sourceY = height-1-sourceY, sourceX
			}

			from := img.PixOffset(img.Rect.Min.X+sourceX, img.Rect.Min.Y+sourceY)
			to := out.PixOffset(col, row)
			copy(out.Pix[to:to+4], img.Pix[from:from+4])
		}
	}

	return out
}
