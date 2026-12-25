//go:build integration && windows

package windows

import (
	"context"
	"image"
	"maps"
	"runtime"
	"slices"
	"strconv"
	"testing"
	"time"
	"unsafe"

	"go.uber.org/zap"
	"golang.org/x/sys/windows"

	"github.com/y3owk1n/neru/v2/internal/adapter/accessibility/ax"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
)

// Real UI Automation tests against a fixture window this process creates. The
// fixture nests a button in a child pane, so a walk that reads only the window's
// direct children finds three controls where four exist.
//
// The window is a captionless popup because a title bar adds Minimize, Maximize
// and Close as Button hints. Controls are counted by role because a Win32 edit
// takes its UIA Name from a neighboring label.
//
// The window and the query share one locked thread. Win32 controls reply to the
// MSAA proxy's WM_GETTEXT through SendMessage, which is synchronous on the
// creating thread and would need a message pump on any other.

var (
	moduser32                = windows.NewLazySystemDLL("user32.dll")
	modkernel32              = windows.NewLazySystemDLL("kernel32.dll")
	procFixtureCreateWindowW = moduser32.NewProc("CreateWindowExW")
	procFixtureDestroyWindow = moduser32.NewProc("DestroyWindow")
	procFixtureSetWindowLong = moduser32.NewProc("SetWindowLongPtrW")
	procFixtureSetForeground = moduser32.NewProc("SetForegroundWindow")
	procFixtureGetForeground = moduser32.NewProc("GetForegroundWindow")
	procFixtureSetFocus      = moduser32.NewProc("SetFocus")
	procFixtureSetWindowPos  = moduser32.NewProc("SetWindowPos")
	procFixtureModuleHandleW = modkernel32.NewProc("GetModuleHandleW")
)

const (
	fixturePopup    = 0x80000000
	fixtureVisible  = 0x10000000
	fixtureChild    = 0x40000000
	fixtureCheckBox = 0x2
	fixtureDisabled = 0x08000000
	fixturePassword = 0x20
	// fixtureControlID is a control id the Win32 UIA proxy reports as the control's
	// AutomationId. gwlpID is the window slot that holds it.
	fixtureControlID   = 4242
	gwlpID             = ^uintptr(11) // GWLP_ID, -12
	fixtureWindowSize  = 320
	fixtureControlSize = 40

	// fixtureDeadline restates modes.HintTimeout, which the adapter can't import.
	fixtureDeadline = 5 * time.Second
)

func createFixtureWindow(
	t *testing.T,
	class, title string,
	style uintptr,
	origin image.Point,
	width, height, parent uintptr,
) uintptr {
	t.Helper()

	className, err := windows.UTF16PtrFromString(class)
	if err != nil {
		t.Fatalf("UTF16PtrFromString: %v", err)
	}

	windowName, err := windows.UTF16PtrFromString(title)
	if err != nil {
		t.Fatalf("UTF16PtrFromString: %v", err)
	}

	module, _, _ := procFixtureModuleHandleW.Call(0)

	hwnd, _, callErr := procFixtureCreateWindowW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(windowName)),
		style,
		uintptr(origin.X),
		uintptr(origin.Y),
		width,
		height,
		parent,
		0,
		module,
		0,
	)
	if hwnd == 0 {
		if parent == 0 {
			t.Skipf("skipping: CreateWindowExW requires an interactive desktop (%v)", callErr)
		}

		t.Fatalf("CreateWindowExW(%s): %v", class, callErr)
	}

	if parent == 0 {
		t.Cleanup(func() { discardCall(procFixtureDestroyWindow.Call(hwnd)) })
	}

	return hwnd
}

