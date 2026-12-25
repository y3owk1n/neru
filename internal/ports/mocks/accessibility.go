package mocks

import (
	"context"

	"github.com/y3owk1n/neru/v2/internal/domain/element"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// MockAccessibilityPort is a mock implementation of ports.AccessibilityPort.
// Note: ScreenBounds, MoveCursorToPoint, CursorPosition, and CheckPermissions
// were removed from AccessibilityPort and moved to SystemPort. Use MockSystemPort
// for those operations.
type MockAccessibilityPort struct {
	HealthFunc                        func(context.Context) error
	ClickableElementsFunc             func(context.Context, ports.ElementFilter) ([]*element.Element, error)
	FocusedAppBundleIDFunc            func(context.Context) (string, error)
	PrimeApplicationFunc              func(context.Context, string) (bool, error)
	UpdateClickableRolesFunc          func([]string)
	UpdateMissionControlDetectionFunc func(bool)
}

// UpdateMissionControlDetection implements ports.AccessibilityPort.
func (m *MockAccessibilityPort) UpdateMissionControlDetection(enabled bool) {
	if m.UpdateMissionControlDetectionFunc != nil {
		m.UpdateMissionControlDetectionFunc(enabled)
	}
}

// UpdateClickableRoles implements ports.AccessibilityPort.
func (m *MockAccessibilityPort) UpdateClickableRoles(roles []string) {
	if m.UpdateClickableRolesFunc != nil {
		m.UpdateClickableRolesFunc(roles)
	}
}

// PrimeApplication implements ports.AccessibilityPort. It reports ready by
// default, matching every backend whose tree is eagerly available.
func (m *MockAccessibilityPort) PrimeApplication(
	ctx context.Context,
	bundleID string,
) (bool, error) {
	if m.PrimeApplicationFunc != nil {
		return m.PrimeApplicationFunc(ctx, bundleID)
	}

	return true, nil
}

// Health implements ports.AccessibilityPort.
func (m *MockAccessibilityPort) Health(ctx context.Context) error {
	if m.HealthFunc != nil {
		return m.HealthFunc(ctx)
	}

	return nil
}

// ClickableElements implements ports.AccessibilityPort.
func (m *MockAccessibilityPort) ClickableElements(
	ctx context.Context,
	filter ports.ElementFilter,
) ([]*element.Element, error) {
	if m.ClickableElementsFunc != nil {
		return m.ClickableElementsFunc(ctx, filter)
	}

	return nil, nil
}

// FocusedAppBundleID implements ports.AccessibilityPort.
func (m *MockAccessibilityPort) FocusedAppBundleID(ctx context.Context) (string, error) {
	if m.FocusedAppBundleIDFunc != nil {
		return m.FocusedAppBundleIDFunc(ctx)
	}

	return "", nil
}

// Ensure MockAccessibilityPort implements ports.AccessibilityPort.
var _ ports.AccessibilityPort = (*MockAccessibilityPort)(nil)
