package contour

import (
	"bytes"
	"context"
	"image"
	"math"

	pixels "github.com/y3owk1n/neru/v2/internal/adapter/vision/frame"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// Params are the detector's tunables. Defaults are wl-kbptr's values, shipped
// as hints.contour and validated at config load.
//
// Thresholds are Sobel magnitudes on 0..255 luma. Sizes are logical pixels.
type Params struct {
	// EdgeLowThreshold and EdgeHighThreshold are the Canny hysteresis pair:
	// pixels above high start an edge, pixels above low extend one.
	EdgeLowThreshold  int
	EdgeHighThreshold int

	// Blobs outside these bounds are noise (below) or layout containers (above).
	MinTargetWidth  float64
	MinTargetHeight float64
	MaxTargetWidth  float64
	MaxTargetHeight float64

	// FlatLineHeight drops nested strokes no taller than this (menu lines).
	FlatLineHeight float64
	// ContainerHeight is where a blob starts counting as a card or dialog
	// whose children are the real targets.
	ContainerHeight float64
	// SameCenterSlack is how close to its parent's center a nested blob
	// must be to count as a duplicate of it.
	SameCenterSlack float64
	// SquareIconSize and SquareIconSlack describe a small, roughly square
	// parent whose inner detail is icon artwork.
	SquareIconSize  float64
	SquareIconSlack float64
}

// component is one 8-connected blob of dilated edge pixels and its place in
// the enclosure tree. Indices are into the components slice. -1 is none.
type component struct {
	minX, minY, maxX, maxY int
	parent                 int
	firstChild             int
	nextSibling            int
}

func (c component) area() int64 {
	return int64(c.maxX-c.minX+1) * int64(c.maxY-c.minY+1)
}

// Detect returns target boxes in img, in logical coordinates (divided by
// scale). An empty frame is an error. A frame with no targets returns nothing
// and no error. ctx is checked between stages, so a deadline cuts a slow
// frame short.
func Detect(
	ctx context.Context,
	img *image.RGBA,
	scale float64,
	params Params,
) ([]image.Rectangle, error) {
	if img == nil || img.Rect.Dx() <= 0 || img.Rect.Dy() <= 0 {
		return nil, derrors.New(
			derrors.CodeInvalidInput,
			"contour detection needs a non-empty frame",
		)
	}

	if scale <= 0 {
		scale = 1.0
	}

	width, height := img.Rect.Dx(), img.Rect.Dy()

	gray := grayscale(img.Pix, width, height, img.Stride)
	blurred := gaussianBlur(gray, width, height)

	err := checkDeadline(ctx)
	if err != nil {
		return nil, err
	}

	edges := cannyEdges(blurred, width, height, params)
	dilated := dilate(edges, width, height, scale)

	err = checkDeadline(ctx)
	if err != nil {
		return nil, err
	}

	comps := connectedComponents(dilated, width, height)

	err = checkDeadline(ctx)
	if err != nil {
		return nil, err
	}

	buildHierarchy(comps)

	err = checkDeadline(ctx)
	if err != nil {
		return nil, err
	}

	rects := filterTargets(comps, scale, params)

	// Return nothing once the deadline has passed.
	err = checkDeadline(ctx)
	if err != nil {
		return nil, err
	}

	return rects, nil
}

func checkDeadline(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return derrors.Wrap(ctx.Err(), derrors.CodeContextCanceled, "contour detection canceled")
	default:
		return nil
	}
}

// grayscale converts RGBA to luma with ITU-R BT.601 integer arithmetic.
//
//nolint:mnd // BT.601 luma weights as the standard writes them
func grayscale(pix []uint8, width, height, stride int) []uint8 {
	gray := make([]uint8, width*height)

	pixels.Rows(height, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			row := pix[y*stride : y*stride+width*4]
			out := gray[y*width : (y+1)*width]

			for x := range width {
				r := int(row[x*4])
				g := int(row[x*4+1])
				b := int(row[x*4+2])
				out[x] = uint8((77*r + 150*g + 29*b + 128) >> 8)
			}
		}
	})

	return gray
}

