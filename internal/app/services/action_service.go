package services

import (
	"context"
	"image"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/action"
	"github.com/y3owk1n/neru/internal/domain/element"
	"github.com/y3owk1n/neru/internal/ports"
)

// ActionService handles executing actions on UI elements.
type ActionService struct {
	BaseService

	mouse ports.MousePort

	configMu sync.RWMutex
	config   config.MouseActionConfig
	logger   *zap.Logger
}

// NewActionService creates an action service.
func NewActionService(
	accessibility ports.AccessibilityPort,
	mouse ports.MousePort,
	overlay ports.OverlayPort,
	system ports.SystemPort,
	logger *zap.Logger,
) *ActionService {
	if logger == nil {
		logger = zap.NewNop()
	}

	return &ActionService{
		BaseService: NewBaseService(accessibility, overlay, system),
		mouse:       mouse,
		config:      config.DefaultConfig().MouseAction,
		logger:      logger.Named("service.action"),
	}
}

// UpdateConfig updates the mouse action indicator configuration.
func (s *ActionService) UpdateConfig(cfg config.MouseActionConfig) {
	s.configMu.Lock()
	defer s.configMu.Unlock()

	s.config = cfg
}

// PerformActionAtPoint parses actionString and performs it at point.
func (s *ActionService) PerformActionAtPoint(
	ctx context.Context,
	actionString string,
	point image.Point,
	modifiers action.Modifiers,
) error {
	actionType, actionTypeErr := action.ParseType(actionString)
	if actionTypeErr != nil {
		return derrors.WrapConfigFailed(actionTypeErr, "validate action type")
	}

	s.logger.Debug("Performing action at point",
		zap.String("action", actionType.String()),
		zap.Int("x", point.X),
		zap.Int("y", point.Y),
		zap.String("modifiers", modifiers.String()))

	performActionErr := s.mouse.PerformActionAtPoint(ctx, actionType, point, modifiers)
	if performActionErr != nil {
		return derrors.WrapActionFailed(performActionErr, actionType.String()+" at point")
	}

	s.drawMouseActionIndicator(point, actionType)

	return nil
}

// mouseActionIndicatorIncludes reports whether actions names actionType.
// Entries are parsed first so deprecated spellings (mouse_down, mouse_up) match.
func mouseActionIndicatorIncludes(actions []string, actionType action.Type) bool {
	return slices.ContainsFunc(actions, func(configured string) bool {
		configuredType, parseErr := action.ParseType(configured)

		return parseErr == nil && configuredType == actionType
	})
}

// FocusedAppBundleID returns the bundle ID of the currently focused application.
func (s *ActionService) FocusedAppBundleID(ctx context.Context) (string, error) {
	return s.accessibility.FocusedAppBundleID(ctx)
}

// MoveCursorToElement moves the cursor to the center of the specified element.
func (s *ActionService) MoveCursorToElement(
	ctx context.Context,
	element *element.Element,
) error {
	center := element.Center()

	return s.system.MoveCursorToPoint(ctx, center, false)
}

// MoveCursorToPoint moves the cursor to the specified point.
func (s *ActionService) MoveCursorToPoint(ctx context.Context, point image.Point) error {
	return s.system.MoveCursorToPoint(ctx, point, false)
}

// MoveCursorToPointAndWait moves the cursor to point and waits for any cursor
// animation to finish.
func (s *ActionService) MoveCursorToPointAndWait(
	ctx context.Context,
	point image.Point,
	bypassSmooth ...bool,
) error {
	shouldBypass := len(bypassSmooth) > 0 && bypassSmooth[0]

	err := s.system.MoveCursorToPoint(ctx, point, shouldBypass)
	if err != nil {
		return err
	}

	return s.system.WaitForCursorIdle(ctx)
}

// clampToScreenBounds clamps point inside bounds.
func clampToScreenBounds(point image.Point, bounds image.Rectangle) image.Point {
	maxX := max(bounds.Max.X-1, bounds.Min.X)
	maxY := max(bounds.Max.Y-1, bounds.Min.Y)

	return image.Point{
		X: min(max(point.X, bounds.Min.X), maxX),
		Y: min(max(point.Y, bounds.Min.Y), maxY),
	}
}

