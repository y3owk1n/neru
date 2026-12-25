package stickyindicator

import (
	"runtime"

	"github.com/y3owk1n/neru/v2/internal/app/services/indicator"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// Service manages the sticky modifiers indicator's visibility, size and
// symbols.
type Service struct {
	indicator.Base
}

// NewService creates a sticky indicator service.
func NewService(
	system ports.SystemPort,
	overlay ports.OverlayPort,
) *Service {
	return &Service{
		Base: indicator.NewBase(ports.StickyModifiersIndicator, system, overlay),
	}
}

// UpdateIndicatorPosition draws the sticky modifiers indicator showing symbols
// (e.g. "⌘⇧") at the given position.
func (s *Service) UpdateIndicatorPosition(posX, posY int, symbols string) {
	overlay := s.Overlay()
	if overlay == nil {
		return
	}

	overlay.DrawStickyModifiersIndicator(posX, posY, symbols)
}

// cmdSymbol returns "⌘" on macOS and "❖" (Super/Windows) elsewhere.
func cmdSymbol() string {
	if runtime.GOOS == "darwin" {
		return "⌘"
	}

	return "❖"
}

// ModifierSymbolsString converts a Modifiers bitmask to a display string.
func ModifierSymbolsString(mods action.Modifiers) string {
	if mods == 0 {
		return ""
	}

	var symbols string
	if mods.Has(action.ModCmd) {
		symbols += cmdSymbol()
	}

	if mods.Has(action.ModShift) {
		symbols += "⇧"
	}

	if mods.Has(action.ModAlt) {
		symbols += "⌥"
	}

	if mods.Has(action.ModCtrl) {
		symbols += "⌃"
	}

	return symbols
}
