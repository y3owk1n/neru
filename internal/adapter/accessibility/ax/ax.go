package ax

import (
	"context"

	"github.com/y3owk1n/neru/v2/internal/domain/element"
)

// Element is a generic accessibility element.
type Element interface {
	Release()
}

// Window is a window element.
type Window interface {
	Element
	Role() string
}

// Client is the interface for accessibility operations.
type Client interface {
	// Window and App operations
	FrontmostWindow(ctx context.Context) (Window, error)
	FrontmostAndPopoverWindows(ctx context.Context) ([]Window, error)
	FocusedApplication(ctx context.Context) (App, error)
	ApplicationByBundleID(ctx context.Context, bundleID string) (App, error)
	// ClickableNodes returns the clickable elements under root. readState asks
	// for each element's identifier and focused state (see
	// ports.ElementFilter.ReadElementState). These methods release every native
	// handle before they return and drop elements with no area.
	ClickableNodes(
		ctx context.Context,
		root Element,
		roles []string,
		maxDepth int,
		readState bool,
	) ([]*element.Element, error)
	MenuBarClickableElements(ctx context.Context, maxDepth int) ([]*element.Element, error)
	// MissionControlClickableNodes returns the hintable nodes Mission Control
	// shows: the current desktop's windows, and the Spaces bar while expanded.
	// CodeNotSupported off macOS.
	MissionControlClickableNodes(ctx context.Context, maxDepth int) ([]*element.Element, error)
	ClickableElementsFromBundleID(
		ctx context.Context,
		bundleID string,
		roles []string,
		maxDepth int,
	) ([]*element.Element, error)

	// System
	CheckPermissions() bool
	SetClickableRoles(roles []string)
	ClickableRoles() []string
	IsMissionControlActive() bool
	// SupportsSupplementaryElements reports whether the macOS surfaces hints
	// also scan exist (Dock, menu bar, Notification Center, Stage Manager,
	// Picture-in-Picture, screen-capture UI). False on Linux and Windows.
	SupportsSupplementaryElements() bool

	// Close releases the client's resources, such as D-Bus connections or
	// AT-SPI accessibility status.
	Close() error
}

// AppInfo contains information about an application.
type AppInfo struct {
	Role  string
	Title string
}

// App is an application element.
type App interface {
	Element
	BundleIdentifier() string
	Info() (*AppInfo, error)
}
