package architecture_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
)

// macOS draws badges in Objective-C, which can't import the Go metrics Linux
// and Windows use. Each line here is a formula overlay_darwin.m must still
// spell with the Go values (ADR 0007).
func TestBadgeMetricsMatchDarwin(t *testing.T) {
	t.Parallel()

	const relPath = "internal/adapter/platform/darwin/overlay_darwin.m"

	content, err := os.ReadFile(filepath.Join(findRepoRoot(t), filepath.FromSlash(relPath)))
	if err != nil {
		t.Fatalf("%s: %v", relPath, err)
	}

	source := string(content)

	for _, want := range []string{
		fmt.Sprintf("kHintArrowHeight = %.1f;", float64(badge.HintArrowHeight)),
		fmt.Sprintf("kHintArrowWidthMultiplier = %.1f;", badge.HintArrowWidthRatio),
		fmt.Sprintf("kHintArrowGap = %.1f;", float64(badge.HintGap)),
		fmt.Sprintf("MAX(%.1f, round(self.hintFont.pointSize * %g))",
			float64(badge.HintPaddingXMin), badge.HintPaddingXRatio),
		fmt.Sprintf("MAX(%.1f, round(self.hintFont.pointSize * %g))",
			float64(badge.HintPaddingYMin), badge.HintPaddingYRatio),
		// Grid and recursive grid label plates, then the mode and sticky
		// indicators.
		fmt.Sprintf("MAX(%.1f, round(font.pointSize * %g))",
			float64(badge.HintPaddingXMin), badge.HintPaddingXRatio),
		fmt.Sprintf("MAX(%.1f, round(font.pointSize * %g))",
			float64(badge.HintPaddingYMin), badge.HintPaddingYRatio),
		fmt.Sprintf("MAX(%.1f, round(fontSize * %g))",
			float64(badge.HintPaddingXMin), badge.HintPaddingXRatio),
		fmt.Sprintf("MAX(%.1f, round(fontSize * %g))",
			float64(badge.HintPaddingYMin), badge.HintPaddingYRatio),
		fmt.Sprintf("MAX(%.1f, self.searchInputFont.pointSize * %g)",
			float64(badge.SearchPaddingXMin), badge.SearchPaddingXRatio),
		fmt.Sprintf("MAX(%.1f, self.searchInputFont.pointSize * %g)",
			float64(badge.SearchPaddingYMin), badge.SearchPaddingYRatio),
		fmt.Sprintf("MIN(bodyRect.size.height / 2.0, %.1f)", float64(badge.BadgeAutoRadiusCap)),
		fmt.Sprintf("MIN(boxRect.size.height / 2.0, %.1f)", float64(badge.SearchAutoRadiusCap)),
		fmt.Sprintf("style.boundaryBorderRadius >= 0 ? style.boundaryBorderRadius : %.1f;",
			float64(badge.BoundaryAutoRadiusCap)),
		fmt.Sprintf("boundaryBorderRadius >= 0 ? boundaryBorderRadius : %.1f;",
			float64(badge.BoundaryAutoRadiusCap)),
		fmt.Sprintf("MAX(0.0, cellRect.size.width - %.1f)", float64(badge.PlateCellInset)),
		fmt.Sprintf("boxWidth + borderWidth * 2.0 + %.1f;", 2*float64(badge.IndicatorWindowMargin)),
		fmt.Sprintf("boxHeight + borderWidth * 2.0 + %.1f;", 2*float64(badge.IndicatorWindowMargin)),
	} {
		if !strings.Contains(source, want) {
			t.Errorf(
				"%s no longer contains %q. Change render/badge to match, or this line",
				relPath,
				want,
			)
		}
	}
}