func TestBuildTree_Nested(t *testing.T) {
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()

	const child = fixtureChild | fixtureVisible

	window := createFixtureWindow(t, "STATIC", "neru-uia-fixture",
		fixturePopup|fixtureVisible,
		image.Pt(0, 0), fixtureWindowSize, fixtureWindowSize, 0)

	createFixtureWindow(t, "BUTTON", "neru-fixture-button", child,
		image.Pt(10, 10), fixtureControlSize*3, fixtureControlSize, window)
	createFixtureWindow(t, "EDIT", "neru-fixture-edit", child,
		image.Pt(10, 60), fixtureControlSize*3, fixtureControlSize, window)
	createFixtureWindow(t, "BUTTON", "neru-fixture-checkbox", child|fixtureCheckBox,
		image.Pt(10, 110), fixtureControlSize*3, fixtureControlSize, window)

	pane := createFixtureWindow(t, "STATIC", "neru-fixture-pane", child,
		image.Pt(10, 160), fixtureControlSize*4, fixtureControlSize*2, window)
	createFixtureWindow(t, "BUTTON", "neru-fixture-nested-button", child,
		image.Pt(10, 10), fixtureControlSize*3, fixtureControlSize, pane)

	roles := map[string]struct{}{uiaControlButton: {}, uiaControlEdit: {}, uiaControlCheckBox: {}}

	opts := DefaultTreeOptions(zap.NewNop())
	opts.SetRoles(roles)

	ctx, cancel := context.WithTimeout(context.Background(), fixtureDeadline)
	defer cancel()

	started := time.Now()

	tree, err := BuildTree(ctx, &Element{hwnd: window}, opts)
	if err != nil {
		t.Fatalf("BuildTree took %v and failed: %v", time.Since(started), err)
	}

	hints := ProcessClickableNodes(tree)

	want := map[string]int{uiaControlButton: 2, uiaControlCheckBox: 1, uiaControlEdit: 1}
	got := make(map[string]int, len(want))
	nested := false

	for _, hint := range hints {
		got[hint.Info().Role()]++

		if hint.Info().Title() == "neru-fixture-nested-button" {
			nested = true
		}
	}

	for role, count := range want {
		if got[role] != count {
			t.Errorf("%s hints = %d, want %d (all roles: %v)", role, got[role], count, got)
		}
	}

	if !nested {
		t.Errorf("the button nested inside the child pane was not reported; hints: %v", got)
	}

	t.Logf("built tree with %d hints in %v", len(hints), time.Since(started))
}

func TestBuildTree_MaxDepth(t *testing.T) {
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()

	const (
		child  = fixtureChild | fixtureVisible
		depth1 = "neru-depth-1"
		depth2 = "neru-depth-2"
	)

	window := createFixtureWindow(t, "STATIC", "neru-uia-depth-fixture",
		fixturePopup|fixtureVisible,
		image.Pt(0, 0), fixtureWindowSize, fixtureWindowSize, 0)

	createFixtureWindow(t, "BUTTON", depth1, child,
		image.Pt(10, 10), fixtureControlSize*3, fixtureControlSize, window)

	pane := createFixtureWindow(t, "STATIC", "neru-depth-pane", child,
		image.Pt(10, 60), fixtureControlSize*4, fixtureControlSize*2, window)
	createFixtureWindow(t, "BUTTON", depth2, child,
		image.Pt(10, 10), fixtureControlSize*3, fixtureControlSize, pane)

	tests := []struct {
		name     string
		maxDepth int
		want     []string
	}{
		{"one level", 1, []string{depth1}},
		{"two levels", 2, []string{depth1, depth2}},
		{"unlimited", 0, []string{depth1, depth2}},
		{"the default", element.DefaultMaxDepth, []string{depth1, depth2}},
	}

	// Run inline. t.Run would move each case off the thread that created the fixture,
	// and the Win32 controls would block the query.
	for _, test := range tests {
		opts := DefaultTreeOptions(zap.NewNop())
		opts.SetRoles(map[string]struct{}{uiaControlButton: {}})
		opts.SetMaxDepth(test.maxDepth)

		ctx, cancel := context.WithTimeout(context.Background(), fixtureDeadline)

		tree, err := BuildTree(ctx, &Element{hwnd: window}, opts)

		cancel()

		if err != nil {
			t.Fatalf("%s: BuildTree failed: %v", test.name, err)
		}

		hints := ProcessClickableNodes(tree)

		got := make([]string, 0, len(hints))
		for _, hint := range hints {
			got = append(got, hint.Info().Title())
		}

		slices.Sort(got)

		if !slices.Equal(got, test.want) {
			t.Errorf("%s: hinted %v, want %v", test.name, got, test.want)
		}
	}
}

// staticSettings is a settings source that always returns cfg.
func staticSettings(cfg *config.Config) ax.SettingsSource {
	return func() ax.Settings { return cfg }
}

