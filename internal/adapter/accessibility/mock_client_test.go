package accessibility

import (
	"context"
	"image"
	"sync"

	"github.com/y3owk1n/neru/v2/internal/adapter/accessibility/ax"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
)

// MockAXClient is a mock implementation of ax.Client for testing.
type MockAXClient struct {
	mu sync.Mutex

	MockFrontmostWindow    ax.Window
	MockFrontmostWindowErr error
	MockHintWindows        []ax.Window
	MockHintWindowsErr     error

	MockFocusedApp    ax.App
	MockFocusedAppErr error

	MockClickableNodes    []*MockNode
	MockClickableNodesErr error

	MockMenuBarNodes    []*MockNode
	MockMenuBarNodesErr error

	MockBundleNodes    []*MockNode
	MockBundleNodesErr error

	MockActionErr error
	MockScrollErr error

	MockPermissions bool

	MockClickableRoles []string

	MockMissionControlActive bool

	// OnMenuBarRead and OnBundleRead, when set, run inside the menu bar and
	// bundle reads, so a test can block one read until another one starts.
	OnMenuBarRead func()
	OnBundleRead  func()

	MissionControlCalls        int
	LastCalledBundleID         string
	LastCalledMaxDepth         int
	LastClickableNodesRoles    []string
	LastBundleRoles            []string
	ClickableNodesRolesHistory [][]string
}

// FrontmostWindow returns the configured frontmost window or error.
func (m *MockAXClient) FrontmostWindow(_ context.Context) (ax.Window, error) {
	return m.MockFrontmostWindow, m.MockFrontmostWindowErr
}

// FrontmostAndPopoverWindows returns the configured hint windows, else the
// frontmost window, else nothing, as production does.
func (m *MockAXClient) FrontmostAndPopoverWindows(_ context.Context) ([]ax.Window, error) {
	if m.MockHintWindows != nil || m.MockHintWindowsErr != nil {
		return m.MockHintWindows, m.MockHintWindowsErr
	}

	if m.MockFrontmostWindow != nil {
		return []ax.Window{m.MockFrontmostWindow}, m.MockFrontmostWindowErr
	}

	return nil, nil
}

// FocusedApplication returns the configured focused application or error.
func (m *MockAXClient) FocusedApplication(_ context.Context) (ax.App, error) {
	return m.MockFocusedApp, m.MockFocusedAppErr
}

// ApplicationByBundleID returns the configured focused application or error,
// whatever the bundle ID.
func (m *MockAXClient) ApplicationByBundleID(_ context.Context, _ string) (ax.App, error) {
	return m.MockFocusedApp, m.MockFocusedAppErr
}

// ClickableNodes returns the configured clickable nodes or error.
func (m *MockAXClient) ClickableNodes(
	_ context.Context,
	_ ax.Element,
	roles []string,
	_ int,
	_ bool,
) ([]*element.Element, error) {
	m.mu.Lock()
	m.LastClickableNodesRoles = roles
	m.ClickableNodesRolesHistory = append(m.ClickableNodesRolesHistory, roles)
	m.mu.Unlock()

	return mockElements(m.MockClickableNodes), m.MockClickableNodesErr
}

// MenuBarClickableElements returns the configured menu bar nodes or error.
func (m *MockAXClient) MenuBarClickableElements(
	_ context.Context,
	maxDepth int,
) ([]*element.Element, error) {
	m.mu.Lock()
	m.LastCalledMaxDepth = maxDepth
	m.mu.Unlock()

	if m.OnMenuBarRead != nil {
		m.OnMenuBarRead()
	}

	return mockElements(m.MockMenuBarNodes), m.MockMenuBarNodesErr
}

// MissionControlClickableNodes counts the call and returns no nodes.
func (m *MockAXClient) MissionControlClickableNodes(
	_ context.Context,
	_ int,
) ([]*element.Element, error) {
	m.mu.Lock()
	m.MissionControlCalls++
	m.mu.Unlock()

	return nil, nil
}

// ClickableElementsFromBundleID returns the configured nodes for bundle ID or error.
func (m *MockAXClient) ClickableElementsFromBundleID(
	_ context.Context,
	bundleID string,
	roles []string,
	maxDepth int,
) ([]*element.Element, error) {
	m.mu.Lock()
	m.LastCalledBundleID = bundleID
	m.LastCalledMaxDepth = maxDepth
	m.LastBundleRoles = roles
	m.mu.Unlock()

	if m.OnBundleRead != nil {
		m.OnBundleRead()
	}

	return mockElements(m.MockBundleNodes), m.MockBundleNodesErr
}

// CheckPermissions returns the configured permissions state.
func (m *MockAXClient) CheckPermissions() bool {
	return m.MockPermissions
}

// SetClickableRoles updates the configured clickable roles.
func (m *MockAXClient) SetClickableRoles(roles []string) {
	m.mu.Lock()
	m.MockClickableRoles = roles
	m.mu.Unlock()
}

// ClickableRoles returns the configured clickable roles.
func (m *MockAXClient) ClickableRoles() []string {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.MockClickableRoles
}

// IsMissionControlActive returns the configured Mission Control state.
func (m *MockAXClient) IsMissionControlActive() bool {
	return m.MockMissionControlActive
}

// SupportsSupplementaryElements returns true so tests run the supplementary
// collectors (Dock, menu bar, Stage Manager, PIP, screen capture) on any host.
func (m *MockAXClient) SupportsSupplementaryElements() bool { return true }

// Close is a no-op for the mock.
func (m *MockAXClient) Close() error { return nil }

// MockWindow is a mock implementation of ax.Window.
type MockWindow struct{}

// Release is a no-op.
func (w *MockWindow) Release() {}

// Role returns "ax.Window".
func (w *MockWindow) Role() string { return "ax.Window" }

// MockApp is a mock implementation of ax.App.
type MockApp struct {
	MockBundleID string
	MockInfo     *ax.AppInfo
}

// Release is a no-op.
func (a *MockApp) Release() {}

// BundleIdentifier returns the configured bundle ID.
func (a *MockApp) BundleIdentifier() string {
	return a.MockBundleID
}

// Info returns the configured app info.
func (a *MockApp) Info() (*ax.AppInfo, error) {
	return a.MockInfo, nil
}

// MockNode is one element a mock client returns. Like the real clients, the
// mock drops nodes with no area.
type MockNode struct {
	MockID          string
	MockBounds      image.Rectangle
	MockRole        string
	MockSubrole     string
	MockTitle       string
	MockDescription string
	MockValue       string
	MockSearchText  string
	MockFocused     bool
	MockIdentifier  string
	MockClickable   bool
}

func mockElements(nodes []*MockNode) []*element.Element {
	elements := make([]*element.Element, 0, len(nodes))

	for _, node := range nodes {
		converted, err := element.NewElement(
			element.ID(node.MockID),
			node.MockBounds,
			element.Role(node.MockRole),
			element.WithSubrole(element.Subrole(node.MockSubrole)),
			element.WithClickable(node.MockClickable),
			element.WithTitle(node.MockTitle),
			element.WithDescription(node.MockDescription),
			element.WithValue(node.MockValue),
			element.WithSearchText(node.MockSearchText),
			element.WithFocused(node.MockFocused),
			element.WithIdentifier(node.MockIdentifier),
		)
		if err == nil {
			elements = append(elements, converted)
		}
	}

	return elements
}
