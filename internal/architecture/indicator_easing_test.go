package architecture_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// macOS eases the click indicator with Core Animation's named curves, and
// motion.Ease copies their control points for Linux and Windows. Each line here
// is a name overlay_darwin.m must still map to the curve motion.Ease uses.
func TestIndicatorEasingMatchesDarwin(t *testing.T) {
	t.Parallel()

	const relPath = "internal/adapter/platform/darwin/overlay_darwin.m"

	content, err := os.ReadFile(filepath.Join(findRepoRoot(t), filepath.FromSlash(relPath)))
	if err != nil {
		t.Fatalf("%s: %v", relPath, err)
	}

	source := string(content)

	for _, want := range []string{
		`if ([easing isEqualToString:@"linear"])
		return [CAMediaTimingFunction functionWithName:kCAMediaTimingFunctionLinear];`,
		`if ([easing isEqualToString:@"ease_in"])
		return [CAMediaTimingFunction functionWithName:kCAMediaTimingFunctionEaseIn];`,
		`if ([easing isEqualToString:@"ease_in_out"])
		return [CAMediaTimingFunction functionWithName:kCAMediaTimingFunctionEaseInEaseOut];`,
		`
	return [CAMediaTimingFunction functionWithName:kCAMediaTimingFunctionEaseOut];
}`,
	} {
		if !strings.Contains(source, want) {
			t.Errorf("%s no longer maps an easing as motion.Ease does: %q", relPath, want)
		}
	}
}
