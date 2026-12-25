package ports_test

import (
	"image"
	"slices"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/ports"
)

const (
	dp1     = "DP-1"
	generic = "Generic PnP Monitor"
	right   = "right"
	below   = "below"
)

func TestNameScreens(t *testing.T) {
	t.Parallel()

	device := func(index int) string { return []string{"DISPLAY5", "", "DISPLAY7"}[index] }

	tests := []struct {
		name  string
		names []string
		tag   func(int) string
		want  []string
	}{
		{"unique", []string{dp1, "eDP-1"}, nil, []string{dp1, "eDP-1"}},
		{"nameless", []string{"", dp1, ""}, nil, []string{"monitor-1", dp1, "monitor-3"}},
		{"suffix taken", []string{"A", "A", "A (2)"}, nil, []string{"A (1)", "A (3)", "A (2)"}},
		{
			"shared, counted",
			[]string{"DELL U2720Q", "Built-in", "dell u2720q"},
			nil,
			[]string{"DELL U2720Q (1)", "Built-in", "dell u2720q (2)"},
		},
		{
			"shared, tagged",
			[]string{generic, generic, generic},
			device,
			[]string{
				generic + " (DISPLAY5)",
				generic + " (2)",
				generic + " (DISPLAY7)",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			screens := make([]ports.Screen, len(test.names))
			for index, name := range test.names {
				screens[index] = ports.Screen{Name: name, Bounds: image.Rect(index, 0, index+1, 1)}
			}

			named := ports.NameScreens(screens, test.tag)

			if got := ports.ScreenNames(named); !slices.Equal(got, test.want) {
				t.Errorf("names = %q, want %q", got, test.want)
			}

			if named[0].Bounds != screens[0].Bounds {
				t.Errorf("bounds = %v, want %v", named[0].Bounds, screens[0].Bounds)
			}
		})
	}
}

func TestScreenAt(t *testing.T) {
	t.Parallel()

	// Two side by side with a gap between, and one below the right one.
	screens := []ports.Screen{
		{Name: "left", Bounds: image.Rect(0, 0, 1000, 800)},
		{Name: right, Bounds: image.Rect(1200, 0, 2200, 800)},
		{Name: below, Bounds: image.Rect(1200, 800, 2200, 1600)},
	}

	tests := []struct {
		name  string
		point image.Point
		want  string
	}{
		{"on a screen", image.Pt(1500, 900), below},
		{"in the gap, nearer the left", image.Pt(1050, 400), "left"},
		{"in the gap, nearer the right", image.Pt(1150, 400), right},
		{"below every screen", image.Pt(500, 2000), below},
		{"left edge is inside", image.Pt(1200, 0), right},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, ok := ports.ScreenAt(screens, test.point)
			if !ok || got.Name != test.want {
				t.Errorf("ScreenAt(%v) = %q, %v, want %q", test.point, got.Name, ok, test.want)
			}
		})
	}

	if _, ok := ports.ScreenAt(nil, image.Pt(0, 0)); ok {
		t.Error("ScreenAt(nil) found a screen")
	}
}
