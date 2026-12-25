package accessibility

import (
	"context"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/accessibility/ax"
	"github.com/y3owk1n/neru/v2/internal/adapter/accessibility/native"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

const (
	// TypicalElementCount is the initial slice capacity for elements.
	TypicalElementCount = 50

	// maxConcurrentWindows caps per-window goroutines when many windows are
	// open.
	maxConcurrentWindows = 4

	// slowCollectionThreshold is when a collection gets a warning. Past it the
	// delay before hints appear is noticeable.
	slowCollectionThreshold = 2 * time.Second
)

// Adapter implements ports.AccessibilityPort by wrapping the ax.Client.
type Adapter struct {
	logger *zap.Logger
	client ax.Client
	// detectMissionControl is hints.detect_mission_control. Atomic because a
	// reload writes it during scans.
	detectMissionControl atomic.Bool
}

// NewAdapter creates a new accessibility adapter.
func NewAdapter(
	logger *zap.Logger,
	client ax.Client,
	detectMissionControl bool,
) *Adapter {
	adapter := &Adapter{
		logger: logger,
		client: client,
	}

	adapter.detectMissionControl.Store(detectMissionControl)

	return adapter
}

// ClickableElements retrieves all clickable UI elements matching the filter.
func (a *Adapter) ClickableElements(
	ctx context.Context,
	filter ports.ElementFilter,
) ([]*element.Element, error) {
	ctxErr := a.checkContext(ctx)
	if ctxErr != nil {
		return nil, ctxErr
	}

	filter = lowerFilter(filter)

	a.logger.Debug("Getting clickable elements",
		zap.Int("role_count", len(filter.Roles)),
		zap.Bool("include_menubar", filter.IncludeMenubar),
		zap.Bool("include_dock", filter.IncludeDock),
		zap.Bool("include_notification_center", filter.IncludeNotificationCenter),
		zap.Bool("include_stage_manager", filter.IncludeStageManager),
		zap.Bool("include_pip", filter.IncludePIP),
		zap.Bool("include_screen_capture", filter.IncludeScreenCapture))

	adapterStart := time.Now()

	// Check Mission Control once so every source sees the same answer.
	var missionControlActive bool
	if a.detectMissionControl.Load() {
		missionControlActive = a.client.IsMissionControlActive()
	}

	collector := newElementCollector(a.logger)

	if !missionControlActive && !filter.SkipWindowElements {
		collector.start(ctx, "windows", func() ([]*element.Element, error) {
			return a.collectWindowElements(ctx, filter, collector)
		})
	}

	if a.client.SupportsSupplementaryElements() {
		for _, source := range a.supplementarySources(ctx, filter, missionControlActive) {
			if !source.enabled {
				continue
			}

			if missionControlActive && !source.duringMissionControl {
				continue
			}

			collector.start(ctx, source.name, func() ([]*element.Element, error) {
				return source.collect(), nil
			})
		}
	}

	awaitErr := collector.await(ctx)
	if awaitErr != nil {
		return nil, awaitErr
	}

	return a.finishCollection(collector, missionControlActive, adapterStart)
}

func stringRoles(roles []element.Role) []string {
	if len(roles) == 0 {
		return nil
	}

	result := make([]string, 0, len(roles))
	for _, role := range roles {
		result = append(result, string(role))
	}

	return result
}

// FocusedAppBundleID returns the bundle ID of the currently focused application.
func (a *Adapter) FocusedAppBundleID(ctx context.Context) (string, error) {
	err := a.checkContext(ctx)
	if err != nil {
		return "", err
	}

	focusedApp, focusedAppErr := a.client.FocusedApplication(ctx)
	if focusedAppErr != nil {
		return "", derrors.New(derrors.CodeAccessibilityFailed, "failed to get focused application")
	}
	defer focusedApp.Release()

	bundleID := focusedApp.BundleIdentifier()
	if bundleID == "" {
		return "", derrors.New(derrors.CodeAccessibilityFailed, "failed to get bundle ID")
	}

	return bundleID, nil
}

// PrimeApplication waits briefly for the app's accessibility tree to become
// queryable. See native/darwin/priming.go and
// ports.AccessibilityPort.PrimeApplication.
func (a *Adapter) PrimeApplication(ctx context.Context, bundleID string) (bool, error) {
	err := a.checkContext(ctx)
	if err != nil {
		return false, err
	}

	return native.PrimeApplication(ctx, bundleID, a.logger), nil
}

// Health checks if the accessibility permissions are granted.
func (a *Adapter) Health(ctx context.Context) error {
	err := a.checkContext(ctx)
	if err != nil {
		return err
	}

	if !a.client.CheckPermissions() {
		return derrors.New(derrors.CodeAccessibilityDenied,
			"accessibility permissions not granted, enable them in System Preferences")
	}

	return nil
}

// UpdateMissionControlDetection turns the Mission Control check on or off.
func (a *Adapter) UpdateMissionControlDetection(enabled bool) {
	a.detectMissionControl.Store(enabled)
}

// UpdateClickableRoles updates the list of clickable roles.
func (a *Adapter) UpdateClickableRoles(roles []string) {
	a.logger.Debug("Updating clickable roles", zap.Int("count", len(roles)))
	a.client.SetClickableRoles(roles)
}

// checkContext checks if the context is canceled and returns an error if so.
func (a *Adapter) checkContext(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return derrors.Wrap(ctx.Err(), derrors.CodeContextCanceled, "operation canceled")
	default:
		return nil
	}
}

// filterElements keeps the elements filter admits.
func (a *Adapter) filterElements(
	elements []*element.Element,
	filter ports.ElementFilter,
) []*element.Element {
	kept := make([]*element.Element, 0, len(elements))

	for _, elem := range elements {
		if a.MatchesFilter(elem, filter) {
			kept = append(kept, elem)
		}
	}

	return kept
}

// Adapter implements ports.AccessibilityPort.
var _ ports.AccessibilityPort = (*Adapter)(nil)

// finishCollection reports what every source together produced.
func (a *Adapter) finishCollection(
	collector *elementCollector,
	missionControlActive bool,
	start time.Time,
) ([]*element.Element, error) {
	if collector.firstError != nil {
		return nil, collector.firstError
	}

	// A window scan failure is returned only if no source found anything.
	// Otherwise it stays in the warn log. On Linux, with no supplementary
	// sources, this turns a dead AT-SPI bus into an error.
	if len(collector.elements) == 0 && collector.windowsError != nil {
		return nil, derrors.WrapAccessibilityFailed(
			collector.windowsError,
			"collect window elements",
		)
	}

	if len(collector.elements) == 0 && missionControlActive {
		// Not a failure. Mission Control skips the frontmost window, and no
		// supplementary source is on.
		a.logger.Debug("No elements collected while Mission Control is active")
	}

	elapsed := time.Since(start)
	a.logger.Debug("Total elements collected",
		zap.Int("count", len(collector.elements)),
		zap.Duration("total", elapsed))

	if elapsed > slowCollectionThreshold {
		a.logger.Warn("Clickable element collection was slow",
			zap.Duration("elapsed", elapsed),
			zap.Int("element_count", len(collector.elements)),
		)
	}

	return collector.elements, nil
}
