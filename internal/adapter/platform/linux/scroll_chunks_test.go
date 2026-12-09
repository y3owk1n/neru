//go:build linux

package linux

import (
	"math"
	"slices"
	"testing"
)

// A Wayland scroll arrives as the exact distance, in events Firefox won't
// clamp to one page, and in no more events than the cap.
func TestScrollChunks(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		delta     float64
		maxEvents int
		want      []float64 // nil checks only the count and the sum
		wantCount int
	}{
		"nothing":             {delta: 0, maxEvents: 1000},
		"under one chunk":     {delta: 20, maxEvents: 1000, want: []float64{20}},
		"one chunk":           {delta: 30, maxEvents: 1000, want: []float64{30}},
		"a step of 50":        {delta: 50, maxEvents: 1000, want: []float64{30, 20}},
		"upward":              {delta: -50, maxEvents: 1000, want: []float64{-30, -20}},
		"a smooth fraction":   {delta: 45.5, maxEvents: 1000, want: []float64{30, 15.5}},
		"whole chunks exact":  {delta: 90, maxEvents: 1000, want: []float64{30, 30, 30}},
		"past the cap":        {delta: 100, maxEvents: 2, want: []float64{50, 50}},
		"go_bottom":           {delta: -1_000_000, maxEvents: 1000, wantCount: 1000},
		"uneven past the cap": {delta: 1_000_001, maxEvents: 1000, wantCount: 1000},
		"one more than fits":  {delta: 33_334, maxEvents: 1000, wantCount: 1000},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := scrollChunks(test.delta, test.maxEvents)
			if test.want != nil || test.wantCount == 0 {
				if !slices.Equal(got, test.want) {
					t.Errorf("scrollChunks(%v) = %v, want %v", test.delta, got, test.want)
				}

				return
			}

			sum := 0.0
			for _, chunk := range got {
				sum += chunk
			}

			if len(got) != test.wantCount || math.Abs(sum-test.delta) > 1e-6 {
				t.Errorf("scrollChunks(%v) = %d events adding up to %v, want %d adding up to %v",
					test.delta, len(got), sum, test.wantCount, test.delta)
			}
		})
	}
}