func TestBuildTree_IgnoreClickable(t *testing.T) {
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()

	const child = fixtureChild | fixtureVisible

	window := createFixtureWindow(t, "STATIC", "neru-uia-ignore-fixture",
		fixturePopup|fixtureVisible,
		image.Pt(0, 0), fixtureWindowSize, fixtureWindowSize, 0)

	createFixtureWindow(t, "BUTTON", "neru-ignore-button", child,
		image.Pt(10, 10), fixtureControlSize*3, fixtureControlSize, window)
	createFixtureWindow(t, "BUTTON", "neru-ignore-disabled", child|fixtureDisabled,
		image.Pt(10, 60), fixtureControlSize*3, fixtureControlSize, window)
	createFixtureWindow(t, "STATIC", "neru-ignore-label", child,
		image.Pt(10, 110), fixtureControlSize*3, fixtureControlSize, window)

	roles := map[string]struct{}{uiaControlButton: {}}

	// Inline, see TestBuildTree_MaxDepth.
	for _, ignore := range []bool{false, true} {
		cfg := config.DefaultConfig()
		cfg.Hints.IgnoreClickableCheck = ignore

		opts := DefaultTreeOptions(zap.NewNop())
		opts.SetRoles(roles)
		opts.SetSettingsSource(staticSettings(cfg))

		ctx, cancel := context.WithTimeout(context.Background(), fixtureDeadline)

		tree, err := BuildTree(ctx, &Element{hwnd: window}, opts)

		cancel()

		if err != nil {
			t.Fatalf("ignore %v: BuildTree failed: %v", ignore, err)
		}

		hints := tree.FindClickableElements(roles, nil, ignore)

		// got maps each hinted control to whether it reports enabled.
		got := make(map[string]bool, len(hints))
		for _, hint := range hints {
			got[hint.Info().Title()] = hint.Info().IsEnabled()
		}

		want := map[string]bool{"neru-ignore-button": true}
		if ignore {
			want["neru-ignore-disabled"] = false
		}

		if !maps.Equal(got, want) {
			t.Errorf("ignore %v: hinted %v, want %v", ignore, got, want)
		}
	}
}

func TestBuildTree_VisibleCheck(t *testing.T) {
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()

	const (
		child = fixtureChild | fixtureVisible
		// swpNoSizeNoMove keeps the window's size and position in SetWindowPos.
		swpNoSizeNoMove = 0x3
		hwndTopmost     = ^uintptr(0) // HWND_TOPMOST, -1
	)

	window := createFixtureWindow(t, "STATIC", "neru-uia-visible-fixture",
		fixturePopup|fixtureVisible,
		image.Pt(0, 0), fixtureWindowSize, fixtureWindowSize, 0)

	// The hit test asks the screen, so the fixture must be topmost.
	discardCall(procFixtureSetWindowPos.Call(window, hwndTopmost, 0, 0, 0, 0, swpNoSizeNoMove))

	createFixtureWindow(t, "BUTTON", "neru-visible-plain", child,
		image.Pt(10, 10), fixtureControlSize*3, fixtureControlSize, window)

	// The hit test at this button's center hits the edit inside it, so keeping
	// the button means walking up from the hit.
	nested := createFixtureWindow(t, "BUTTON", "neru-visible-nested", child,
		image.Pt(10, 60), fixtureControlSize*3, fixtureControlSize, window)
	createFixtureWindow(t, "EDIT", "", child,
		image.Pt(10, 5), fixtureControlSize*2, fixtureControlSize-10, nested)

	createFixtureWindow(t, "BUTTON", "neru-visible-covered", child,
		image.Pt(20, 115), fixtureControlSize, fixtureControlSize/2, window)

	cover := createFixtureWindow(t, "BUTTON", "neru-visible-cover", child,
		image.Pt(10, 110), fixtureControlSize*3, fixtureControlSize, window)
	discardCall(procFixtureSetWindowPos.Call(cover, 0, 0, 0, 0, 0, swpNoSizeNoMove))

	cfg := config.DefaultConfig()
	cfg.Hints.VisibleCheckEnabled = true

	want := []string{"neru-visible-cover", "neru-visible-nested", "neru-visible-plain"}

	// The default depth reads through FindAll, a lower one walks. Inline, see
	// TestBuildTree_MaxDepth.
	for _, depth := range []int{element.DefaultMaxDepth, 5} {
		opts := DefaultTreeOptions(zap.NewNop())
		opts.SetRoles(map[string]struct{}{uiaControlButton: {}})
		opts.SetMaxDepth(depth)
		opts.SetSettingsSource(staticSettings(cfg))

		ctx, cancel := context.WithTimeout(context.Background(), fixtureDeadline)

		tree, err := BuildTree(ctx, &Element{hwnd: window}, opts)

		cancel()

		if err != nil {
			t.Fatalf("depth %d: BuildTree failed: %v", depth, err)
		}

		hints := ProcessClickableNodes(tree)

		got := make([]string, 0, len(hints))
		for _, hint := range hints {
			got = append(got, hint.Info().Title())
		}

		slices.Sort(got)

		if !slices.Equal(got, want) {
			t.Errorf("depth %d: hinted %v, want %v", depth, got, want)
		}
	}
}