// MoveMouseTo moves the cursor to absolute coordinates, clamped to the screen.
// bypassSmooth skips smooth cursor, for keyboard-driven moves.
func (s *ActionService) MoveMouseTo(
	ctx context.Context,
	targetX, targetY int,
	bypassSmooth ...bool,
) error {
	screenBounds, err := s.system.ScreenBounds(ctx)
	if err != nil {
		return derrors.WrapAccessibilityFailed(err, "get screen bounds")
	}

	shouldBypass := len(bypassSmooth) > 0 && bypassSmooth[0]

	return s.moveMouseWithBounds(
		ctx,
		image.Point{X: targetX, Y: targetY},
		screenBounds,
		shouldBypass,
	)
}

// ReleaseHeldButtons releases any mouse button Neru still holds, so an
// interrupted drag doesn't leave a button down. Mode exit calls it. It waits
// for any cursor animation first, or a grid drag would end part-way to its cell.
func (s *ActionService) ReleaseHeldButtons(ctx context.Context) error {
	if s.mouse == nil {
		return nil
	}

	if settler, ok := s.system.(ports.CursorSettler); ok {
		err := settler.SettleCursor(ctx)
		if err != nil {
			s.logger.Warn("Failed to settle cursor animation", zap.Error(err))
		}
	}

	return s.mouse.ReleaseHeldButtons(ctx)
}

// MoveMouseRelative moves the cursor by a delta in points, so it travels as
// far on a scaled Windows or X11 display as on macOS. A
// ports.RelativeCursorMover may apply it first (natively on Wayland, animated on macOS with
// smooth_cursor.move_mouse_enabled). bypassSmooth only affects the read and
// warp fallback, where it skips the jump animator.
func (s *ActionService) MoveMouseRelative(
	ctx context.Context,
	deltaX, deltaY int,
	bypassSmooth ...bool,
) error {
	shouldBypass := len(bypassSmooth) > 0 && bypassSmooth[0]

	scale := s.cursorScreenScale(ctx)
	deltaX = scaleDistance(deltaX, scale)
	deltaY = scaleDistance(deltaY, scale)

	if mover, ok := s.system.(ports.RelativeCursorMover); ok {
		handled, err := mover.MoveCursorBy(ctx, image.Point{X: deltaX, Y: deltaY})
		if handled {
			return err
		}
	}

	cursorPos, err := s.system.CursorPosition(ctx)
	if err != nil {
		return derrors.WrapAccessibilityFailed(err, "get cursor position")
	}

	return s.MoveMouseTo(ctx, cursorPos.X+deltaX, cursorPos.Y+deltaY, shouldBypass)
}

// cursorSyncTimeout bounds the cursor cache refresh before an action, matching
// modes.cursorSyncTimeout. A slow compositor falls back to the cached position.
const cursorSyncTimeout = 150 * time.Millisecond

// CursorPositionForAction returns the cursor position an action targets. It
// waits for any cursor animation (ports.CursorSettler), then refreshes the
// cursor cache (ports.CursorSynchronizer). On Wayland a hand-moved mouse
// leaves that cache stale when no mode activation resynced it. Observers that
// mustn't cut an animation short use CursorPosition.
func (s *ActionService) CursorPositionForAction(ctx context.Context) (image.Point, error) {
	if settler, ok := s.system.(ports.CursorSettler); ok {
		err := settler.SettleCursor(ctx)
		if err != nil {
			s.logger.Warn("Failed to settle cursor animation", zap.Error(err))
		}
	}

	err := s.syncCursorCache(ctx)
	if err != nil {
		s.logger.Warn(
			"Failed to sync cursor position; action target may be stale",
			zap.Error(err),
		)
	}

	return s.system.CursorPosition(ctx)
}

// ObservedCursorPosition returns the cursor position for reporting. It
// refreshes the cursor cache like CursorPositionForAction and returns a failed
// refresh as an error. It doesn't wait for an animation, so a glide isn't cut
// short.
func (s *ActionService) ObservedCursorPosition(ctx context.Context) (image.Point, error) {
	err := s.syncCursorCache(ctx)
	if err != nil {
		return image.Point{}, err
	}

	return s.system.CursorPosition(ctx)
}

// CursorPosition returns the current cursor position.
func (s *ActionService) CursorPosition(ctx context.Context) (image.Point, error) {
	return s.system.CursorPosition(ctx)
}

