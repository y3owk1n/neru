package accessibility

import (
	"context"
	"sync"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/domain/element"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

const (
	// dockTreeDepth limits the walk of the flat dock tree.
	dockTreeDepth = 5
	// stageManagerTreeDepth limits the walk of the WindowManager app.
	stageManagerTreeDepth = 4
	// missionControlTreeDepth is deep enough for the Spaces bar desktop buttons
	// in the WindowManager tree, one level below Stage Manager's deepest item.
	missionControlTreeDepth = 5
	// flatAppTreeDepth limits the walk of small apps like PIP and screen capture.
	flatAppTreeDepth = 3
	// menubarTreeDepth is three levels (menu bar, bar item, menu item).
	menubarTreeDepth = 3
)

// addMenubarElements adds the menu bar's elements, then each configured
// additional menu bar target's, read with the clickable roles plus
// AXMenuBarItem and AXMenu.
func (a *Adapter) addMenubarElements(
	ctx context.Context,
	elements []*element.Element,
	filter ports.ElementFilter,
) []*element.Element {
	// Roles for additional targets, plus AXMenuBarItem and AXMenu.
	originalRoles := a.client.ClickableRoles()
	menubarRoles := make([]string, len(originalRoles)+2) //nolint:mnd
	copy(menubarRoles, originalRoles)
	menubarRoles[len(originalRoles)] = string(element.RoleMenuBarItem)
	menubarRoles[len(originalRoles)+1] = string(element.RoleMenu)

	var (
		waitGroup     sync.WaitGroup
		resultsMutex  sync.Mutex
		extraElements []*element.Element
	)

	collectAdditionalTarget := func(bundleID string) {
		defer waitGroup.Done()

		additional, err := a.client.ClickableElementsFromBundleID(
			ctx,
			bundleID,
			menubarRoles,
			0,
		)
		if err != nil {
			a.logger.Warn("Failed to get additional menubar elements",
				zap.String("bundle_id", bundleID),
				zap.Error(err))

			return
		}

		localElements := a.filterElements(additional, filter)

		resultsMutex.Lock()

		extraElements = append(extraElements, localElements...)
		resultsMutex.Unlock()

		a.logger.Debug("Included additional menubar elements",
			zap.String("bundle_id", bundleID),
			zap.Int("count", len(localElements)))
	}

	// Each target is its own process, so read them alongside the focused app's
	// menu bar.
	for _, bundleID := range filter.AdditionalMenubarTargets {
		waitGroup.Add(1)

		go collectAdditionalTarget(bundleID)
	}

	menubarElements, menubarElementsErr := a.client.MenuBarClickableElements(ctx, menubarTreeDepth)
	if menubarElementsErr != nil {
		a.logger.Warn("Failed to get menubar elements", zap.Error(menubarElementsErr))
	} else {
		elements = append(elements, a.filterElements(menubarElements, filter)...)

		a.logger.Debug("Included menubar elements", zap.Int("count", len(menubarElements)))
	}

	waitGroup.Wait()

	return append(elements, extraElements...)
}

// addDockElements adds the dock's elements, read with the clickable roles plus
// AXDockItem.
func (a *Adapter) addDockElements(
	ctx context.Context,
	elements []*element.Element,
) []*element.Element {
	const dockBundleID = "com.apple.dock"

	// Clickable roles plus AXDockItem.
	originalRoles := a.client.ClickableRoles()
	dockRoles := make([]string, len(originalRoles)+1)
	copy(dockRoles, originalRoles)
	dockRoles[len(originalRoles)] = string(element.RoleDockItem)

	dockApp, dockAppErr := a.client.ApplicationByBundleID(ctx, dockBundleID)
	if dockAppErr != nil || dockApp == nil {
		a.logger.Warn("Dock application not found", zap.Error(dockAppErr))

		return elements
	}
	defer dockApp.Release()

	// Guard against a stale menu item in place of the app.
	appInfo, appInfoErr := dockApp.Info()
	if appInfoErr != nil {
		a.logger.Warn("Failed to get dock application info", zap.Error(appInfoErr))

		return elements
	}

	if appInfo.Role != string(element.RoleApplication) {
		a.logger.Warn("Got incorrect element for dock, expected AXApplication",
			zap.String("actual_role", appInfo.Role))

		return elements
	}

	dockElements, dockElementsErr := a.client.ClickableNodes(
		ctx,
		dockApp,
		dockRoles,
		dockTreeDepth,
		false,
	)
	if dockElementsErr != nil {
		a.logger.Warn("Failed to get dock elements", zap.Error(dockElementsErr))

		return elements
	}

	elements = append(elements, dockElements...)

	a.logger.Debug("Included dock elements", zap.Int("count", len(dockElements)))

	return elements
}

// addNotificationCenterElements adds notification center clickable elements.
func (a *Adapter) addNotificationCenterElements(
	ctx context.Context,
	elements []*element.Element,
) []*element.Element {
	const ncBundleID = "com.apple.notificationcenterui"

	// Many notification elements are AXGroup.
	originalRoles := a.client.ClickableRoles()
	ncRoles := make([]string, len(originalRoles)+1)
	copy(ncRoles, originalRoles)
	ncRoles[len(originalRoles)] = string(element.RoleGroup)

	ncElements, ncElementsErr := a.client.ClickableElementsFromBundleID(
		ctx,
		ncBundleID,
		ncRoles,
		0,
	)
	if ncElementsErr != nil {
		a.logger.Warn("Failed to get notification center elements", zap.Error(ncElementsErr))

		return elements
	}

	elements = append(elements, ncElements...)

	a.logger.Debug("Included notification center elements", zap.Int("count", len(ncElements)))

	return elements
}

// addStageManagerElements adds Stage Manager's elements.
func (a *Adapter) addStageManagerElements(
	ctx context.Context,
	elements []*element.Element,
) []*element.Element {
	const wmBundleID = "com.apple.WindowManager"

	wmApp, wmAppErr := a.client.ApplicationByBundleID(ctx, wmBundleID)
	if wmAppErr != nil || wmApp == nil {
		a.logger.Warn("Window manager application not found", zap.Error(wmAppErr))

		return elements
	}
	defer wmApp.Release()

	// Guard against a stale menu item in place of the app.
	appInfo, appInfoErr := wmApp.Info()
	if appInfoErr != nil {
		a.logger.Warn("Failed to get window manager application info", zap.Error(appInfoErr))

		return elements
	}

	if appInfo.Role != string(element.RoleApplication) {
		a.logger.Warn("Got incorrect element for window manager, expected AXApplication",
			zap.String("actual_role", appInfo.Role))

		return elements
	}

	wmElements, wmElementsErr := a.client.ClickableNodes(
		ctx,
		wmApp,
		nil,
		stageManagerTreeDepth,
		false,
	)
	if wmElementsErr != nil {
		a.logger.Warn("Failed to get window manager elements", zap.Error(wmElementsErr))

		return elements
	}

	elements = append(elements, wmElements...)

	a.logger.Debug("Included window manager elements", zap.Int("count", len(wmElements)))

	return elements
}

// addPIPElements adds macOS Picture in Picture controls from PIPAgent.
func (a *Adapter) addPIPElements(
	ctx context.Context,
	elements []*element.Element,
) []*element.Element {
	const pipBundleID = "com.apple.PIPAgent"

	pipElements, pipElementsErr := a.client.ClickableElementsFromBundleID(
		ctx,
		pipBundleID,
		nil,
		flatAppTreeDepth,
	)
	if pipElementsErr != nil {
		a.logger.Warn("Failed to get Picture in Picture elements", zap.Error(pipElementsErr))

		return elements
	}

	elements = append(elements, pipElements...)

	a.logger.Debug("Included Picture in Picture elements", zap.Int("count", len(pipElements)))

	return elements
}

// addScreenCaptureElements adds the screenshot toolbar's elements.
func (a *Adapter) addScreenCaptureElements(
	ctx context.Context,
	elements []*element.Element,
) []*element.Element {
	const screenCaptureBundleID = "com.apple.screencaptureui"

	screenCaptureElements, screenCaptureElementsErr := a.client.ClickableElementsFromBundleID(
		ctx,
		screenCaptureBundleID,
		nil,
		flatAppTreeDepth,
	)
	if screenCaptureElementsErr != nil {
		a.logger.Warn("Failed to get Screen Capture elements", zap.Error(screenCaptureElementsErr))

		return elements
	}

	elements = append(elements, screenCaptureElements...)

	a.logger.Debug("Included Screen Capture elements", zap.Int("count", len(screenCaptureElements)))

	return elements
}

// addMissionControlElements adds the current desktop's windows and, when
// expanded, the Spaces bar.
func (a *Adapter) addMissionControlElements(ctx context.Context) []*element.Element {
	elements, elementsErr := a.client.MissionControlClickableNodes(ctx, missionControlTreeDepth)
	if elementsErr != nil {
		a.logger.Warn("Failed to get Mission Control elements", zap.Error(elementsErr))

		return nil
	}

	a.logger.Debug("Included Mission Control elements", zap.Int("count", len(elements)))

	return elements
}
