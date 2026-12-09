package badge_test

import (
	"testing"

	"github.com/y3owk1n/neru/internal/adapter/overlay/render/badge"
)

// macOS sizes a hint badge in hintRectForHint: the text plus max(4, 0.4 size)
// by max(2, 0.2 size) of padding, never narrower than tall. With no text
// layer installed a 10pt letter is ceil(10*0.7) = 7 px wide on a 12 px line.
func TestHintSize(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		text               string
		size               float64
		paddingX, paddingY int
		scale              float64
		wantW, wantH       int
	}{
		"one letter is square": {
			text:     "A",
			size:     10,
			paddingX: -1,
			paddingY: -1,
			scale:    1,
			wantW:    16,
			wantH:    16,
		},
		"two letters": {
			text:     "AB",
			size:     10,
			paddingX: -1,
			paddingY: -1,
			scale:    1,
			wantW:    22,
			wantH:    16,
		},
		"auto padding grows with the font": {
			text:     "AB",
			size:     20,
			paddingX: -1,
			paddingY: -1,
			scale:    1,
			wantW:    44,
			wantH:    32,
		},
		"configured padding is points": {
			text:     "AB",
			size:     20,
			paddingX: 3,
			paddingY: 1,
			scale:    2,
			wantW:    40,
			wantH:    28,
		},
		"no font size draws at 14pt": {
			text:     "AB",
			paddingX: -1,
			paddingY: -1,
			scale:    1,
			wantW:    32,
			wantH:    23,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			width, height := badge.HintSize(
				test.text,
				badge.TextFont{Size: test.size},
				test.paddingX,
				test.paddingY,
				test.scale,
			)
			if width != test.wantW || height != test.wantH {
				t.Errorf("HintSize() = %dx%d, want %dx%d", width, height, test.wantW, test.wantH)
			}
		})
	}
}
