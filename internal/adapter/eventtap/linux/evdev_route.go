//go:build linux

package linux

// The two button blocks in the key code space are BTN_MISC to KEY_OK and
// BTN_TRIGGER_HAPPY up. The proxy keyboard doesn't advertise them
// (neru_uinput_proxy_is_keyboard_code), or udev would class it as a pointer or
// joystick. They go to the pointer proxy.
const (
	evdevBtnMisc         uint16 = 0x100
	evdevBtnLeft         uint16 = 0x110
	evdevBtnTask         uint16 = 0x117
	evdevKeyOk           uint16 = 0x160
	evdevBtnTriggerHappy uint16 = 0x2c0
)

// isPointerButton reports whether a key code is a button, such as a mouse
// button from a remapper or combo receiver. Buttons skip the forward rule,
// hotkeys and modes, and go to the pointer proxy.
func isPointerButton(code uint16) bool {
	return (code >= evdevBtnMisc && code < evdevKeyOk) || code >= evdevBtnTriggerHappy
}

// isMouseButton reports whether the pointer proxy advertises a button,
// BTN_LEFT through BTN_TASK (neru_uinput_create_proxy_pointer). Others are
// dropped. Joystick buttons would make udev class the proxy as a joystick.
func isMouseButton(code uint16) bool {
	return code >= evdevBtnLeft && code <= evdevBtnTask
}
