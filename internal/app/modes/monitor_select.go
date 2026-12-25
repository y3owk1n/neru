package modes

import (
	"context"
	"image"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
)

// Mode, then the optional extensions the picker implements (extensions.go).
var (
	_ Mode           = (*MonitorSelectMode)(nil)
	_ inputEditor    = (*MonitorSelectMode)(nil)
	_ themeRefresher = (*MonitorSelectMode)(nil)
)

// MonitorSelectMode implements the Mode interface for interactive monitor picking.
type MonitorSelectMode struct {
	baseMode
}

// NewMonitorSelectMode creates a new monitor_select mode implementation.
func NewMonitorSelectMode(handler *handlerState) *MonitorSelectMode {
	return &MonitorSelectMode{
		baseMode: newBaseMode(handler, "MonitorSelectMode"),
	}
}

// Activate opens the monitor picker.
func (m *MonitorSelectMode) Activate(activation modecmd.Activation) {
	m.handler.activateMonitorSelectMode(activation)
}

// HandleKey processes a key press within the monitor picker.
func (m *MonitorSelectMode) HandleKey(key string) {
	m.handler.handleMonitorSelectKey(key)
}

// RefreshForMonitorMove redraws the panels cleared with the frame before the
// warp.
func (m *MonitorSelectMode) RefreshForMonitorMove(_ context.Context, _ image.Rectangle) {
	m.handler.refreshMonitorSelectForMonitorMove()
}

// RefreshForThemeChange redraws the picker panels in the new colors. They're
// separate panels, so nothing else redraws them.
func (m *MonitorSelectMode) RefreshForThemeChange() bool {
	if m.handler.monitorSelect == nil {
		return false
	}

	m.handler.redrawMonitorSelect()

	return true
}

// Exit tears the monitor picker down.
func (m *MonitorSelectMode) Exit() {
	m.handler.cleanupMonitorSelectMode()
}

// ResetInput clears the typed monitor label and puts the highlight back on the
// first target.
func (m *MonitorSelectMode) ResetInput() {
	if m.handler.monitorSelect == nil {
		return
	}

	m.handler.monitorSelect.input = ""
	m.handler.monitorSelect.selectedIndex = 0

	m.handler.redrawMonitorSelect()
}

// Backspace takes back the last character of the monitor label being typed.
func (m *MonitorSelectMode) Backspace() {
	if m.handler.monitorSelect == nil {
		return
	}

	m.handler.monitorSelect.Backspace()

	m.handler.redrawMonitorSelect()
}

func (h *handlerState) activateMonitorSelectMode(_ modecmd.Activation) {
	err := h.validateModeActivation(
		"",
		domain.ModeNameMonitorSelect,
		h.config.MonitorSelect.Enabled,
	)
	if err != nil {
		h.logger.Debug("Mode activation refused",
			zap.String("mode", domain.ModeNameMonitorSelect), zap.Error(err))

		h.activationRefusal = err

		return
	}

	h.prepareForModeActivation()

	monitors, err := h.discoverMonitorsForSelection()
	if err != nil {
		if derrors.IsNotSupported(err) {
			h.reportMonitorSelectNotSupported()
		} else {
			h.logger.Error("Failed to discover monitors for monitor_select", zap.Error(err))
		}

		h.activationRefusal = err

		return
	}

	session := newMonitorSelectSession(monitors, h.config.MonitorSelect)
	if session == nil {
		if len(monitors) == 1 {
			// One monitor confirms at once, so wait_for_mode_exit --bail sees
			// a completed selection.
			h.appState.SetModeExitReason(state.ModeExitReasonCompleted)
			h.exitMode()
			h.confirmMonitorSelect(&monitors[0])
		} else {
			h.logger.Warn("Monitor select activation skipped, no selectable monitors")

			h.activationRefusal = derrors.New(derrors.CodeActionFailed, "no selectable monitors")
		}

		return
	}

	// Keep the keyboard across the switch. From idle the exit and release are
	// no-ops.
	defer h.exitModeForTransition()()

	h.monitorSelect = session

	// A failed draw leaves the overlay switched to the picker, so clear it.
	err = h.showFrameResult(h.monitorSelectFrame(), "show monitor_select overlay")
	if err != nil {
		h.monitorSelect = nil

		h.clearOverlayFrame()

		if derrors.IsNotSupported(err) {
			h.reportMonitorSelectNotSupported()
		}

		h.activationRefusal = err

		return
	}

	h.enterMode(domain.ModeMonitorSelect)
	h.startIndicatorPolling(domain.ModeMonitorSelect)
	h.logger.Info("Monitor select mode activated", zap.Int("targets", len(session.targets)))
}

func (h *handlerState) handleMonitorSelectKey(key string) {
	if h.monitorSelect == nil {
		return
	}

	if target := h.monitorSelect.HandleCharacter(key); target != nil {
		h.confirmMonitorSelect(target)

		return
	}

	h.redrawMonitorSelect()
}

func (h *handlerState) confirmMonitorSelect(target *monitorSelectTarget) {
	if target == nil {
		return
	}

	bounds := target.Bounds
	center := image.Point{
		X: bounds.Min.X + bounds.Dx()/2,
		Y: bounds.Min.Y + bounds.Dy()/2,
	}

	h.appState.SetModeExitReason(state.ModeExitReasonCompleted)
	h.exitMode()

	go func() {
		if h.actionService == nil || h.system == nil {
			return
		}

		// Serialized with move_monitor so monitor_move events stay in order.
		h.outer.moveMonitorMu.Lock()
		defer h.outer.moveMonitorMu.Unlock()

		h.syncCursorPosition(h.ctx)
		from, fromErr := h.system.ScreenBounds(h.ctx)

		err := h.actionService.MoveCursorToPointAndWait(h.ctx, center, true)
		if err != nil {
			h.logger.Error("Failed to move cursor to selected monitor",
				zap.Error(err),
			)

			return
		}

		h.publishMonitorMove(from, fromErr, bounds, target.Name)
	}()
}

// cleanupMonitorSelectMode ends the session. The common cleanup after it
// clears the panels with the frame.
func (h *handlerState) cleanupMonitorSelectMode() {
	h.monitorSelect = nil
}

func (h *handlerState) discoverMonitorsForSelection() ([]monitorSelectTarget, error) {
	if h.system == nil {
		return nil, derrors.New(
			derrors.CodeNotSupported,
			"system integration unavailable",
		)
	}

	screens, err := h.system.Screens(h.ctx)
	if err != nil {
		return nil, err
	}

	screens = distinctScreens(screens)

	monitors := make([]monitorSelectTarget, 0, len(screens))
	for _, screen := range screens {
		monitors = append(monitors, monitorSelectTarget{
			Name:   screen.Name,
			Bounds: screen.Bounds,
		})
	}

	return monitors, nil
}

func (h *handlerState) reportMonitorSelectNotSupported() {
	h.logger.Warn("Monitor select is not supported on this platform")

	if h.system == nil {
		return
	}

	// A notification is a blocking session bus call on Linux, so keep it off
	// h.mu. The goroutine uses only these copies.
	system, logger, ctx := h.system, h.logger, h.ctx

	go func() {
		err := system.ShowNotification(
			ctx,
			"neru monitor_select",
			"Not supported on this platform",
		)
		if err != nil {
			logger.Warn("Could not notify that monitor_select is unsupported", zap.Error(err))
		}
	}()
}