// Display is one connected display as the query commands report it.
type Display struct {
	Name   string
	Bounds image.Rectangle
	// Scale is physical pixels per apparent unit (ports.SystemPort.ScreenScale).
	Scale float64
}

// Displays lists connected displays with their scale, in platform order. Scale
// is 1 where the platform can't read it.
func (s *ActionService) Displays(ctx context.Context) ([]Display, error) {
	screens, err := s.system.Screens(ctx)
	if err != nil {
		return nil, err
	}

	displays := make([]Display, len(screens))
	for idx, screen := range screens {
		scale, scaleErr := s.system.ScreenScale(ctx, screen.Bounds)
		if scaleErr != nil {
			if !derrors.IsNotSupported(scaleErr) {
				return nil, scaleErr
			}

			scale = 1
		}

		displays[idx] = Display{Name: screen.Name, Bounds: screen.Bounds, Scale: scale}
	}

	return displays, nil
}

// FocusedWindowBounds returns the focused window's bounds, and false when no
// window has focus. See ports.SystemPort.FocusedWindowBounds for its errors.
func (s *ActionService) FocusedWindowBounds(ctx context.Context) (image.Rectangle, bool, error) {
	return s.system.FocusedWindowBounds(ctx)
}

// ScreenBounds returns the bounds of the active screen.
func (s *ActionService) ScreenBounds(ctx context.Context) (image.Rectangle, error) {
	return s.system.ScreenBounds(ctx)
}

// MoveMouseToCenter moves the cursor to the active screen's center plus an
// offset.
func (s *ActionService) MoveMouseToCenter(ctx context.Context, offsetX, offsetY int) error {
	screenBounds, err := s.system.ScreenBounds(ctx)
	if err != nil {
		return derrors.WrapAccessibilityFailed(err, "get screen bounds")
	}

	centerX := screenBounds.Min.X + screenBounds.Dx()/2 //nolint:mnd
	centerY := screenBounds.Min.Y + screenBounds.Dy()/2 //nolint:mnd
	target := image.Point{X: centerX + offsetX, Y: centerY + offsetY}

	return s.moveMouseWithBounds(
		ctx,
		target,
		screenBounds,
		false,
		zap.Int("offset_x", offsetX),
		zap.Int("offset_y", offsetY),
	)
}

// MoveMouseToCenterOfMonitor moves the cursor to the named monitor's center
// plus an offset. The name matches the OS display name case-insensitively
// (e.g. "Built-in Retina Display", "DELL U2720Q").
func (s *ActionService) MoveMouseToCenterOfMonitor(
	ctx context.Context,
	monitorName string,
	offsetX, offsetY int,
) error {
	screens, err := s.system.Screens(ctx)
	if err != nil {
		return derrors.WrapAccessibilityFailed(err, "enumerate screens")
	}

	screen, found := ports.ScreenByName(screens, monitorName)
	if !found {
		// List the available names in the error.
		available := ""

		names := ports.ScreenNames(screens)
		if len(names) > 0 {
			available = "; available monitors: " + strings.Join(names, ", ")
		}

		return derrors.Newf(
			derrors.CodeInvalidInput,
			"monitor not found: %s%s",
			monitorName,
			available,
		)
	}

	bounds := screen.Bounds
	centerX := bounds.Min.X + bounds.Dx()/2 //nolint:mnd
	centerY := bounds.Min.Y + bounds.Dy()/2 //nolint:mnd
	target := image.Point{X: centerX + offsetX, Y: centerY + offsetY}

	return s.moveMouseWithBounds(
		ctx,
		target,
		bounds,
		false,
		zap.String("monitor", monitorName),
		zap.Int("offset_x", offsetX),
		zap.Int("offset_y", offsetY),
	)
}

