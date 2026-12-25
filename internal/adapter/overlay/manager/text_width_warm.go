package manager

import (
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// WarmBadgeTextWidths premeasures every face a backend sizes boxes with via
// badge.TextWidth, so per keystroke redraws don't hit the text layer. Call on
// each new config. macOS skips it, since only monitor select measures there
// and its first draw fills the cache. Faces warm at their drawn weight and
// resolved family.
func WarmBadgeTextWidths(cfg *config.Config) {
	if cfg == nil {
		return
	}

	const (
		bold    = true
		regular = false
	)

	indicatorTexts := cfg.ModeIndicator.Scroll.Text + cfg.ModeIndicator.Hints.Text +
		cfg.ModeIndicator.Grid.Text + cfg.ModeIndicator.RecursiveGrid.Text +
		cfg.ModeIndicator.Bisect.Text + cfg.ModeIndicator.MonitorSelect.Text +
		cfg.ModeIndicator.Vim.Text

	monitorSubtitleFamily := cfg.MonitorSelect.UI.SubtitleFontFamily
	if monitorSubtitleFamily == "" {
		monitorSubtitleFamily = cfg.MonitorSelect.UI.FontFamily
	}

	for _, face := range []struct {
		family string
		bold   bool
		extra  string
	}{
		{cfg.Hints.UI.FontFamily, bold, cfg.Hints.HintCharacters},
		{cfg.Hints.SearchInputUI.FontFamily, regular, ""},
		{cfg.RecursiveGrid.UI.FontFamily, regular, cfg.RecursiveGrid.UI.LabelChar},
		{cfg.Bisect.UI.FontFamily, regular, cfg.Bisect.UI.LabelChar},
		{cfg.ModeIndicator.UI.FontFamily, bold, indicatorTexts},
		{cfg.StickyModifiers.UI.FontFamily, bold, ""},
		{cfg.MonitorSelect.UI.FontFamily, bold, cfg.MonitorSelect.Characters},
		{monitorSubtitleFamily, regular, ""},
	} {
		badge.WarmTextWidths(ports.ResolveFont(face.family), face.bold, face.extra)
	}
}
