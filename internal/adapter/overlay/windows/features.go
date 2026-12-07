//go:build windows

package windows

import (
	"image"
	"strings"
	"time"

	"github.com/y3owk1n/neru/internal/adapter/overlay/manager"
	"github.com/y3owk1n/neru/internal/adapter/overlay/render/badge"
	hintscomponent "github.com/y3owk1n/neru/internal/adapter/overlay/render/hints"
	"github.com/y3owk1n/neru/internal/adapter/overlay/render/motion"
	recursivegridcomponent "github.com/y3owk1n/neru/internal/adapter/overlay/render/recursivegrid"
	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/recursivegrid"
)

// Hint and recursive grid drawing. Window lifecycle and grid rendering are in
// overlay.go.
const (
	winPaddingMultiplier            = 2
	winAutoRadiusBadgeCap           = 6.0
	winAutoRadiusBoundaryCap        = 4.0
	winMouseActionSquareRadiusScale = 0.18
	winMouseActionMinSquareRadius   = 2.0
)

// DrawHints draws a label badge per hint at its element. Each hint is queued
// as one unit and painted in order, so later hints sit on top, as on macOS.
// offset is the resolved `hints.ui.placement` (Manager.DrawHintsWithStyle).
func (o *winOverlay) DrawHints(
	hintsSlice []*hintscomponent.Hint,
	style hintscomponent.StyleMode,
	offset badge.HintOffset,
) {
	if o == nil {
		return
	}

	o.ensureWindowForDraw()

	if o.window == nil {
		if o.logger != nil {
			o.logger.Debug("Hints draw skipped, overlay window is nil")
		}

		return
	}

	// Hints own the surface. Drop any cached grid so Show() does not redraw it.
	o.forgetTransition()
	o.cachedGrid = nil
	o.currentSubgrid = nil
	o.suppressDraw = false

	o.Clear()

	o.lastHints = hintsSlice
	o.lastHintStyle = style
	o.lastHintOffset = offset

	scale := o.scale()

	for _, hint := range hintsSlice {
		if hint == nil {
			continue
		}

		if style.BoundaryHighlightEnabled() {
			// hint.Position() is the element center and hint.Size() its
			// bounds.
			element := badge.CenteredOn(hint.Position(), hint.Size().X, hint.Size().Y)

			bdr := badge.BorderRadius(
				scaledConfig(style.BoundaryBorderRadius(), scale),
				element,
				winAutoRadiusBoundaryCap*scale,
			)
			o.window.FillRoundedRect(
				element, bdr, badge.ParseHexARGB(style.BoundaryBackgroundColor()),
			)

			if bw := float64(max(style.BoundaryBorderWidth(), 0)) * scale; bw > 0 {
				o.window.StrokeRoundedRect(
					element, bdr, badge.ParseHexARGB(style.BoundaryBorderColor()), bw,
				)
			}
		}

		// Size the badge to the label. hint.Size() is the element's box.
		fontSize := float64(max(style.FontSize(), 1)) * scale
		paddingX := badge.AutoPadding(fontSize, scaledConfig(style.PaddingX(), scale), true)
		paddingY := badge.AutoPadding(fontSize, scaledConfig(style.PaddingY(), scale), false)
		badgeWidth := badge.TextWidth(
			hint.Label(), style.FontFamily(), fontSize, true,
		) + paddingX*winPaddingMultiplier
		badgeHeight := badge.EstimateTextHeight(fontSize) + paddingY*winPaddingMultiplier

		// Radius comes from the badge size, capped so an offset badge keeps a
		// flat edge for the arrow.
		radius := badge.HintRadius(
			int(badge.BorderRadius(
				scaledConfig(style.BorderRadius(), scale),
				image.Rect(0, 0, badgeWidth, badgeHeight),
				winAutoRadiusBadgeCap*scale,
			)),
			badgeWidth,
			offset,
		)

		// Center the badge on the element and place it above, on or below,
		// as macOS and Linux do. An offset badge gets an arrow.
		bounds, arrow, hasArrow := badge.PlaceHint(
			hint.Position(), badgeWidth, badgeHeight, radius, offset,
		)

		textColor := style.TextColor()
		if hint.MatchedPrefix() != "" {
			textColor = style.MatchedTextColor()
		}

		bdr := float64(radius)
		borderWidth := float64(max(style.BorderWidth(), 0)) * scale

		o.window.FillRoundedRect(
			bounds, bdr, badge.ParseHexARGB(style.BackgroundColor()),
		)

		if hasArrow {
			o.drawHintArrow(arrow, style, borderWidth)
		}

		if borderWidth > 0 {
			o.window.StrokeRoundedRect(
				bounds, bdr, badge.ParseHexARGB(style.BorderColor()), borderWidth,
			)
		}

		// The family is already resolved, see drawTextCentered.
		o.drawTextCentered(
			hint.Label(),
			bounds,
			style.FontFamily(),
			fontSize,
			badge.ParseHexARGB(textColor),
			true,
		)
	}

	o.flushOverlay("hints")
}

