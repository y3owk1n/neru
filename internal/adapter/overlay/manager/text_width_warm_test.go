package manager_test

import (
	"sync/atomic"
	"testing"
	"unicode/utf8"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// warmTestHintsFamily is the face the hint draws below are made in.
const warmTestHintsFamily = "Warm Test Hints"

// countingMeasurer counts how often the platform's text layer is asked.
type countingMeasurer struct{ calls atomic.Int64 }

func (m *countingMeasurer) Measure(
	text, _ string,
	size float64,
	_ bool,
) (ports.TextMetrics, error) {
	m.calls.Add(1)

	return ports.TextMetrics{Width: float64(utf8.RuneCountInString(text)) * size, Height: size}, nil
}

func TestWarmBadgeTextWidths(t *testing.T) {
	measurer := &countingMeasurer{}

	ports.SetTextMeasurer(measurer)
	t.Cleanup(func() { ports.SetTextMeasurer(nil) })

	cfg := config.DefaultConfig()
	cfg.Hints.UI.FontFamily = warmTestHintsFamily
	cfg.Hints.SearchInputUI.FontFamily = "Warm Test Search"
	cfg.ModeIndicator.UI.FontFamily = "Warm Test Indicator"
	cfg.RecursiveGrid.UI.FontFamily = "Warm Test Plates"

	manager.WarmBadgeTextWidths(cfg)

	warmed := measurer.calls.Load()
	if warmed == 0 {
		t.Fatal("WarmBadgeTextWidths measured nothing")
	}

	draws := []struct {
		text, family string
		bold         bool
	}{
		{"AS", warmTestHintsFamily, true},
		{"JKL", warmTestHintsFamily, true},
		{"/ save file  12", "Warm Test Search", false},
		{"Scroll", "Warm Test Indicator", true},
		{"R", "Warm Test Plates", false},
	}

	for _, draw := range draws {
		// Any size and scale. A face is warmed once for all of them.
		for _, size := range []float64{10, 12.5, 20, 30} {
			badge.TextWidth(draw.text, ports.ResolveFont(draw.family), size, draw.bold)
		}
	}

	if asked := measurer.calls.Load(); asked != warmed {
		t.Fatalf("draws measured %d more times after warming, want none", asked-warmed)
	}
}
