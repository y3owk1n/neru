//go:build darwin

package darwin

import (
	"context"
	"time"

	"go.uber.org/zap"
)

// macOS slot for AccessibilityPort.PrimeApplication. Electron, Chromium and
// Gecko build their AX tree lazily, and some (Thunderbird) only once a client
// walks it from the app element. This file repeats that walk until the tree is
// ready, so the first hint scan finds something.
const (
	primingRetryCount = 10
	primingRetryDelay = 100 * time.Millisecond
	maxPrimingDepth   = 10
	// maxPrimingNodes caps one walk. Reaching it counts as ready.
	maxPrimingNodes = 2000
)

// readyRoles are the AX roles whose presence means a Chromium or Gecko tree is
// built.
var readyRoles = map[string]struct{}{
	"AXWebArea":    {},
	"AXScrollArea": {},
}

// menuRoles are the AX roles the walk must not descend into. Reading a menu bar
// item's children makes AppKit open its menu, so priming a status bar app would
// pop its menu on screen. AXMenu and AXMenuItem cover menus already open off a
// window. Web content never lives in a menu, so nothing is lost.
var menuRoles = map[string]struct{}{
	"AXMenuBar":     {},
	"AXMenuBarItem": {},
	"AXMenu":        {},
	"AXMenuItem":    {},
}

// PrimeApplication warms an app's AX tree and reports whether it became ready.
// It gives up when ctx is done.
//
// For a known web engine, ready means a readyRole appeared. For other bundles,
// reading a window's children is enough, since an AppKit app with no scroll
// area never shows a readyRole and would burn every retry.
func PrimeApplication(ctx context.Context, bundleID string, logger *zap.Logger) bool {
	app := ApplicationByBundleID(bundleID)
	if app == nil {
		logger.Debug("Application not found for bundle ID", zap.String("bundle_id", bundleID))

		return false
	}
	defer app.Release()

	windowIsReady := DetectBundleType(bundleID) == ""

	return waitForAccessibility(ctx, app, windowIsReady, logger)
}

func waitForAccessibility(
	ctx context.Context,
	app *Element,
	windowIsReady bool,
	logger *zap.Logger,
) bool {
	for range primingRetryCount {
		if hasUsableAccessibilityTree(ctx, app, maxPrimingNodes, windowIsReady, logger) {
			return true
		}

		select {
		case <-ctx.Done():
			return false
		case <-time.After(primingRetryDelay):
		}
	}

	return false
}

// hasUsableAccessibilityTree walks the tree once and reports whether it found a
// readyRole or hit budget. With windowIsReady, reading a window's children also
// counts.
func hasUsableAccessibilityTree(
	ctx context.Context,
	root *Element,
	budget int,
	windowIsReady bool,
	logger *zap.Logger,
) bool {
	if root == nil {
		return false
	}

	type entry struct {
		el    *Element
		depth int
	}

	queue := []entry{{root, 0}}
	// Apps can list an element under several parents or its own descendant. A
	// hash collision only skips one element.
	visited := make(map[uint64]struct{})
	taken := 0
	sawWindow := false

	// Children() returns retained refs. Release all but the caller's root.
	releaseVisited := func(el *Element) {
		if el != root {
			el.Release()
		}
	}

	drainQueue := func() {
		for _, pending := range queue {
			if pending.el != nil {
				releaseVisited(pending.el)
			}
		}
	}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]

		if cur.el == nil {
			continue
		}

		if ctx.Err() != nil {
			releaseVisited(cur.el)
			drainQueue()

			return false
		}

		hash, hashErr := cur.el.Hash()
		if hashErr == nil {
			if _, seen := visited[hash]; seen {
				releaseVisited(cur.el)

				continue
			}

			visited[hash] = struct{}{}
		}

		// Read only the role. Info() reads twelve more attributes.
		role, err := cur.el.Attribute("AXRole")
		if err != nil {
			releaseVisited(cur.el)

			continue
		}

		// Stop before reading a menu's children. That read opens the menu.
		if _, isMenu := menuRoles[role]; isMenu {
			releaseVisited(cur.el)

			continue
		}

		if _, ready := readyRoles[role]; ready {
			logger.Debug("Found usable accessibility tree", zap.String("role", role))
			releaseVisited(cur.el)
			drainQueue()

			return true
		}

		if cur.depth >= maxPrimingDepth {
			releaseVisited(cur.el)

			continue
		}

		children, childrenErr := cur.el.Children(role)
		releaseVisited(cur.el)

		if childrenErr != nil {
			continue
		}

		if role == "AXWindow" && len(children) > 0 {
			sawWindow = true
		}

		taken += len(children)
		if taken > budget {
			logger.Debug("Accessibility tree reached the priming node budget",
				zap.Int("budget", budget))
			ReleaseAll(children)
			drainQueue()

			return true
		}

		for _, child := range children {
			queue = append(queue, entry{child, cur.depth + 1})
		}
	}

	return windowIsReady && sawWindow
}
