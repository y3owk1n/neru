//go:build windows

package windows

import (
	"image"
	"strings"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/overlay/manager"
	"github.com/y3owk1n/neru/internal/adapter/overlay/render/badge"
	winplatform "github.com/y3owk1n/neru/internal/adapter/platform/windows"
)

// Manager implements the optional monitor select extension.
var _ manager.MonitorSelector = (*Manager)(nil)

// DrawMonitorSelect draws one labeled panel per monitor, each in a layered
// window covering that monitor, like the NSPanel per display on macOS. Windows
// are kept between draws. Extra ones are hidden, so they can be reused.
func (m *Manager) DrawMonitorSelect(
	targets []manager.MonitorSelectTarget,
	style manager.MonitorSelectStyle,
) error {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	backdrop := badge.ParseHexARGB(style.BackdropColor)
	hasBackdrop := strings.TrimSpace(style.BackdropColor) != ""
	background := badge.ParseHexARGB(style.BackgroundColor)
	border := badge.ParseHexARGB(style.BorderColor)
	text := badge.ParseHexARGB(style.TextColor)
	subtitleText := badge.ParseHexARGB(style.SubtitleTextColor)
	drawn := 0

	for _, target := range targets {
		if target.Bounds.Empty() {
			continue
		}

		win, err := m.monitorWindowLocked(drawn, target.Bounds)
		if err != nil {
			// Hide panels already shown, since the failed draw isn't recorded.
			m.hideMonitorWindowsLocked()

			return err
		}

		drawn++

		// Rects are global. Window pixels start at the monitor's origin.
		local := target.Bounds.Sub(target.Bounds.Min)

		win.Clear()

		if hasBackdrop {
			win.FillRect(local, backdrop)
		}

		scale := win.Scale()
		borderWidth := float64(style.BorderWidth) * scale

		// Fit text per monitor, then lay out the panel from the fitted style.
		fitted := style.FittedTo(target, scale)
		labelFont := float64(fitted.FontSize) * scale
		subtitleFont := float64(fitted.SubtitleFontSize) * scale

		panel, labelRect, subtitleRect, radius := manager.LayoutMonitorSelectPanel(
			target.Bounds, target.Label, target.Subtitle, fitted, scale, roundPixels,
		)
		panel = panel.Sub(target.Bounds.Min)
		labelRect = labelRect.Sub(target.Bounds.Min)
		subtitleRect = subtitleRect.Sub(target.Bounds.Min)

		win.FillRoundedRect(panel, radius, background)

		if borderWidth > 0 {
			win.StrokeRoundedRect(panel, radius, border, borderWidth)
		}

		win.DrawTextCentered(target.Label, labelRect, style.FontFamily, labelFont, text, true)

		if target.Subtitle != "" {
			win.DrawTextCentered(
				target.Subtitle, subtitleRect, style.SubtitleFontFamily, subtitleFont, subtitleText,
				false,
			)
		}

		flushErr := win.Flush()
		if flushErr != nil && m.logger != nil {
			m.logger.Warn("Monitor select panel flush failed", zap.Error(flushErr))
		}

		win.Show()
	}

	for _, win := range m.monitorWins[drawn:] {
		win.Hide()
	}

	return nil
}

// monitorWindowLocked returns the panel window for index, covering bounds.
// It creates one when missing or unhealthy.
func (m *Manager) monitorWindowLocked(
	index int,
	bounds image.Rectangle,
) (*winplatform.OverlayWindow, error) {
	if index < len(m.monitorWins) && m.monitorWins[index].Healthy() {
		win := m.monitorWins[index]

		return win, win.ResizeTo(bounds.Min.X, bounds.Min.Y, bounds.Dx(), bounds.Dy())
	}

	win, err := winplatform.NewOverlayWindowAt(bounds.Min.X, bounds.Min.Y, bounds.Dx(), bounds.Dy())
	if err != nil {
		return nil, err
	}

	if index < len(m.monitorWins) {
		m.monitorWins[index].Destroy()
		m.monitorWins[index] = win
	} else {
		m.monitorWins = append(m.monitorWins, win)
	}

	return win, nil
}

// HideMonitorSelect takes every panel window off the screen.
func (m *Manager) HideMonitorSelect() {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	m.hideMonitorWindowsLocked()
}

func (m *Manager) hideMonitorWindowsLocked() {
	for _, win := range m.monitorWins {
		win.Hide()
	}
}

// destroyMonitorWindowsLocked releases the panel windows. Called from Destroy
// with renderMu held.
func (m *Manager) destroyMonitorWindowsLocked() {
	for _, win := range m.monitorWins {
		win.Destroy()
	}

	m.monitorWins = nil
}
