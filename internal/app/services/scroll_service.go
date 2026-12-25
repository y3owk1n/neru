package services

import (
	"context"
	"sync"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// ScrollDirection is the direction of a scrolling operation.
type ScrollDirection int

const (
	// ScrollDirectionUp represents upward scrolling.
	ScrollDirectionUp ScrollDirection = iota
	// ScrollDirectionDown represents downward scrolling.
	ScrollDirectionDown
	// ScrollDirectionLeft represents leftward scrolling.
	ScrollDirectionLeft
	// ScrollDirectionRight represents rightward scrolling.
	ScrollDirectionRight
)

// ScrollAmount is the magnitude of a scrolling operation.
type ScrollAmount int

const (
	// ScrollAmountChar represents character-level scrolling.
	ScrollAmountChar ScrollAmount = iota
	// ScrollAmountHalfPage represents half-page scrolling.
	ScrollAmountHalfPage
	// ScrollAmountEnd represents scrolling to the end.
	ScrollAmountEnd
)

// ScrollService runs scrolling. It doesn't embed BaseService, whose unused
// overlay port would panic through a promoted method when nil.
type ScrollService struct {
	accessibility ports.AccessibilityPort
	mouse         ports.MousePort
	system        ports.SystemPort

	mu     sync.RWMutex
	config config.ScrollConfig
	logger *zap.Logger
}

// NewScrollService creates a scroll service.
func NewScrollService(
	accessibility ports.AccessibilityPort,
	mouse ports.MousePort,
	system ports.SystemPort,
	config config.ScrollConfig,
	logger *zap.Logger,
) *ScrollService {
	if logger == nil {
		logger = zap.NewNop()
	}

	return &ScrollService{
		accessibility: accessibility,
		mouse:         mouse,
		system:        system,
		config:        config,
		logger:        logger.Named("service.scroll"),
	}
}

// Scroll scrolls in direction by amount. A stepOverride > 0 replaces the
// configured step. modifiers are held during the scroll, which zooms in apps
// that read them.
func (s *ScrollService) Scroll(
	ctx context.Context,
	direction ScrollDirection,
	amount ScrollAmount,
	stepOverride int,
	modifiers action.Modifiers,
) error {
	deltaX, deltaY := s.calculateDelta(ctx, direction, amount, stepOverride)

	// A scroll targets the window under the cursor, so finish any cursor
	// animation first (ports.CursorSettler).
	if settler, ok := s.system.(ports.CursorSettler); ok {
		err := settler.SettleCursor(ctx)
		if err != nil {
			// Debug, since this runs per keypress.
			s.logger.Debug("Failed to settle cursor animation", zap.Error(err))
		}
	}

	// modifiers.String() allocates, so build fields only at debug level.
	if ce := s.logger.Check(zapcore.DebugLevel, "Scrolling"); ce != nil {
		ce.Write(
			zap.Int("direction", int(direction)),
			zap.Int("amount", int(amount)),
			zap.Int("delta_x", deltaX),
			zap.Int("delta_y", deltaY),
			zap.String("modifiers", modifiers.String()))
	}

	scrollErr := s.mouse.Scroll(ctx, deltaX, deltaY, modifiers)
	if scrollErr != nil {
		// Keep CodeNotSupported from a backend that can't hold the modifiers,
		// so the reply says so.
		if derrors.IsNotSupported(scrollErr) {
			return scrollErr
		}

		return derrors.WrapActionFailed(scrollErr, "scroll")
	}

	return nil
}

// Health returns the accessibility port's health error.
func (s *ScrollService) Health(ctx context.Context) map[string]error {
	return map[string]error{
		"accessibility": s.accessibility.Health(ctx),
	}
}

// UpdateConfig replaces the scroll config.
func (s *ScrollService) UpdateConfig(config config.ScrollConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.config = config

	s.logger.Debug("Scroll configuration updated",
		zap.Int("scroll_step", config.ScrollStep),
		zap.Int("scroll_step_full", config.ScrollStepFull))
}

// IsScrollInverted reports whether scroll inversion is on.
func (s *ScrollService) IsScrollInverted() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.config.InvertScroll
}

// SetInvertScroll sets the scroll direction inversion state.
func (s *ScrollService) SetInvertScroll(inverted bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.config.InvertScroll = inverted
	s.logger.Debug("Scroll invert set", zap.Bool("invert_scroll", s.config.InvertScroll))
}

// calculateDelta computes the scroll delta. A stepOverride > 0 wins over config.
func (s *ScrollService) calculateDelta(
	ctx context.Context,
	direction ScrollDirection,
	amount ScrollAmount,
	stepOverride int,
) (int, int) {
	var (
		deltaX, deltaY int
		baseScroll     int
		invertScroll   bool
	)

	// Snapshot under lock, release before the accessibility call.
	s.mu.RLock()
	scrollStep := s.config.ScrollStep
	scrollStepHalf := s.config.ScrollStepHalf
	scrollStepFull := s.config.ScrollStepFull
	invertScroll = s.config.InvertScroll
	configSnapshot := s.config
	s.mu.RUnlock()

	if stepOverride > 0 {
		baseScroll = stepOverride
	} else {
		// Look up the focused app only when per-app overrides exist.
		if len(configSnapshot.AppConfigs) > 0 {
			bundleID, err := s.accessibility.FocusedAppBundleID(ctx)

			if err == nil && bundleID != "" {
				if appConfig := configSnapshot.AppConfigForBundleID(bundleID); appConfig != nil {
					if appConfig.ScrollStep != nil {
						scrollStep = *appConfig.ScrollStep
					}

					if appConfig.ScrollStepHalf != nil {
						scrollStepHalf = *appConfig.ScrollStepHalf
					}

					if appConfig.ScrollStepFull != nil {
						scrollStepFull = *appConfig.ScrollStepFull
					}
				}
			}
		}

		switch amount {
		case ScrollAmountChar:
			baseScroll = scrollStep
		case ScrollAmountHalfPage:
			baseScroll = scrollStepHalf
		case ScrollAmountEnd:
			baseScroll = scrollStepFull
		}
	}

	switch direction {
	case ScrollDirectionUp:
		deltaY = baseScroll
	case ScrollDirectionDown:
		deltaY = -baseScroll
	case ScrollDirectionLeft:
		deltaX = baseScroll
	case ScrollDirectionRight:
		deltaX = -baseScroll
	}

	if invertScroll {
		deltaX = -deltaX
		deltaY = -deltaY
	}

	return deltaX, deltaY
}
