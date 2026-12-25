//go:build darwin

package native

import "github.com/y3owk1n/neru/v2/internal/adapter/accessibility/native/darwin"

// These aliases and forwards bind the shell in client.go and query.go to this
// platform.
type (
	// Element is this platform's accessibility element.
	Element = darwin.Element
	// ElementInfo is this platform's element attribute bundle.
	ElementInfo = darwin.ElementInfo
	// TreeNode is this platform's tree node.
	TreeNode = darwin.TreeNode
	// TreeOptions is this platform's tree-walk options.
	TreeOptions = darwin.TreeOptions
)

// The platform functions the client shell calls.
var (
	ApplicationByBundleID         = darwin.ApplicationByBundleID
	BuildTree                     = darwin.BuildTree
	CheckAccessibilityPermissions = darwin.CheckAccessibilityPermissions
	ClickableRoles                = darwin.ClickableRoles
	DefaultTreeOptions            = darwin.DefaultTreeOptions
	FocusedApplication            = darwin.FocusedApplication
	FrontmostAndPopoverWindows    = darwin.FrontmostAndPopoverWindows
	FrontmostWindow               = darwin.FrontmostWindow
	IsMissionControlActive        = darwin.IsMissionControlActive
	PrimeApplication              = darwin.PrimeApplication
	SetClickableRoles             = darwin.SetClickableRoles
)

// Bound here so the shell's call sites keep these names.
var (
	supportsSupplementaryElements = darwin.SupportsSupplementaryElements
	ReleaseTreeExcept             = darwin.ReleaseTreeExcept
)

// MissionControlClickableElements is the platform's Mission Control collector.
var MissionControlClickableElements = darwin.MissionControlClickableElements
