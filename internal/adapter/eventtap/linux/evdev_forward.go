//go:build linux

package linux

// evdevKeyCodeCount is KEY_CNT, one past the highest evdev key code.
const evdevKeyCodeCount = 0x300

// evdevBitsPerWord is the word width of an EVIOCGKEY key bitmap.
const evdevBitsPerWord = 64

// forwardRule decides per key event whether the proxy forwards it to the
// compositor. A release is forwarded exactly when its press was, so a mode can
// start under a held chord without stuck keys (#1087). Counts are per code
// across keyboards. Only the run goroutine calls it.
type forwardRule struct {
	down [evdevKeyCodeCount]uint8
}

// seed counts code as forwarded and down after forwardWithheld re-emitted the
// press, so its release is owed.
func (r *forwardRule) seed(code uint16) {
	r.add(code)
}

// press decides a key down. withhold means a consumer wants it. A key already
// forwarded and down on another keyboard is forwarded anyway, since its
// release will be.
func (r *forwardRule) press(code uint16, withhold bool) bool {
	if withhold && !r.isDown(code) {
		return false
	}

	r.add(code)

	return true
}

// repeat decides a kernel repeat, which follows the press.
func (r *forwardRule) repeat(code uint16) bool {
	return r.isDown(code)
}

// release decides a key up. Forwarded when the press was, and only for the
// last keyboard holding it.
func (r *forwardRule) release(code uint16) bool {
	if !r.isDown(code) {
		return false
	}

	r.down[code]--

	return r.down[code] == 0
}

func (r *forwardRule) isDown(code uint16) bool {
	return int(code) < evdevKeyCodeCount && r.down[code] > 0
}

func (r *forwardRule) add(code uint16) {
	if int(code) < evdevKeyCodeCount && r.down[code] < ^uint8(0) {
		r.down[code]++
	}
}