// MoveMouseToCenterOfWindow moves the cursor to the focused window's center
// plus an offset.
func (s *ActionService) MoveMouseToCenterOfWindow(
	ctx context.Context,
	offsetX, offsetY int,
) error {
	bounds, found, err := s.system.FocusedWindowBounds(ctx)
	if err != nil {
		// Pass CodeNotSupported through. As an accessibility failure it would
		// send the user to check a permission.
		if derrors.IsNotSupported(err) {
			return err
		}

		return derrors.WrapAccessibilityFailed(err, "get focused window bounds")
	}

	if !found {
		return derrors.New(
			derrors.CodeAccessibilityFailed,
			"no focused window found",
		)
	}

	centerX := bounds.Min.X + bounds.Dx()/2 //nolint:mnd
	centerY := bounds.Min.Y + bounds.Dy()/2 //nolint:mnd
	target := image.Point{X: centerX + offsetX, Y: centerY + offsetY}

	return s.moveMouseWithBounds(
		ctx,
		target,
		bounds,
		false,
		zap.Int("offset_x", offsetX),
		zap.Int("offset_y", offsetY),
	)
}

// cursorScreenScale is ports.SystemPort.ScreenScale for the screen under the
// cursor, 1 when it can't be read.
func (s *ActionService) cursorScreenScale(ctx context.Context) float64 {
	bounds, err := s.system.ScreenBounds(ctx)
	if err != nil {
		return 1
	}

	scale, err := s.system.ScreenScale(ctx, bounds)
	if err != nil {
		if !derrors.IsNotSupported(err) {
			s.logger.Debug("Failed to read screen scale", zap.Error(err))
		}

		return 1
	}

	if scale <= 0 {
		return 1
	}

	return scale
}

// scaleDistance converts apparent units to pixels.
func scaleDistance(distance int, scale float64) int {
	return int(math.Round(float64(distance) * scale))
}

// syncCursorCache refreshes the cursor cache if the platform has one
// (ports.CursorSynchronizer), bounded by cursorSyncTimeout.
func (s *ActionService) syncCursorCache(ctx context.Context) error {
	syncer, ok := s.system.(ports.CursorSynchronizer)
	if !ok {
		return nil
	}

	syncCtx, cancel := context.WithTimeout(ctx, cursorSyncTimeout)
	defer cancel()

	return syncer.SyncCursorPosition(syncCtx)
}

func (s *ActionService) drawMouseActionIndicator(point image.Point, actionType action.Type) {
	cfg := s.mouseActionConfig()
	if !cfg.Enabled || !mouseActionIndicatorIncludes(cfg.Actions, actionType) {
		return
	}

	style := ports.MouseActionIndicatorStyle{
		Size:        cfg.UI.Size,
		BorderWidth: cfg.UI.BorderWidth,
		BackgroundColor: cfg.UI.BackgroundColor.ForTheme(
			s.system,
			config.MouseActionBackgroundColorLight,
			config.MouseActionBackgroundColorDark,
		),
		BorderColor: cfg.UI.BorderColor.ForTheme(
			s.system,
			config.MouseActionBorderColorLight,
			config.MouseActionBorderColorDark,
		),
		Shape:        cfg.UI.Shape,
		DurationMS:   cfg.Animation.DurationMS,
		StartScale:   cfg.Animation.StartScale,
		EndScale:     cfg.Animation.EndScale,
		StartOpacity: cfg.Animation.StartOpacity,
		EndOpacity:   cfg.Animation.EndOpacity,
		Easing:       cfg.Animation.Easing,
	}

	s.overlay.DrawMouseActionIndicator(point, style)
}

func (s *ActionService) mouseActionConfig() config.MouseActionConfig {
	s.configMu.RLock()
	defer s.configMu.RUnlock()

	return s.config
}

// moveMouseWithBounds clamps target to screenBounds and moves the cursor.
func (s *ActionService) moveMouseWithBounds(
	ctx context.Context,
	target image.Point,
	screenBounds image.Rectangle,
	bypassSmooth bool,
	fields ...zap.Field,
) error {
	clamped := clampToScreenBounds(target, screenBounds)

	// Runs per keypress, so build fields only at debug level.
	if ce := s.logger.Check(zapcore.DebugLevel, "Moving mouse cursor"); ce != nil {
		ce.Write(append([]zap.Field{
			zap.Int("x", clamped.X),
			zap.Int("y", clamped.Y),
			zap.Bool("clamped", clamped != target),
			zap.Bool("bypass_smooth", bypassSmooth),
		}, fields...)...)
	}

	err := s.system.MoveCursorToPoint(ctx, clamped, bypassSmooth)
	if err != nil {
		return err
	}

	return s.system.WaitForCursorIdle(ctx)
}
