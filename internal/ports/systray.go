package ports

// SystrayMenuItem is one entry in the tray menu.
//
// Items come from SystrayPort.AddMenuItem or a parent's AddSubMenuItem and
// live as long as the tray. Methods are goroutine-safe. Implementations hop to
// the thread their platform needs (macOS main run loop, Win32 message pump,
// D-Bus connection goroutine).
type SystrayMenuItem interface {
	// Clicked returns a channel that receives once per selection. Buffered by
	// one and never closed. A click while the last is unhandled is dropped, so
	// a double activation runs the action once.
	Clicked() <-chan struct{}

	// SetTitle replaces the item's label.
	SetTitle(title string)

	// SetShortcut sets the key that selects the item with Command held while
	// the menu is open. Linux and Windows ignore it.
	SetShortcut(key string)

	// Enable and Disable control whether the item is selectable.
	Enable()
	Disable()

	// Check, Uncheck and Checked control and report the checkbox state.
	Check()
	Uncheck()
	Checked() bool

	// Show and Hide control whether the item appears in the menu.
	Show()
	Hide()

	// AddSubMenuItem appends a child item and returns it.
	AddSubMenuItem(title string) SystrayMenuItem

	// AddSeparator appends a divider inside this item's submenu.
	AddSeparator()
}

// SystrayPort is the tray icon and menu mechanism. Menu contents live in
// internal/app/components/systray. The run loop needs the main thread on macOS
// and Windows, so the daemon host in cmd/neru starts and stops it.
type SystrayPort interface {
	// SetTitle sets the text shown next to the tray icon. Platforms with no
	// title area ignore it.
	SetTitle(title string)

	// SetIcon sets the tray icon from encoded image bytes.
	//
	// template marks the image as a macOS monochrome template that follows
	// the system appearance. Other platforms ignore it, so Linux and Windows
	// ship a colored asset (a white template glyph is invisible there).
	SetIcon(icon []byte, template bool)

	// AddMenuItem appends a top-level item and returns it.
	AddMenuItem(title string) SystrayMenuItem

	// AddSeparator appends a top-level divider.
	AddSeparator()

	// ShowAbout shows the system About panel with version. Platforms without
	// one return CodeNotSupported.
	ShowAbout(version string) error
}