// DrawVim paints vim mode from manager.LayoutVim, replacing the window's
// content. The scene is in window pixels. Font sizes and stroke widths are
// points, scaled by the monitor DPI.
func (o *winOverlay) DrawVim(scene manager.VimScene, style manager.VimStyle) {
	if o == nil {
		return
	}

	o.ensureWindowForDraw()

	if o.window == nil {
		return
	}

	// Vim is using the surface. Drop what Show() would otherwise redraw.
	o.forgetTransition()
	o.cachedGrid = nil
	o.currentSubgrid = nil
	o.lastHints = nil
	o.suppressDraw = false

	o.Clear()

	scale := o.scale()
	style = manager.ScaleVimStyle(style, scale)

	for _, vimOp := range manager.LayoutVim(scene, style, badge.TextWidth) {
		lineWidth := vimOp.LineWidth * scale

		switch vimOp.Kind {
		case manager.VimOpRect:
			if vimOp.Fill != 0 {
				o.window.FillRect(vimOp.Bounds, vimOp.Fill)
			}

			if vimOp.Border != 0 && lineWidth > 0 {
				o.window.StrokeRect(vimOp.Bounds, vimOp.Border, lineWidth)
			}
		case manager.VimOpRoundedRect:
			radius := vimOp.Radius * scale
			if vimOp.Fill != 0 {
				o.window.FillRoundedRect(vimOp.Bounds, radius, vimOp.Fill)
			}

			if vimOp.Border != 0 && lineWidth > 0 {
				o.window.StrokeRoundedRect(vimOp.Bounds, radius, vimOp.Border, lineWidth)
			}
		case manager.VimOpText:
			o.drawTextCentered(
				vimOp.Text, vimOp.Bounds, vimOp.Family, vimOp.FontSize, vimOp.Fill, vimOp.Bold,
			)
		}
	}

	o.flushOverlay("vim")
}

// drawHintArrow draws the arrow from an offset badge to its element. With no
// path primitive here, the border is a slightly larger triangle drawn
// underneath in the border color.
func (o *winOverlay) drawHintArrow(
	arrow badge.HintArrow,
	style hintscomponent.StyleMode,
	borderWidth float64,
) {
	if borderWidth > 0 {
		outset := outsetHintArrow(arrow, int(borderWidth))
		o.window.FillTriangle(
			outset.BaseLeft, outset.Tip, outset.BaseRight,
			badge.ParseHexARGB(style.BorderColor()),
		)
	}

	o.window.FillTriangle(
		arrow.BaseLeft, arrow.Tip, arrow.BaseRight,
		badge.ParseHexARGB(style.BackgroundColor()),
	)
}