// gaussianBlur is a separable 5x5 blur with the [1 4 6 4 1]/16 kernel and
// clamped edges.
//
//nolint:mnd // the [1 4 6 4 1] kernel as the algorithm writes it
func gaussianBlur(gray []uint8, width, height int) []uint8 {
	tmp := make([]uint8, width*height)
	out := make([]uint8, width*height)

	pixels.Rows(height, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			row := gray[y*width : (y+1)*width]
			dst := tmp[y*width : (y+1)*width]

			for x := range width {
				xm2 := max(x-2, 0)
				xm1 := max(x-1, 0)
				xp1 := min(x+1, width-1)
				xp2 := min(x+2, width-1)
				dst[x] = uint8((int(row[xm2]) + 4*int(row[xm1]) + 6*int(row[x]) +
					4*int(row[xp1]) + int(row[xp2]) + 8) >> 4)
			}
		}
	})

	pixels.Rows(height, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			ym2 := max(y-2, 0) * width
			ym1 := max(y-1, 0) * width
			yp1 := min(y+1, height-1) * width
			yp2 := min(y+2, height-1) * width
			yw := y * width

			for x := range width {
				out[yw+x] = uint8((int(tmp[ym2+x]) + 4*int(tmp[ym1+x]) + 6*int(tmp[yw+x]) +
					4*int(tmp[yp1+x]) + int(tmp[yp2+x]) + 8) >> 4)
			}
		}
	})

	return out
}

// cannyEdges runs Sobel, non-maximum suppression along the gradient normal,
// and hysteresis thresholding. The result is 255 on edge pixels, 0 elsewhere.
//
//nolint:varnamelen,mnd // pixel kernel: coordinates and kernel coefficients read as the algorithm writes them
func cannyEdges(blurred []uint8, width, height int, params Params) []uint8 {
	cannyLow := int16(params.EdgeLowThreshold)
	cannyHigh := int16(params.EdgeHighThreshold)
	total := width * height
	mag := make([]int16, total)
	dir := make([]uint8, total)

	// Skips the one-pixel border, which stays at zero magnitude.
	pixels.Rows(height-2, func(r0, r1 int) {
		for y := r0 + 1; y < r1+1; y++ {
			yw := y * width
			yPrev := (y - 1) * width
			yNext := (y + 1) * width

			for x := 1; x < width-1; x++ {
				p00 := int(blurred[yPrev+x-1])
				p01 := int(blurred[yPrev+x])
				p02 := int(blurred[yPrev+x+1])
				p10 := int(blurred[yw+x-1])
				p12 := int(blurred[yw+x+1])
				p20 := int(blurred[yNext+x-1])
				p21 := int(blurred[yNext+x])
				p22 := int(blurred[yNext+x+1])

				gx := (p02 + 2*p12 + p22) - (p00 + 2*p10 + p20)
				gy := (p20 + 2*p21 + p22) - (p00 + 2*p01 + p02)

				absGx, absGy := abs(gx), abs(gy)
				m := int16(absGx + absGy)
				mag[yw+x] = m

				// Below the low threshold the direction is never read.
				if m < cannyLow {
					continue
				}

				switch {
				case absGy*1024 <= absGx*424:
					dir[yw+x] = 0 // horizontal normal
				case absGy*1024 >= absGx*2472:
					dir[yw+x] = 2 // vertical normal
				case (gx > 0 && gy > 0) || (gx < 0 && gy < 0):
					dir[yw+x] = 1 // 45 degree diagonal
				default:
					dir[yw+x] = 3 // 135 degree diagonal
				}
			}
		}
	})

	nms := make([]int16, total)

	pixels.Rows(height-2, func(r0, r1 int) {
		for y := r0 + 1; y < r1+1; y++ {
			yw := y * width

			for x := 1; x < width-1; x++ {
				m := mag[yw+x]
				if m < cannyLow {
					continue
				}

				var n1, n2 int16

				switch dir[yw+x] {
				case 0:
					n1, n2 = mag[yw+x-1], mag[yw+x+1]
				case 1:
					n1, n2 = mag[yw-width+x+1], mag[yw+width+x-1]
				case 2:
					n1, n2 = mag[yw-width+x], mag[yw+width+x]
				default:
					n1, n2 = mag[yw-width+x-1], mag[yw+width+x+1]
				}

				if m >= n1 && m >= n2 {
					nms[yw+x] = m
				}
			}
		}
	})

	edges := make([]uint8, total)
	queue := make([]int32, 0, total/8)

	for i, v := range nms {
		if v >= cannyHigh {
			edges[i] = 255
			queue = append(queue, int32(i))
		}
	}

	for head := 0; head < len(queue); head++ {
		idx := int(queue[head])
		cx, cy := idx%width, idx/width

		for k := range 8 {
			nx, ny := cx+dx8[k], cy+dy8[k]
			if nx < 0 || nx >= width || ny < 0 || ny >= height {
				continue
			}

			nidx := ny*width + nx
			if edges[nidx] == 0 && nms[nidx] >= cannyLow {
				edges[nidx] = 255
				queue = append(queue, int32(nidx))
			}
		}
	}

	return edges
}

