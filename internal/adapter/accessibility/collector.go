package accessibility

import (
	"context"
	"strings"
	"sync"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/accessibility/ax"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/element"
	"github.com/y3owk1n/neru/internal/ports"
)

// lowerFilter lowercases the filter's text fields once, up front.
func lowerFilter(filter ports.ElementFilter) ports.ElementFilter {
	filter.TitleContains = strings.ToLower(filter.TitleContains)
	filter.DescriptionContains = strings.ToLower(filter.DescriptionContains)
	filter.ValueContains = strings.ToLower(filter.ValueContains)

	if len(filter.TextContainsList) > 0 {
		lowered := make([]string, len(filter.TextContainsList))
		for index, text := range filter.TextContainsList {
			lowered[index] = strings.ToLower(text)
		}

		filter.TextContainsList = lowered
	}

	return filter
}

// elementCollector runs every source in parallel and appends to one list
// under mu.
type elementCollector struct {
	logger *zap.Logger

	wait sync.WaitGroup
	mu   sync.Mutex

	elements []*element.Element

	// firstError fails the collection. A source that can't be queried makes
	// the result untrustworthy.
	firstError error

	// windowsError is reported only if nothing was collected, so one bad
	// popover doesn't discard the frontmost window.
	windowsError error
}

// newElementCollector returns an empty collector.
func newElementCollector(logger *zap.Logger) *elementCollector {
	return &elementCollector{
		logger:   logger,
		elements: make([]*element.Element, 0, TypicalElementCount),
	}
}

// start runs one source. name labels its failure.
func (c *elementCollector) start(
	ctx context.Context,
	name string,
	query func() ([]*element.Element, error),
) {
	c.wait.Go(func() {
		select {
		case <-ctx.Done():
			return
		default:
		}

		elements, queryErr := query()
		if queryErr != nil {
			c.recordFailure(name, queryErr)

			return
		}

		c.add(elements)

		c.logger.Debug("Collected elements",
			zap.String("source", name),
			zap.Int("count", len(elements)))
	})
}

// add appends a source's elements.
func (c *elementCollector) add(elements []*element.Element) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.elements = append(c.elements, elements...)
}

// recordFailure keeps the first source failure, which fails the collection.
func (c *elementCollector) recordFailure(name string, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.firstError == nil {
		c.firstError = derrors.Wrap(
			err,
			derrors.CodeAccessibilityFailed,
			"failed to get elements from "+name,
		)
	}
}

// recordWindowsFailure keeps a window scan failure without failing the
// collection. See windowsError.
func (c *elementCollector) recordWindowsFailure(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.windowsError == nil {
		c.windowsError = err
	}
}

// await blocks until every source finishes or ctx ends.
func (c *elementCollector) await(ctx context.Context) error {
	done := make(chan struct{})

	go func() {
		c.wait.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		// Keeps timeout apart from cancel. A timeout means a slow backend.
		return derrors.WrapContextCanceled(ctx, "element collection")
	}
}

// windowScan reads the frontmost window and popovers in parallel.
type windowScan struct {
	wait sync.WaitGroup
	mu   sync.Mutex

	// sem caps concurrent window reads.
	sem chan struct{}

	elements []*element.Element

	// firstError is reported only if no window yielded anything, so one bad
	// popover is ignored but a dead AT-SPI bus still shows.
	firstError error
}

// add appends one window's elements.
func (s *windowScan) add(elements []*element.Element) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.elements = append(s.elements, elements...)
}

// recordFailure keeps the first window failure.
func (s *windowScan) recordFailure(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.firstError == nil {
		s.firstError = err
	}
}

