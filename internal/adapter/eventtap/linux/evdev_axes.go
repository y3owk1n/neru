//go:build linux

package linux

// Position axes mark a touchpad or tablet. Grabbing a keyboard with a built-in
// trackpad would swallow its touches. Other absolute axes don't count, so a
// keyboard with an ABS_VOLUME knob is still a keyboard.
const (
	evdevAbsX           = 0x00
	evdevAbsY           = 0x01
	evdevAbsMtSlot      = 0x2f
	evdevAbsMtPositionX = 0x35
	evdevAbsMtPositionY = 0x36
)

// evdevPointerAxes masks those axes in the EVIOCGBIT(EV_ABS) bitmap, one word
// since ABS_CNT is 64.
const evdevPointerAxes uint64 = 1<<evdevAbsX | 1<<evdevAbsY | 1<<evdevAbsMtSlot |
	1<<evdevAbsMtPositionX | 1<<evdevAbsMtPositionY

// hasPointerAxes reports whether an EVIOCGBIT(EV_ABS) bitmap has a position
// axis.
func hasPointerAxes(bits uint64) bool { return bits&evdevPointerAxes != 0 }