var (
	dx8 = [8]int{-1, 0, 1, -1, 1, -1, 0, 1}
	dy8 = [8]int{-1, -1, -1, 0, 0, 1, 1, 1}
)

// dilate grows edges with a rectangular kernel of round(2.5*scale) rows by
// round(3.5*scale) columns, applied separably.
//
//nolint:varnamelen,mnd // pixel kernel: coordinates and kernel coefficients read as the algorithm writes them
func dilate(edges []uint8, width, height int, scale float64) []uint8 {
	kh := max(int(math.Round(2.5*scale)), 1)
	kw := max(int(math.Round(3.5*scale)), 1)

	horiz := make([]uint8, width*height)
	out := make([]uint8, width*height)

	radiusX := kw / 2
	pixels.Rows(height, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			yw := y * width

			for x := range width {
				start := max(x-radiusX, 0)
				end := min(x+kw-1-radiusX, width-1)

				for kx := start; kx <= end; kx++ {
					if edges[yw+kx] != 0 {
						horiz[yw+x] = 255
						break
					}
				}
			}
		}
	})

	// OR whole rows. Same result as walking each column, faster.
	radiusY := kh / 2
	pixels.Rows(height, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			start := max(y-radiusY, 0)
			end := min(y+kh-1-radiusY, height-1)
			dst := out[y*width : (y+1)*width]

			for ky := start; ky <= end; ky++ {
				for x, v := range horiz[ky*width : (ky+1)*width] {
					dst[x] |= v
				}
			}
		}
	})

	return out
}

// connectedComponents labels 8-connected blobs and returns their boxes in
// raster order of each blob's first pixel. Runs of set pixels are joined to
// touching runs in the row above with a union-find.
//
//nolint:varnamelen,mnd // pixel kernel: coordinates and buffer sizes read as the algorithm writes them
func connectedComponents(dilated []uint8, width, height int) []component {
	type run struct{ x0, x1, label int32 }

	runs := make([]run, 0, 4096)
	rowStart := make([]int32, height+1)
	parent := make([]int32, 0, 1024)

	find := func(label int32) int32 {
		for parent[label] != label {
			parent[label] = parent[parent[label]]
			label = parent[label]
		}

		return label
	}

	above0, above1 := 0, 0

	for y := range height {
		rowStart[y] = int32(len(runs))
		row := dilated[y*width : (y+1)*width]

		for x := 0; x < width; {
			k := bytes.IndexByte(row[x:], 255)
			if k < 0 {
				break
			}

			x += k
			x0 := x

			k = bytes.IndexByte(row[x:], 0)
			if k < 0 {
				x = width
			} else {
				x += k
			}

			cur := run{x0: int32(x0), x1: int32(x - 1), label: -1}

			for above0 < above1 && runs[above0].x1+1 < cur.x0 {
				above0++
			}

			for _, above := range runs[above0:above1] {
				if above.x0 > cur.x1+1 {
					break
				}

				root := find(above.label)

				switch {
				case cur.label < 0:
					cur.label = root
				case root != cur.label:
					low, high := min(root, cur.label), max(root, cur.label)
					parent[high] = low
					cur.label = low
				}
			}

			if cur.label < 0 {
				cur.label = int32(len(parent))
				parent = append(parent, cur.label)
			}

			runs = append(runs, cur)
		}

		above0, above1 = int(rowStart[y]), len(runs)
	}

	rowStart[height] = int32(len(runs))

	index := make([]int32, len(parent))
	for i := range index {
		index[i] = -1
	}

	comps := make([]component, 0, 256)

	for y := range height {
		for _, cur := range runs[rowStart[y]:rowStart[y+1]] {
			root := find(cur.label)

			ci := index[root]
			if ci < 0 {
				ci = int32(len(comps))
				index[root] = ci

				comps = append(comps, component{
					minX: int(cur.x0), maxX: int(cur.x1), minY: y, maxY: y,
					parent: -1, firstChild: -1, nextSibling: -1,
				})
			}

			c := &comps[ci]
			c.minX = min(c.minX, int(cur.x0))
			c.maxX = max(c.maxX, int(cur.x1))
			c.maxY = y
		}
	}

	return comps
}

