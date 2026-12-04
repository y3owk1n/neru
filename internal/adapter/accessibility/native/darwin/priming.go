//go:build darwin

package darwin

import (
	"context"
	"time"

	"go.uber.org/zap"
)

// macOS slot for AccessibilityPort.PrimeApplication. Electron, Chromium and
// Gecko apps build their accessibility tree asynchronously, so the first hints
// activation after focusing such an app would otherwise find nothing. Some,
// such as Thunderbird, build it only after a client walks the tree from the
// application element while their window has content. A hint scan does not
// make that walk. This file repeats the walk until the tree is ready. It does
// not enable accessibility.
const (
	primingRetryCount = 10
	primingRetryDelay = 100 * time.Millisecond
	maxPrimingDepth   = 10
	// maxPrimingNodes caps how many elements one walk takes from the
	// application. A tree with this many elements has been built, whatever
	// roles it holds, so reaching the cap counts as ready.
	maxPrimingNodes = 2000
)

// readyRoles are the AX roles whose presence means the Chromium/Gecko
// accessibility tree has been built. They are native macOS role names, since
// this file is the only place that inspects the tree, and it only runs on darwin.
var readyRoles = map[string]struct{}{
	"AXWebArea":    {},
	"AXScrollArea": {},
}

// menuRoles are the AX roles this walk must not descend into. Reading
// kAXChildrenAttribute on a menu bar item is what makes AppKit build and
// display the menu behind it, so walking them does not observe the
// application but operates it. For a status-bar app such as a clipboard
// manager, priming pops the menu open on the user's screen.
//
// The walk roots at the application element, which is what puts AXMenuBar in
// reach in the first place. AXMenu and AXMenuItem are here because an already
// open menu can also hang off a window. Nothing is lost by stopping, since a
// readyRole is web content, and web content never lives inside a menu.
var menuRoles = map[string]struct{}{
	"AXMenuBar":     {},
	"AXMenuBarItem": {},
	"AXMenu":        {},
	"AXMenuItem":    {},
}

// PrimeApplication warms an application's accessibility tree so the first hint
// scan does not pay for a cold one. It reports whether the tree became ready,
// and gives up as soon as ctx is done.
//
// For a recognized web engine, ready means a readyRole appeared. For any other
// bundle, a walk that reads a window's children is enough. Such a bundle may
// be an engine that DetectBundleType misses, and that engine needs the walk.
// An AppKit app with no scroll areas never shows a readyRole, so waiting for
// one would run every retry on each focus change.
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
// readyRole or reached the node budget. With windowIsReady, a walk that finishes after
// reading a window's children also counts as ready.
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
	// The children graph is not always a tree. An application can list an
	// element under more than one parent, or under its own descendant. A hash
	// collision only skips an element, and the next poll walks again.
	visited := make(map[uint64]struct{})
	taken := 0
	sawWindow := false

	// Children() hands over retained AXUIElementRefs. Release everything this
	// walk enqueues, but not the caller-owned root.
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

		// The walk inspects only the role. Info() reads twelve more attributes
		// for every element.
		role, err := cur.el.Attribute("AXRole")
		if err != nil {
			releaseVisited(cur.el)

			continue
		}

		// Stop before the menu subtree rather than after, because asking for its
		// children is itself the side effect.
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
