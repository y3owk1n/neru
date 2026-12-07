package client

// SnapData is the payload of `neru action snap`. X and Y are the landing
// point, in `neru action move_mouse` coordinates. Role is the native role as
// --role takes it (ax:AXButton). Source is the --strategy that found the
// element. Bounds is the whole element and can reach past the searched region.
type SnapData struct {
	X      int        `json:"x"`
	Y      int        `json:"y"`
	Role   string     `json:"role"`
	Source string     `json:"source"`
	Bounds SnapBounds `json:"bounds"`
}

// SnapBounds is the extent of the element a snap landed on.
type SnapBounds struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}