// outsetHintArrow grows an arrow by width pixels at the base corners and tip,
// so the original drawn on top leaves a border on both slanted edges. The base
// moves back under the badge.
func outsetHintArrow(arrow badge.HintArrow, width int) badge.HintArrow {
	// 1 points down, -1 up.
	toward := 1
	if arrow.Tip.Y < arrow.BaseLeft.Y {
		toward = -1
	}

	return badge.HintArrow{
		BaseLeft:  image.Pt(arrow.BaseLeft.X-width, arrow.BaseLeft.Y-toward*width),
		Tip:       image.Pt(arrow.Tip.X, arrow.Tip.Y+toward*width),
		BaseRight: image.Pt(arrow.BaseRight.X+width, arrow.BaseRight.Y-toward*width),
	}
}

// DrawRecursiveGrid draws the recursive grid cells, labels, sub-key preview
// and virtual pointer. nextKeys and nextDims describe the next depth, and are
// zero at the deepest level.
//
// A depth change zooms over animDuration when animEnabled (transition.go).
// Otherwise it paints in place. Dims is a GridDimensions so cols and rows can't
// be swapped (#1313).
func (o *winOverlay) DrawRecursiveGrid(
	bounds image.Rectangle,
	depth int,
	keys string,
	dims domain.GridDimensions,
	nextKeys string,
	nextDims domain.GridDimensions,
	style recursivegridcomponent.Style,
	virtualPointer recursivegridcomponent.VirtualPointerState,
	animEnabled bool,
	animDuration time.Duration,
) {
	if o == nil {
		return
	}

	o.cancelTransition()
	o.ensureWindowForDraw()

	if o.window == nil {
		if o.logger != nil {
			o.logger.Debug("Recursive-grid draw skipped, overlay window is nil")
		}

		return
	}

	if bounds.Empty() || dims.Cols <= 0 || dims.Rows <= 0 {
		return
	}

	o.cachedGrid = nil
	o.currentSubgrid = nil
	o.suppressDraw = false

	keyRunes := []rune(strings.ToUpper(keys))
	nextKeyRunes := []rune(strings.ToUpper(nextKeys))
	cellRects := recursivegrid.ComputeGridCells(bounds, dims)

	shouldAnimate := animEnabled && animDuration > 0 && o.hasLast &&
		depth != o.lastDepth && !o.lastBounds.Empty()

	// Fitted once per draw, so every cell and frame shares one font.
	settled := style.FitDraw(o.scale(), cellRects, nextDims)

	if shouldAnimate {
		continuing := len(o.animRects) > 0 && !o.animSettled
		fromRects := motion.TransitionOrigins(
			cellRects, bounds, o.animRects, o.lastRects, o.lastBounds,
		)
		o.startTransition(transitionPlan{
			fromRects:    fromRects,
			toRects:      cellRects,
			held:         style.FitTransition(o.scale(), fromRects, cellRects, nextDims),
			settled:      settled,
			keyRunes:     keyRunes,
			nextKeyRunes: nextKeyRunes,
			nextDims:     nextDims,
			style:        style,
			pointer:      virtualPointer,
			fromPointer: motion.PointerOrigin(
				virtualPointer.Position, o.lastPointer.Position, o.animPointer,
				o.lastPointer.Visible, continuing,
			),
			continuing: continuing,
			duration:   animDuration,
		})
	} else {
		o.animRects = nil
		o.paintRecursiveGrid(
			cellRects, keyRunes, nextKeyRunes, nextDims, style, settled, virtualPointer,
		)
	}

	o.hasLast = true
	o.lastDepth = depth
	o.lastBounds = bounds
	o.lastRects = cellRects
	o.lastPointer = virtualPointer
}

