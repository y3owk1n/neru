package modecmd

import "github.com/y3owk1n/neru/v2/internal/domain"

// Activation is the typed intent to enter a mode: the mode plus every flag
// given. Parsing and the CLI both produce one.
//
// Flags are pointers or slices so "not given" (keep the config value) differs
// from the zero value. Presence only flags like --toggle are nil or true, and a
// false one means the same as nil.
type Activation struct {
	// Mode is the mode being entered. It decides which flags are accepted.
	Mode domain.Mode

	// Name is the declared mode a custom activation enters, the "window" in
	// "mode window". Empty for built-in modes and required for custom ones.
	Name string

	// Action is the mouse action to perform on the selection. Commas chain
	// several, as in a double click.
	Action *string

	// Modifier lists the modifier keys held while the action fires.
	Modifier *string

	// OnExit is the sequence to run once the action is done. Nil keeps the
	// steps a previous activation stored, which repeat needs. Non-nil replaces
	// them, so empty clears them.
	OnExit []string

	// Repeat reactivates the mode after the action, for repeated clicks.
	Repeat *bool

	// Toggle exits to idle when the mode is already active.
	Toggle *bool

	// Search opens the search input as the mode activates.
	Search *bool

	// HideOnEmptySearch hides every hint while the search query is empty.
	HideOnEmptySearch *bool

	// ConfirmOnLabel confirms a search once a label typed after it leaves one
	// match.
	ConfirmOnLabel *bool

	// ExitOnUnmatched exits the mode when a key matches no hint.
	ExitOnUnmatched *bool

	// SplitWord splits detected text into word regions.
	SplitWord *bool

	// CursorFollowSelection makes the real cursor follow the selection when
	// true and hold still when false.
	CursorFollowSelection *bool

	// NoSubgrid completes a grid selection at the cell's center as soon as
	// its label is typed, without opening the subgrid.
	NoSubgrid *bool

	// ZoomToDepth zooms recursive grid straight to a depth.
	ZoomToDepth *int

	// FilterRoles keeps only the elements with these accessibility roles.
	FilterRoles []string

	// FilterTextContains keeps only the elements whose text contains one of
	// these.
	FilterTextContains []string

	// Strategy chooses how elements are detected.
	Strategy *string

	// StrategyCycle holds --strategy when it names several values, in order.
	// Strategy starts at the first, and the mode handler moves it to the next
	// when the mode is already open.
	StrategyCycle []string

	// CaptureScope chooses the region the capture strategies scan.
	CaptureScope *string

	// CaptureScopeCycle is the same list for --capture-scope.
	CaptureScopeCycle []string

	// LabelDirection chooses how hint labels are enumerated.
	LabelDirection *string

	// Targets are fixed places for hints mode to label. Nil means scan.
	Targets []Target
}
