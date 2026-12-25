//go:build windows

package native

import "github.com/y3owk1n/neru/v2/internal/adapter/accessibility/native/windows"

// These aliases and forwards bind the shell in client.go and query.go to this
// platform.
type (
	// Element is this platform's accessibility element.
	Element = windows.Element
	// ElementInfo is this platform's element attribute bundle.
	ElementInfo = windows.ElementInfo
	// TreeNode is this platform's tree node.
	TreeNode = windows.TreeNode
	// TreeOptions is this platform's tree-walk options.
	TreeOptions = windows.TreeOptions
)

// The platform functions the client shell calls.
var (
	ApplicationByBundleID         = windows.ApplicationByBundleID
	BuildTree                     = windows.BuildTree
	CheckAccessibilityPermissions = windows.CheckAccessibilityPermissions
	ClickableRoles                = windows.ClickableRoles
	DefaultTreeOptions            = windows.DefaultTreeOptions
	FocusedApplication            = windows.FocusedApplication
	FrontmostAndPopoverWindows    = windows.FrontmostAndPopoverWindows
	FrontmostWindow               = windows.FrontmostWindow
	IsMissionControlActive        = windows.IsMissionControlActive
	SetClickableRoles             = windows.SetClickableRoles
)

// Bound here so the shell's call sites keep these names.
var (
	ReleaseTreeExcept = windows.ReleaseTreeExcept
)

// MissionControlClickableElements is the platform's Mission Control collector.
var MissionControlClickableElements = windows.MissionControlClickableElements
