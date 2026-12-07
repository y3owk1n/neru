package ports

// FeatureStatus describes whether a feature is available on the current platform.
type FeatureStatus string

const (
	// FeatureStatusSupported means the feature is implemented and expected to work.
	FeatureStatusSupported FeatureStatus = "supported"
	// FeatureStatusHeadless means the feature is off on purpose in a healthy headless environment.
	FeatureStatusHeadless FeatureStatus = "headless"
	// FeatureStatusStub means the feature is stubbed and not implemented yet.
	FeatureStatusStub FeatureStatus = "stub"
)

// FeatureCapability describes support for a single platform capability.
type FeatureCapability struct {
	Status FeatureStatus
	Detail string
}

// Supported returns true when the feature is implemented on the current platform.
func (c FeatureCapability) Supported() bool {
	return c.Status == FeatureStatusSupported || c.Status == FeatureStatusHeadless
}

// CapabilityKey is the stable wire identifier for one platform capability.
// `neru doctor` and the IPC info response expose these keys. Add freely, never
// rename.
type CapabilityKey string

// Capability keys, in the canonical order Entries reports them.
const (
	// CapabilityProcess is focused-application identification.
	CapabilityProcess CapabilityKey = "process"
	// CapabilityScreen is display enumeration and bounds.
	CapabilityScreen CapabilityKey = "screen"
	// CapabilityCursor is cursor movement and position tracking.
	CapabilityCursor CapabilityKey = "cursor"
	// CapabilityScroll is scroll injection at the cursor.
	CapabilityScroll CapabilityKey = "scroll"
	// CapabilityMouseButtons is mouse button injection: clicks, presses and
	// releases at a point.
	CapabilityMouseButtons CapabilityKey = "mouse_buttons"
	// CapabilityAccessibility is clickable-element discovery.
	CapabilityAccessibility CapabilityKey = "accessibility"
	// CapabilityOverlay is native overlay windows.
	CapabilityOverlay CapabilityKey = "overlay"
	// CapabilityNotifications is native alerts and toast notifications.
	CapabilityNotifications CapabilityKey = "notifications"
	// CapabilityGlobalHotkeys is global hotkey registration.
	CapabilityGlobalHotkeys CapabilityKey = "global_hotkeys"
	// CapabilityKeyboardEventTap is in-mode keyboard capture.
	CapabilityKeyboardEventTap CapabilityKey = "keyboard_event_tap"
	// CapabilityAppWatcher is focused-application change detection.
	CapabilityAppWatcher CapabilityKey = "app_watcher"
	// CapabilityDarkModeDetection is system dark-mode detection.
	CapabilityDarkModeDetection CapabilityKey = "dark_mode_detection"
	// CapabilityVision is OCR/vision-based element detection.
	CapabilityVision CapabilityKey = "vision"
	// CapabilityKeyFeed is synthetic key injection into the focused app.
	CapabilityKeyFeed CapabilityKey = "key_feed"
	// CapabilitySystray is the system tray / notification-area icon.
	CapabilitySystray CapabilityKey = "systray"
	// CapabilityClipboard is writing text to the system clipboard.
	CapabilityClipboard CapabilityKey = "clipboard"
)

// PlatformCapabilities describes the current platform support surface. Every
// FeatureCapability field must be listed in Entries
// (TestPlatformCapabilities_AllFields).
type PlatformCapabilities struct {
	Platform          string
	Process           FeatureCapability
	Screen            FeatureCapability
	Cursor            FeatureCapability
	Scroll            FeatureCapability
	MouseButtons      FeatureCapability
	Accessibility     FeatureCapability
	Overlay           FeatureCapability
	Notifications     FeatureCapability
	GlobalHotkeys     FeatureCapability
	KeyboardEventTap  FeatureCapability
	AppWatcher        FeatureCapability
	DarkModeDetection FeatureCapability
	Vision            FeatureCapability
	KeyFeed           FeatureCapability
	Systray           FeatureCapability
	Clipboard         FeatureCapability
}

// CapabilityEntry pairs a capability with its stable wire key so callers can
// render or serialize the whole surface without restating the field list.
type CapabilityEntry struct {
	FeatureCapability

	// Key is the stable wire identifier for this capability.
	Key CapabilityKey
	// Field is the PlatformCapabilities field this entry reads, for the
	// coverage test.
	Field string
}

// Entries returns every capability in a stable, canonical order. `neru doctor`
// and the IPC info map iterate it, so a new capability goes here once.
func (c PlatformCapabilities) Entries() []CapabilityEntry {
	return []CapabilityEntry{
		{Key: CapabilityProcess, Field: "Process", FeatureCapability: c.Process},
		{Key: CapabilityScreen, Field: "Screen", FeatureCapability: c.Screen},
		{Key: CapabilityCursor, Field: "Cursor", FeatureCapability: c.Cursor},
		{Key: CapabilityScroll, Field: "Scroll", FeatureCapability: c.Scroll},
		{
			Key:               CapabilityMouseButtons,
			Field:             "MouseButtons",
			FeatureCapability: c.MouseButtons,
		},
		{
			Key:               CapabilityAccessibility,
			Field:             "Accessibility",
			FeatureCapability: c.Accessibility,
		},
		{Key: CapabilityOverlay, Field: "Overlay", FeatureCapability: c.Overlay},
		{
			Key:               CapabilityNotifications,
			Field:             "Notifications",
			FeatureCapability: c.Notifications,
		},
		{
			Key:               CapabilityGlobalHotkeys,
			Field:             "GlobalHotkeys",
			FeatureCapability: c.GlobalHotkeys,
		},
		{
			Key:               CapabilityKeyboardEventTap,
			Field:             "KeyboardEventTap",
			FeatureCapability: c.KeyboardEventTap,
		},
		{Key: CapabilityAppWatcher, Field: "AppWatcher", FeatureCapability: c.AppWatcher},
		{
			Key:               CapabilityDarkModeDetection,
			Field:             "DarkModeDetection",
			FeatureCapability: c.DarkModeDetection,
		},
		{Key: CapabilityVision, Field: "Vision", FeatureCapability: c.Vision},
		{Key: CapabilityKeyFeed, Field: "KeyFeed", FeatureCapability: c.KeyFeed},
		{Key: CapabilitySystray, Field: "Systray", FeatureCapability: c.Systray},
		{Key: CapabilityClipboard, Field: "Clipboard", FeatureCapability: c.Clipboard},
	}
}
