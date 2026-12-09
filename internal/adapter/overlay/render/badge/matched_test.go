package badge_test

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/internal/adapter/overlay/render/badge"
)

// macOS colors only the typed prefix of a hint or grid label. With no text
// layer installed a 10 px letter is 7 px wide.
func TestMatchedParts(t *testing.T) {
	t.Parallel()

	const label = "ASD"

	bounds := image.Rect(0, 0, 40, 16)
	font := badge.TextFont{Size: 10}

	tests := map[string]struct {
		label   string
		matched int
		want    []badge.LabelPart
	}{
		"nothing typed": {
			label: label, matched: 0,
			want: []badge.LabelPart{{Text: label, Bounds: bounds}},
		},
		"the whole label typed": {
			label: label, matched: 3,
			want: []badge.LabelPart{{Text: label, Bounds: bounds, Matched: true}},
		},
		"a prefix typed": {
			label: label, matched: 1,
			// 7 + 14 px centered in 40 starts at 9.
			want: []badge.LabelPart{
				{Text: "A", Bounds: image.Rect(9, 0, 16, 16), Matched: true},
				{Text: "SD", Bounds: image.Rect(16, 0, 30, 16)},
			},
		},
		"runes, not bytes": {
			label: "ÄÖÜ", matched: 2,
			want: []badge.LabelPart{
				{Text: "ÄÖ", Bounds: image.Rect(9, 0, 23, 16), Matched: true},
				{Text: "Ü", Bounds: image.Rect(23, 0, 30, 16)},
			},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := badge.MatchedParts(test.label, test.matched, bounds, font)
			if len(got) != len(test.want) {
				t.Fatalf("MatchedParts() = %+v, want %+v", got, test.want)
			}

			for i := range got {
				if got[i] != test.want[i] {
					t.Errorf("part %d = %+v, want %+v", i, got[i], test.want[i])
				}
			}
		})
	}
}