func TestBuildTree_ReportedFields(t *testing.T) {
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()

	const child = fixtureChild | fixtureVisible

	window := createFixtureWindow(t, "STATIC", "neru-uia-fixture",
		fixturePopup|fixtureVisible,
		image.Pt(0, 0), fixtureWindowSize, fixtureWindowSize, 0)

	edit := createFixtureWindow(t, "EDIT", "neru-fixture-edit-text", child,
		image.Pt(10, 10), fixtureControlSize*3, fixtureControlSize, window)
	enabled := createFixtureWindow(t, "BUTTON", "neru-fixture-enabled", child,
		image.Pt(10, 60), fixtureControlSize*3, fixtureControlSize, window)
	createFixtureWindow(t, "BUTTON", "neru-fixture-disabled", child|fixtureDisabled,
		image.Pt(10, 110), fixtureControlSize*3, fixtureControlSize, window)
	createFixtureWindow(t, "EDIT", "neru-fixture-password", child|fixturePassword,
		image.Pt(10, 160), fixtureControlSize*3, fixtureControlSize, window)

	discardCall(procFixtureSetWindowLong.Call(enabled, gwlpID, fixtureControlID))

	// UIA reports keyboard focus only in the foreground window, which a runner may
	// refuse to grant, so focus is expected only if the window got it.
	discardCall(procFixtureSetForeground.Call(window))
	discardCall(procFixtureSetFocus.Call(edit))

	foreground, _, _ := procFixtureGetForeground.Call()
	if foreground != window {
		t.Log("the fixture window could not take the foreground, so focus is not checked")
	}

	scan := func(readState bool) []*TreeNode {
		opts := DefaultTreeOptions(zap.NewNop())
		opts.SetRoles(map[string]struct{}{uiaControlButton: {}, uiaControlEdit: {}})
		opts.SetReadState(readState)

		ctx, cancel := context.WithTimeout(context.Background(), fixtureDeadline)
		defer cancel()

		tree, err := BuildTree(ctx, &Element{hwnd: window}, opts)
		if err != nil {
			t.Fatalf("BuildTree failed: %v", err)
		}

		return ProcessClickableNodes(tree)
	}

	var editValues []string

	for _, hint := range scan(false) {
		if hint.Info().Role() == uiaControlEdit {
			editValues = append(editValues, hint.Info().Value())
		}
	}

	// A Win32 edit takes its UIA name from a neighboring label, so the edits are
	// told apart by value. The plain edit reports its text, the password edit none.
	slices.Sort(editValues)

	if !slices.Equal(editValues, []string{"", "neru-fixture-edit-text"}) {
		t.Errorf("edit values = %q, want the plain edit's text and an empty password value",
			editValues)
	}

	for _, readState := range []bool{true, false} {
		buttons := map[string]string{}
		editFocused := false

		for _, hint := range scan(readState) {
			info := hint.Info()

			switch {
			case info.Role() == uiaControlButton:
				buttons[info.Title()] = info.Identifier()
			case info.Value() == "neru-fixture-edit-text":
				editFocused = info.IsFocused()
			}
		}

		want := map[string]string{"neru-fixture-enabled": ""}
		if readState {
			want["neru-fixture-enabled"] = strconv.Itoa(fixtureControlID)
		}

		if !maps.Equal(buttons, want) {
			t.Errorf(
				"read state %v: buttons and identifiers = %v, want %v (the disabled one skipped)",
				readState,
				buttons,
				want,
			)
		}

		if wantFocused := readState && foreground == window; editFocused != wantFocused {
			t.Errorf("read state %v: the focused edit reported focused %v, want %v",
				readState, editFocused, wantFocused)
		}
	}
}
