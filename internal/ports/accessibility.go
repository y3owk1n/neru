package ports

import (
	"context"
	"image"

	"github.com/y3owk1n/neru/internal/domain/element"
)

// AccessibilityPort wraps the platform accessibility API (AXUIElement on
// macOS, AT-SPI on Linux, UIA on Windows). Implementations live in
// internal/adapter/accessibility/.
type AccessibilityPort interface {
	// Health returns nil if the component is healthy, or an error if it is not.
	Health(ctx context.Context) error

	// ClickableElements retrieves all clickable UI elements matching the filter.
	ClickableElements(ctx context.Context, filter ElementFilter) ([]*element.Element, error)

	// UpdateClickableRoles replaces the set of roles treated as clickable.
	// Config reload calls it when hints.clickable_roles changes.
	//
	// roles are native role names (AXButton, push-button, ControlType.Button)
	// resolved by element.RoleVocabulary. Backends that don't filter by role
	// ignore them.
	UpdateClickableRoles(roles []string)

	// UpdateMissionControlDetection turns hints' Mission Control check on or
	// off. Config reload calls it when hints.detect_mission_control changes.
	// Backends with no Mission Control accept and ignore it.
	UpdateMissionControlDetection(enabled bool)

	// FocusedAppBundleID returns the focused app's platform identifier. A
	// bundle ID on macOS ("com.apple.Safari"), a desktop ID or executable name
	// on Linux, an AppUserModelID or executable path on Windows.
	FocusedAppBundleID(ctx context.Context) (string, error)

	// PrimeApplication reports whether bundleID has an accessibility tree to
	// hint against, waiting briefly for one. For macOS, where Electron,
	// Chromium and Gecko build their tree asynchronously. Other backends return
	// true at once, never CodeNotSupported. Safe to retry. Call off the event
	// tap thread.
	PrimeApplication(ctx context.Context, bundleID string) (bool, error)
}

// ElementFilter defines criteria for filtering UI elements.
type ElementFilter struct {
	// Roles specifies which accessibility roles to include.
	Roles []element.Role

	// SkipWindowElements collects only supplementary elements (menubar, dock,
	// NC, etc.). The vision strategy sets it, since it reads the frontmost
	// window with Vision Framework.
	SkipWindowElements bool

	// MinSize specifies the minimum element size to include.
	MinSize image.Point

	// ExcludeRoles specifies roles to exclude.
	ExcludeRoles []element.Role

	// IncludeMenubar includes menubar elements.
	IncludeMenubar bool

	// AdditionalMenubarTargets specifies additional bundle IDs to scan for menubar elements.
	AdditionalMenubarTargets []string

	// IncludeDock includes dock/taskbar elements.
	// On macOS this queries com.apple.dock.
	// Platform equivalents on Linux/Windows are not yet mapped.
	IncludeDock bool

	// IncludeNotificationCenter includes notification center elements.
	// On macOS this queries com.apple.notificationcenterui.
	// Platform equivalents on Linux/Windows are not yet mapped.
	IncludeNotificationCenter bool

	// IncludeStageManager includes stage manager / window manager elements.
	// On macOS this queries com.apple.WindowManager.
	// Platform equivalents on Linux/Windows are not yet mapped.
	IncludeStageManager bool

	// IncludePIP includes Picture in Picture controls.
	// On macOS this queries com.apple.PIPAgent.
	// Platform equivalents on Linux/Windows are not yet mapped.
	IncludePIP bool

	// IncludeScreenCapture includes screen capture controls.
	// On macOS this queries com.apple.screencaptureui.
	// Platform equivalents on Linux/Windows are not yet mapped.
	IncludeScreenCapture bool

	// TitleContains filters elements whose title contains this substring (case-insensitive).
	TitleContains string

	// DescriptionContains filters elements whose description contains this substring (case-insensitive).
	DescriptionContains string

	// ValueContains filters elements whose value contains this substring (case-insensitive).
	ValueContains string

	// ReadElementState reads each element's identifier and focused state, for
	// `neru query hints`. When false, Linux and Windows skip those reads and
	// report unfocused with no identifier.
	ReadElementState bool

	// TextContainsList holds extra text substrings, matched with OR. Put the
	// first string in TitleContains, DescriptionContains and ValueContains, and
	// the rest here.
	TextContainsList []string
}

// DefaultElementFilter returns a filter with sensible defaults.
func DefaultElementFilter() ElementFilter {
	return ElementFilter{
		MinSize:                   image.Point{X: 1, Y: 1},
		IncludeMenubar:            false,
		AdditionalMenubarTargets:  []string{},
		IncludeDock:               false,
		IncludeNotificationCenter: false,
		IncludeStageManager:       false,
		IncludePIP:                false,
		IncludeScreenCapture:      false,
	}
}