// buildHierarchy links each component to the smallest larger component whose
// box encloses it, with one pixel of slack. Strictly larger keeps the links
// acyclic, so the walk in filterTargets ends.
//
//nolint:varnamelen // i and j index two components being compared
func buildHierarchy(comps []component) {
	for i := range comps {
		bestParent := -1
		bestArea := int64(-1)
		ownArea := comps[i].area()

		for j := range comps {
			if i == j {
				continue
			}

			c, p := &comps[i], &comps[j]
			if p.minX <= c.minX+1 && p.maxX >= c.maxX-1 &&
				p.minY <= c.minY+1 && p.maxY >= c.maxY-1 {
				area := p.area()
				if area > ownArea && (bestArea < 0 || area < bestArea) {
					bestArea = area
					bestParent = j
				}
			}
		}

		comps[i].parent = bestParent
		if bestParent >= 0 {
			comps[i].nextSibling = comps[bestParent].firstChild
			comps[bestParent].firstChild = i
		}
	}
}

// filterTargets converts boxes to logical pixels and applies wl-kbptr's
// filter_rects heuristics. Survivors keep component order.
//
//nolint:varnamelen,mnd // pixel kernel: coordinates and kernel coefficients read as the algorithm writes them
func filterTargets(comps []component, scale float64, params Params) []image.Rectangle {
	n := len(comps)
	filtered := make([]bool, n)
	rx := make([]float64, n)
	ry := make([]float64, n)
	rw := make([]float64, n)
	rh := make([]float64, n)

	for i, c := range comps {
		rx[i] = float64(c.minX) / scale
		ry[i] = float64(c.minY) / scale
		rw[i] = float64(c.maxX-c.minX+1) / scale
		rh[i] = float64(c.maxY-c.minY+1) / scale

		// Below the minimums is noise. The shipped maximums (160 by 650) still
		// let toasts and floating dialogs through.
		if rh[i] >= params.MaxTargetHeight || rw[i] >= params.MaxTargetWidth ||
			rh[i] <= params.MinTargetHeight || rw[i] <= params.MinTargetWidth {
			filtered[i] = true
		}
	}

	// Walk nested components depth first and drop duplicates of the parent.
	toExplore := make([]int, 0, n)
	for i, c := range comps {
		if c.parent >= 0 {
			toExplore = append(toExplore, i)
		}
	}

	for len(toExplore) > 0 {
		i := toExplore[len(toExplore)-1]
		toExplore = toExplore[:len(toExplore)-1]

		if !filtered[i] {
			p := comps[i].parent

			switch {
			case p >= 0 && filtered[p]:
				// Parent is a layout container (dialog, card). Keep children.
			case rh[i] <= params.FlatLineHeight:
				// Flat inner lines, such as hamburger menu strokes.
				filtered[i] = true
			case p >= 0:
				cx := rx[i] + rw[i]/2
				cy := ry[i] + rh[i]/2
				pcx := rx[p] + rw[p]/2
				pcy := ry[p] + rh[p]/2

				// Inner targets sharing the parent's center, and inner detail
				// of square icons, duplicate the parent.
				if (math.Abs(cx-pcx) < params.SameCenterSlack && math.Abs(cy-pcy) < params.SameCenterSlack) ||
					(math.Abs(rh[p]-rw[p]) < params.SquareIconSlack &&
						rh[p] < params.SquareIconSize && rw[p] < params.SquareIconSize) {
					filtered[i] = true
				}
			}
		}

		for child := comps[i].firstChild; child >= 0; child = comps[child].nextSibling {
			toExplore = append(toExplore, child)
		}
	}

	// A container with button-sized children is a dialog, so its children are
	// the targets. One with none is a toast and stays a target.
	for i := range comps {
		if filtered[i] || rh[i] < params.ContainerHeight {
			continue
		}

		for child := comps[i].firstChild; child >= 0; child = comps[child].nextSibling {
			if !filtered[child] && rh[child] < params.ContainerHeight &&
				rh[child] > params.FlatLineHeight {
				filtered[i] = true
				break
			}
		}
	}

	rects := make([]image.Rectangle, 0, n)
	for i := range comps {
		if filtered[i] {
			continue
		}

		x, y := int(math.Round(rx[i])), int(math.Round(ry[i]))

		w, h := int(math.Round(rw[i])), int(math.Round(rh[i]))
		if w <= 0 || h <= 0 {
			continue
		}

		rects = append(rects, image.Rect(x, y, x+w, y+h))
	}

	return rects
}

func abs(v int) int {
	if v < 0 {
		return -v
	}

	return v
}
