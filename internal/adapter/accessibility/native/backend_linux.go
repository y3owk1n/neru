//go:build linux

package native

import "github.com/y3owk1n/neru/v2/internal/adapter/accessibility/native/linux"

// These aliases and forwards bind the shell in client.go and query.go to this
// platform.
type (
	// Element is this platform's accessibility element.
	Element = linux.Element
	// ElementInfo is this platform's element attribute bundle.
	ElementInfo = linux.ElementInfo
	// TreeNode is this platform's tree node.
	TreeNode = linux.TreeNode
	// TreeOptions is this platform's tree-walk options.
	TreeOptions = linux.TreeOptions
)

// The platform functions the client shell calls.
var (
	ApplicationByBundleID         = linux.ApplicationByBundleID
	BuildTree                     = linux.BuildTree
	CheckAccessibilityPermissions = linux.CheckAccessibilityPermissions
	ClickableRoles                = linux.ClickableRoles
	DefaultTreeOptions            = linux.DefaultTreeOptions
	FocusedApplication            = linux.FocusedApplication
	FrontmostAndPopoverWindows    = linux.FrontmostAndPopoverWindows
	FrontmostWindow               = linux.FrontmostWindow
	IsMissionControlActive        = linux.IsMissionControlActive
	SetClickableRoles             = linux.SetClickableRoles
)

// Bound here so the shell's call sites keep these names.
var (
	ReleaseTreeExcept = linux.ReleaseTreeExcept
)

// MissionControlClickableElements is the platform's Mission Control collector.
var MissionControlClickableElements = linux.MissionControlClickableElements
