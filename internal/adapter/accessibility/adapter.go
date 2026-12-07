package accessibility

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/accessibility/ax"
	"github.com/y3owk1n/neru/internal/adapter/accessibility/native"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/element"
	"github.com/y3owk1n/neru/internal/ports"
)

const (
	// TypicalElementCount is the initial slice capacity for elements.
	TypicalElementCount = 50

	// ConcurrentProcessingThreshold is the node count above which conversion runs in parallel.
	ConcurrentProcessingThreshold = 100

	// EstimatedFilteringRatio sizes the result as nodes divided by this.
	EstimatedFilteringRatio = 2

	// contextCheckInterval is how many nodes go by between ctx checks.
	contextCheckInterval = 100

	// maxConcurrentWorkers caps node conversion workers.
	maxConcurrentWorkers = 8

	// maxConcurrentWindows caps per-window goroutines when many windows are
	// open.
	maxConcurrentWindows = 4

	// slowCollectionThreshold is when a collection gets a warning. Past it the
	// delay before hints appear is noticeable.
	slowCollectionThreshold = 2 * time.Second
)

// elementSlicePool holds scratch element slices.
var elementSlicePool = sync.Pool{
	New: func() any {
		s := make([]*element.Element, 0, TypicalElementCount)

		return &s
	},
}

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

// processClickableNodes converts and filters clickable nodes to domain elements.
func (a *Adapter) processClickableNodes(
	ctx context.Context,
	clickableNodes []ax.Node,
	filter ports.ElementFilter,
) ([]*element.Element, error) {
	elementsPtr, ok := elementSlicePool.Get().(*[]*element.Element)
	if !ok {
		s := make([]*element.Element, 0, TypicalElementCount)
		elementsPtr = &s
	}

	elements := (*elementsPtr)[:0]
	defer func() {
		for i := range elements {
			elements[i] = nil
		}

		elementSlicePool.Put(elementsPtr)
	}()

	processStart := time.Now()
	failed := 0

	defer func() {
		// All nodes failing looks like an empty window, so warn. Partial
		// failures stay at debug.
		if failed > 0 && failed == len(clickableNodes) {
			a.logger.Warn("Every clickable element failed to convert",
				zap.Int("node_count", len(clickableNodes)))
		}

		a.logger.Debug("Processed clickable nodes",
			zap.Duration("elapsed", time.Since(processStart)),
			zap.Int("node_count", len(clickableNodes)),
			zap.Int("failed", failed),
		)
	}()

	if len(clickableNodes) > ConcurrentProcessingThreshold {
		var concurrentElements []*element.Element

		var err error

		concurrentElements, failed, err = a.processClickableNodesConcurrent(
			ctx,
			clickableNodes,
			filter,
		)

		return concurrentElements, err
	}

	for index, node := range clickableNodes {
		if index%contextCheckInterval == 0 {
			err := a.checkContext(ctx)
			if err != nil {
				// Release remaining nodes that won't be processed.
				for _, remaining := range clickableNodes[index:] {
					remaining.Release()
				}

				return nil, err
			}
		}

		elem, err := a.convertToDomainElement(node)

		// The domain element is a value copy, so release the native ref now.
		node.Release()

		if err != nil {
			failed++

			continue
		}

		if a.MatchesFilter(elem, filter) {
			elements = append(elements, elem)
		}
	}

	result := make([]*element.Element, len(elements))
	copy(result, elements)

	return result, nil
}

// processClickableNodesConcurrent processes nodes in parallel using a worker
// pool. It also returns how many nodes failed to convert.
func (a *Adapter) processClickableNodesConcurrent(
	ctx context.Context,
	nodes []ax.Node,
	filter ports.ElementFilter,
) ([]*element.Element, int, error) {
	numWorkers := min(
		runtime.GOMAXPROCS(0),
		maxConcurrentWorkers)

	chunkSize := (len(nodes) + numWorkers - 1) / numWorkers

	type result struct {
		elements []*element.Element
		failed   int
	}

	results := make(chan result, numWorkers)

	var waitGroup sync.WaitGroup

	for i := range numWorkers {
		start := i * chunkSize

		end := start + chunkSize
		if start >= len(nodes) {
			break
		}

		if end > len(nodes) {
			end = len(nodes)
		}

		waitGroup.Add(1)

		go func(chunk []ax.Node) {
			defer waitGroup.Done()

			localElements := make([]*element.Element, 0, len(chunk))
			failed := 0

			for idx, node := range chunk {
				if idx%contextCheckInterval == 0 && ctx.Err() != nil {
					// Release remaining nodes in this chunk that won't be processed.
					for _, remaining := range chunk[idx:] {
						remaining.Release()
					}

					return
				}

				elem, err := a.convertToDomainElement(node)

				// Release the native ref, converted or not.
				node.Release()

				if err != nil {
					failed++

					continue
				}

				if a.MatchesFilter(elem, filter) {
					localElements = append(localElements, elem)
				}
			}

			results <- result{elements: localElements, failed: failed}
		}(nodes[start:end])
	}

	go func() {
		waitGroup.Wait()
		close(results)
	}()

	allElements := make([]*element.Element, 0, len(nodes)/EstimatedFilteringRatio)
	failed := 0

	for res := range results {
		allElements = append(allElements, res.elements...)
		failed += res.failed
	}

	if ctx.Err() != nil {
		return nil, failed, ctx.Err()
	}

	return allElements, failed, nil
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
