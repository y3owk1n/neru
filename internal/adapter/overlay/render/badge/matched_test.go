package badge_test

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
)

// macOS colors only the typed prefix of a hint or grid label. With no text
// layer installed a 10 px letter is 7 px wide, so a 3 letter label centered in
// 40 px starts at 9.
func TestMatchedSplit(t *testing.T) {
	t.Parallel()

	const label = "ASD"

	bounds := image.Rect(0, 0, 40, 16)
	font := badge.TextFont{Size: 10}

	tests := map[string]struct {
		label   string
		matched int
		want    int
	}{
		"nothing typed":         {label: label, matched: 0, want: 9},
		"a prefix typed":        {label: label, matched: 1, want: 16},
		"the whole label typed": {label: label, matched: 3, want: 30},
		"more typed than shown": {label: label, matched: 5, want: 30},
		"runes, not bytes":      {label: "ÄÖÜ", matched: 2, want: 23},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got := badge.MatchedSplit(test.label, test.matched, bounds, font); got != test.want {
				t.Errorf("MatchedSplit() = %d, want %d", got, test.want)
			}
		})
	}
}
