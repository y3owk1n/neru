package client

// DisplayData is one display from `neru query displays`, in `neru action
// move_mouse` coordinates.
type DisplayData struct {
	Name   string  `json:"name"`
	X      int     `json:"x"`
	Y      int     `json:"y"`
	Width  int     `json:"width"`
	Height int     `json:"height"`
	Scale  float64 `json:"scale"`
}

// DisplaysData is the payload of `neru query displays`, in platform order.
type DisplaysData struct {
	Displays []DisplayData `json:"displays"`
}

// CursorData is the payload of `neru query cursor`. Display and DisplayIndex
// name the display under the cursor, or are null if none. The index tells
// apart displays that share a name.
type CursorData struct {
	X            int     `json:"x"`
	Y            int     `json:"y"`
	Display      *string `json:"display"`
	DisplayIndex *int    `json:"display_index"` //nolint:tagliatelle // snake_case like the status keys.
}

// WindowData is the payload of `neru query window`, in `neru action
// move_mouse` coordinates. Null when no window has focus.
type WindowData struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// AppData is the payload of `neru query app`.
type AppData struct {
	// BundleID is what `bundle_id` matches in per-app config.
	BundleID string `json:"bundle_id"` //nolint:tagliatelle // snake_case like the status keys.
}

// HintData is one element from `neru query hints`. Label is what `neru hints`
// with the same flags would draw now, valid only until the screen changes.
// --text matches Title, Description and Value. Role is the native role as
// --role takes it (ax:AXButton). Source is the --strategy that found it.
// Identifier and Focused are set only when Source is axtree.
type HintData struct {
	Label       string `json:"label"`
	Role        string `json:"role"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Value       string `json:"value"`
	Source      string `json:"source"`
	Identifier  string `json:"identifier"`
	Focused     bool   `json:"focused"`
	X           int    `json:"x"`
	Y           int    `json:"y"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
}

// HintsData is the payload of `neru query hints`.
type HintsData struct {
	Hints []HintData `json:"hints"`
}
