package manager

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// macOS lays vim mode out in NeruDrawVim, which can't import these constants.
// Each line here is a literal overlay_darwin.m must still spell with them.
func TestVimLayoutMatchesDarwin(t *testing.T) {
	t.Parallel()

	const path = "../../platform/darwin/overlay_darwin.m"

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}

	source := string(content)

	for _, want := range []string{
		fmt.Sprintf("CGRectInset(NeruVimFlip(block, height), -%d, -%d)", vimBlockInsetX, vimBlockInsetY),
		fmt.Sprintf("containerColor.alphaComponent / %d];", vimBlockFade),
		fmt.Sprintf("NeruVimBox(r, [NSColor clearColor], faint, %d, %d)", vimOutlineStroke, vimContainerRadius),
		fmt.Sprintf("CGRectInset(NeruVimFlip(container, height), -%d, -%d)",
			vimContainerInsetX, vimContainerInsetY),
		fmt.Sprintf("NeruVimBox(r, [NSColor clearColor], containerColor, %d, %d)",
			vimOutlineStroke, vimContainerRadius),
		fmt.Sprintf("NeruVimBox(r, selectionColor, [NSColor clearColor], 0, %d)", vimMarkRadius),
		fmt.Sprintf("colorWithAlphaComponent:%.2f], matchColor, %d, %d)",
			float64(vimCurrentMatchAlpha)/vimAlphaFull, vimMatchStroke, vimMarkRadius),
		fmt.Sprintf("CGRectMake(r.origin.x, r.origin.y - %d, r.size.width, %d), matchColor",
			vimMatchUnderline/vimHalves, vimMatchUnderline),
		fmt.Sprintf("CGRectInset(NeruVimFlip(cursor, height), -%d, -%d)", vimCursorOutset, vimCursorOutset),
		fmt.Sprintf("NeruVimBox(r, [NSColor clearColor], cursorColor, %d, %d)", vimCursorStroke, vimMarkRadius),
		fmt.Sprintf("cursorColor.alphaComponent * 0x%X / 0x%X", vimCursorFillShare, vimAlphaFull),
		fmt.Sprintf("CGRectMake(r.origin.x, r.origin.y, %d, r.size.height), cursorColor", vimCursorStroke),
		fmt.Sprintf("MIN(half, %d)", vimBadgeRadiusCap),
		fmt.Sprintf("CGRectGetMaxY(c) + %d;", vimLensGap),
		fmt.Sprintf("c.origin.y - %d - h;", vimLensGap),
		fmt.Sprintf("CGFloat pad = %d, spinner = %d, gap = %d;", vimNoticePad, vimNoticeMark, vimNoticeGap),
		fmt.Sprintf("CGRectGetMaxY(region) - %d - h", vimNoticeTop),
		fmt.Sprintf("badge.text.alphaComponent * %g]", float64(vimDetailShare)/vimDetailDivisor),
		fmt.Sprintf("CGFloat pad = %d, inset = %d, chipPad = %d;", vimStatusPad, vimChipInset, vimChipPadX),
		fmt.Sprintf("CGRectMake(0, h - %d, barRect.size.width, %d)", vimStatusRule, vimStatusRule),
		fmt.Sprintf("NeruVimBox(chipRect, [NSColor clearColor], rule, %d, chipRadius)", vimChipStroke),
		fmt.Sprintf("style.fontSize > 0 ? style.fontSize : %d;", vimDefaultFontSize),
		fmt.Sprintf("style.badgeFontSize > 0 ? style.badgeFontSize : %d;", vimDefaultFontSize),
	} {
		if !strings.Contains(source, want) {
			t.Errorf(
				"%s no longer contains %q. Change vim_layout.go to match, or this line",
				path,
				want,
			)
		}
	}
}
