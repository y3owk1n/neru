package recursivegrid

import "image"

// SelectionCallbacks reports a recursive-grid selection moving and resolving.
// Both get the current selection point. Either may be nil.
//
// One struct so callers can't swap two identically typed funcs (#1346).
type SelectionCallbacks struct {
	// OnUpdate fires when the selection narrows or moves without resolving.
	// The overlay redraws on it.
	OnUpdate func(image.Point)
	// OnComplete fires once when the selection resolves, at the final depth or
	// on a zoom that runs out of divisions. Its point is the result.
	OnComplete func(image.Point)
}
