//go:build linux && !cgo

package linux

// SetKeyboardLayout can only accept "" without cgo.
func (et *EventTap) SetKeyboardLayout(layoutID string) bool {
	return layoutID == ""
}

// ListKeyboardLayouts returns nothing without cgo.
func ListKeyboardLayouts() KeyboardLayouts {
	return KeyboardLayouts{}
}
