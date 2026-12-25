package overlay

import (
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
)

// Aliases for the manager package vocabulary, which lives there so backends
// don't import this package. The app layer keeps using overlay.Mode and friends.
type (
	// ManagerInterface is the overlay window management contract.
	ManagerInterface = manager.Interface
	// Mode is the overlay's current mode.
	Mode = manager.Mode
	// StateChange reports a mode transition.
	StateChange = manager.StateChange
	// MonitorSelectStyle styles the monitor-select overlay.
	MonitorSelectStyle = manager.MonitorSelectStyle
	// PointerAppearance is the resolved virtual pointer look.
	PointerAppearance = manager.PointerAppearance
	// MonitorSelectTarget is one labeled monitor.
	MonitorSelectTarget = manager.MonitorSelectTarget
	// MonitorSelector is implemented by backends that draw the monitor picker.
	MonitorSelector = manager.MonitorSelector
	// CapabilityReporter reports a manager's runtime support state.
	CapabilityReporter = manager.CapabilityReporter
	// HeadlessReporter declares a manager that has no surface to render on.
	HeadlessReporter = manager.HeadlessReporter
	// VimDrawer is implemented by backends that draw the vim surface.
	VimDrawer = manager.VimDrawer
	// VimStyle styles the vim surface.
	VimStyle = manager.VimStyle
	// VimBadge styles a box vim draws over the text.
	VimBadge = manager.VimBadge
	// VimScene is a vim frame in screen-local space.
	VimScene = manager.VimScene
	// VimLabel is a jump label in screen-local space.
	VimLabel = manager.VimLabel
	// VimModeKind is how the vim status bar's mode chip draws.
	VimModeKind = manager.VimModeKind
)

// Overlay modes.
const (
	ModeIdle          = manager.ModeIdle
	ModeHints         = manager.ModeHints
	ModeGrid          = manager.ModeGrid
	ModeScroll        = manager.ModeScroll
	ModeRecursiveGrid = manager.ModeRecursiveGrid
	ModeBisect        = manager.ModeBisect
	ModeMonitorSelect = manager.ModeMonitorSelect
	ModeVim           = manager.ModeVim
)