// paintRecursiveGrid paints one recursive grid frame at cellRects, settled or
// mid zoom.
func (o *winOverlay) paintRecursiveGrid(
	cellRects []image.Rectangle,
	keyRunes, nextKeyRunes []rune,
	nextDims domain.GridDimensions,
	style recursivegridcomponent.Style,
	sizes recursivegridcomponent.FittedSizes,
	virtualPointer recursivegridcomponent.VirtualPointerState,
) {
	o.Clear()

	drawSubPreview := sizes.ShowPreview &&
		style.PreviewsNextDepth(len(nextKeyRunes), nextDims)
	scale := o.scale()

	for idx, cell := range cellRects {
		if style.HighlightColorARGB() != 0 {
			o.window.FillRect(cell, style.HighlightColorARGB())
		}

		if style.LineWidthF() > 0 {
			o.window.StrokeRect(cell, style.LineColorARGB(), style.LineWidthF()*scale)
		}

		if idx < len(keyRunes) {
			label := style.LabelChar()
			if label == "" {
				label = string(keyRunes[idx])
			}

			if sizes.ShowLabel {
				if style.LabelBackground() {
					o.drawRecursiveLabelBackground(label, cell, style, sizes.LabelSize)
				}

				o.drawTextCentered(
					label,
					cell,
					style.FontFamily(),
					sizes.LabelSize*scale,
					style.TextColorARGB(),
					false,
				)
			}

			if drawSubPreview {
				o.drawSubKeyMiniGrid(cell, nextKeyRunes, nextDims, style, sizes.PreviewSize)
			}
		}
	}

	o.drawGridPointer(virtualPointer)

	o.flushOverlay("recursive-grid")
}

// drawGridPointer paints a grid mode's virtual pointer into the caller's pass,
// if visible. FontName is already resolved by the Style.
func (o *winOverlay) drawGridPointer(pointer recursivegridcomponent.VirtualPointerState) {
	if !pointer.Visible || o.window == nil {
		return
	}

	o.window.DrawPointerGlyph(
		pointer.Position,
		scaledInt(pointer.Size, o.scale()),
		pointer.Char,
		pointer.FontName,
		badge.ParseHexARGB(pointer.FillColor),
	)
}

// drawFilledRect fills bounds, then strokes its border with corner radius.
func (o *winOverlay) drawFilledRect(
	bounds image.Rectangle,
	fill uint32,
	border uint32,
	lineWidth float64,
	radius float64,
) {
	if o == nil || o.window == nil {
		return
	}

	o.window.FillRoundedRect(bounds, radius, fill)

	if lineWidth > 0 {
		o.window.StrokeRoundedRect(bounds, radius, border, lineWidth)
	}
}

func (o *winOverlay) drawRecursiveLabelBackground(
	label string,
	cell image.Rectangle,
	style recursivegridcomponent.Style,
	labelSize float64,
) {
	scale := o.scale()
	fontSize := labelSize * scale
	paddingX := badge.AutoPadding(
		fontSize,
		scaledConfig(style.LabelBackgroundPaddingX(), scale),
		true,
	)
	paddingY := badge.AutoPadding(
		fontSize,
		scaledConfig(style.LabelBackgroundPaddingY(), scale),
		false,
	)
	width := badge.TextWidth(label, style.FontFamily(), fontSize, false) +
		paddingX*winPaddingMultiplier
	height := badge.EstimateTextHeight(fontSize) + paddingY*winPaddingMultiplier
	rect := badge.CenteredIn(cell, width, height)

	o.drawFilledRect(
		rect,
		style.LabelBackgroundColorARGB(),
		style.LineColorARGB(),
		max(style.LabelBackgroundBorderWidthF(), 0)*scale,
		badge.BorderRadius(scaledConfig(style.LabelBackgroundBorderRadius(), scale), rect, 0),
	)
}

// drawSubKeyMiniGrid paints the next depth's keys inside cell. Layout comes
// from Style.SubKeyPreviewCells, shared with Cairo (ADR 0007).
func (o *winOverlay) drawSubKeyMiniGrid(
	cell image.Rectangle,
	nextKeyRunes []rune,
	nextDims domain.GridDimensions,
	style recursivegridcomponent.Style,
	previewSize float64,
) {
	for _, subCell := range style.SubKeyPreviewCells(cell, nextKeyRunes, nextDims) {
		o.drawTextCentered(
			subCell.Label,
			subCell.Bounds,
			style.FontFamily(),
			previewSize*o.scale(),
			style.SubKeyPreviewTextColorARGB(),
			false,
		)
	}
}