// collectWindowElements reads every window to scan. Scan failures go to the
// collector so they don't discard what other sources found.
func (a *Adapter) collectWindowElements(
	ctx context.Context,
	filter ports.ElementFilter,
	collector *elementCollector,
) ([]*element.Element, error) {
	windows, windowsErr := a.windowsToScan(ctx)
	if windowsErr != nil {
		return nil, windowsErr
	}

	scan := &windowScan{sem: make(chan struct{}, maxConcurrentWindows)}

	for _, window := range windows {
		scan.sem <- struct{}{}

		scan.wait.Add(1)

		go a.scanWindow(ctx, filter, scan, window)
	}

	scan.wait.Wait()

	if scan.firstError != nil {
		collector.recordWindowsFailure(scan.firstError)
	}

	return scan.elements, nil
}

// windowsToScan returns the frontmost window and its popovers, or just the
// frontmost window if that query is empty.
func (a *Adapter) windowsToScan(ctx context.Context) ([]ax.Window, error) {
	windows, windowsErr := a.client.FrontmostAndPopoverWindows(ctx)
	if windowsErr != nil {
		return nil, windowsErr
	}

	if len(windows) > 0 {
		return windows, nil
	}

	frontmost, frontmostErr := a.client.FrontmostWindow(ctx)
	if frontmostErr != nil {
		return nil, frontmostErr
	}

	return []ax.Window{frontmost}, nil
}

// scanWindow reads one window's clickable elements, releasing the handle.
func (a *Adapter) scanWindow(
	ctx context.Context,
	filter ports.ElementFilter,
	scan *windowScan,
	window ax.Window,
) {
	defer scan.wait.Done()
	defer func() { <-scan.sem }()
	defer window.Release()

	nodes, nodesErr := a.client.ClickableNodes(ctx, window, stringRoles(filter.Roles), 0,
		filter.ReadElementState)
	if nodesErr != nil {
		a.logger.Warn("Failed to collect clickable nodes from window", zap.Error(nodesErr))
		scan.recordFailure(nodesErr)

		return
	}

	elements, processErr := a.processClickableNodes(ctx, nodes, filter)
	if processErr != nil {
		a.logger.Warn("Failed to process clickable nodes from window", zap.Error(processErr))
		scan.recordFailure(processErr)

		return
	}

	scan.add(elements)
}

// supplementarySource is a surface outside the frontmost window.
type supplementarySource struct {
	name string

	// enabled is the filter flag for this surface.
	enabled bool

	// duringMissionControl marks a surface still visible under Mission
	// Control: the Dock and Mission Control itself.
	duringMissionControl bool

	collect func() []*element.Element
}

// supplementarySources lists the surfaces outside the frontmost window. They
// are macOS only and found by bundle ID, so the caller checks
// SupportsSupplementaryElements first.
//
// Mission Control windows count as Dock hints, as include_dock_hints promises,
// though WindowManager draws them.
func (a *Adapter) supplementarySources(
	ctx context.Context,
	filter ports.ElementFilter,
	missionControlActive bool,
) []supplementarySource {
	return []supplementarySource{
		{
			name:    "menubar",
			enabled: filter.IncludeMenubar,
			collect: func() []*element.Element { return a.addMenubarElements(ctx, nil, filter) },
		},
		{
			name:                 "dock",
			enabled:              filter.IncludeDock,
			duringMissionControl: true,
			collect:              func() []*element.Element { return a.addDockElements(ctx, nil) },
		},
		{
			name:                 "mission_control",
			enabled:              filter.IncludeDock && missionControlActive,
			duringMissionControl: true,
			collect:              func() []*element.Element { return a.addMissionControlElements(ctx) },
		},
		{
			name:    "notification_center",
			enabled: filter.IncludeNotificationCenter,
			collect: func() []*element.Element { return a.addNotificationCenterElements(ctx, nil) },
		},
		{
			name:    "stage_manager",
			enabled: filter.IncludeStageManager,
			collect: func() []*element.Element { return a.addStageManagerElements(ctx, nil) },
		},
		{
			name:    "pip",
			enabled: filter.IncludePIP,
			collect: func() []*element.Element { return a.addPIPElements(ctx, nil) },
		},
		{
			name:    "screen_capture",
			enabled: filter.IncludeScreenCapture,
			collect: func() []*element.Element { return a.addScreenCaptureElements(ctx, nil) },
		},
	}
}
