package modes

import (
	"context"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/y3owk1n/neru/v2/internal/app/components"
	hintscomponent "github.com/y3owk1n/neru/v2/internal/app/components/hints"
	"github.com/y3owk1n/neru/v2/internal/app/components/scroll"
	"github.com/y3owk1n/neru/v2/internal/app/services"
	configpkg "github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
	"github.com/y3owk1n/neru/v2/internal/ports"
	portmocks "github.com/y3owk1n/neru/v2/internal/ports/mocks"
)

// permissionModal is a system mock missing screen capture permission, with a
// blocking dialog that stays open until the test responds.
type permissionModal struct {
	system  *portmocks.MockSystemPort
	started chan struct{}
	consent chan ports.ScreenCaptureConsent
}

func newPermissionModal() *permissionModal {
	modal := &permissionModal{
		started: make(chan struct{}),
		consent: make(chan ports.ScreenCaptureConsent),
	}

	modal.system = &portmocks.MockSystemPort{
		CheckScreenCapturePermissionFunc: func(context.Context) bool { return false },
		RequestScreenCapturePermissionFunc: func(context.Context) ports.ScreenCaptureConsent {
			close(modal.started)

			return <-modal.consent
		},
	}

	return modal
}

// awaitOpen fails the test unless the permission dialog is requested.
func (m *permissionModal) awaitOpen(t *testing.T) {
	t.Helper()

	select {
	case <-m.started:
	case <-time.After(2 * time.Second):
		t.Fatal("permission dialog was never requested")
	}
}

// newVisionHintsHandler builds a handler whose hint activation hits the screen
// capture permission gate (vision strategy, permission not granted).
func newVisionHintsHandler(
	systemMock *portmocks.MockSystemPort,
	logger *zap.Logger,
	shutdown func(),
) *Handler {
	return newCaptureHintsHandler(domain.StrategyVision, systemMock, logger, shutdown)
}

// newCaptureHintsHandler builds a handler using hint strategy strategy, with
// screen capture permission from systemMock.
func newCaptureHintsHandler(
	strategy string,
	systemMock *portmocks.MockSystemPort,
	logger *zap.Logger,
	shutdown func(),
) *Handler {
	handler := newHandlerWithState(handlerState{
		ctx:    context.Background(),
		logger: logger,
		config: &configpkg.Config{
			Hints: configpkg.HintsConfig{
				Enabled:  true,
				Strategy: strategy,
			},
		},
		appState:      state.NewAppState(),
		cursorState:   state.NewCursorState(),
		modifierState: state.NewModifierState(),
		system:        systemMock,
		actionService: services.NewActionService(
			&portmocks.MockAccessibilityPort{},
			&portmocks.MockMousePort{},
			&portmocks.MockOverlayPort{},
			systemMock,
			zap.NewNop(),
		),
		hints:    &components.HintsComponent{Context: &hintscomponent.Context{}},
		scroll:   &components.ScrollComponent{Context: &scroll.Context{}},
		shutdown: shutdown,
	})

	handler.modes = map[domain.Mode]Mode{
		domain.ModeHints: NewHintsMode(&handler.handlerState),
	}

	return handler
}

func TestActivateMode_PermissionDialog(t *testing.T) {
	modal := newPermissionModal()
	shutdownCalled := make(chan struct{})

	handler := newVisionHintsHandler(modal.system, zap.NewNop(), func() { close(shutdownCalled) })

	// Returns with the dialog still open. The blocking request runs on a separate
	// goroutine, never on the activation path under h.mu.
	handler.ActivateMode(modecmd.Activation{Mode: domain.ModeHints})

	modal.awaitOpen(t)

	if !handler.mu.TryLock() {
		t.Fatal("handler lock held while the permission dialog is open")
	}
	handler.mu.Unlock()

	modal.consent <- ports.ScreenCaptureQuit

	select {
	case <-shutdownCalled:
	case <-time.After(2 * time.Second):
		t.Fatal("quit consent never reached shutdown")
	}
}

func TestActivateMode_PixelPermission(t *testing.T) {
	// Contour and segment capture pixels like vision, so activating without
	// consent must raise the dialog before the capture can fail under h.mu.
	for _, strategy := range []string{domain.StrategyContour, domain.StrategySegment} {
		t.Run(strategy, func(t *testing.T) {
			modal := newPermissionModal()
			handler := newCaptureHintsHandler(strategy, modal.system, zap.NewNop(), func() {})

			handler.ActivateMode(modecmd.Activation{Mode: domain.ModeHints})

			modal.awaitOpen(t)

			modal.consent <- ports.ScreenCaptureCanceled
		})
	}
}

func TestResumeHintActivationAfterPermission_NoReprompt(t *testing.T) {
	requests := make(chan struct{}, 2)
	consent := make(chan ports.ScreenCaptureConsent)

	systemMock := &portmocks.MockSystemPort{
		// The check keeps failing after consent, breaking the SystemPort contract.
		// The resume must drop the consent so the dialog doesn't loop.
		CheckScreenCapturePermissionFunc: func(context.Context) bool { return false },
		RequestScreenCapturePermissionFunc: func(context.Context) ports.ScreenCaptureConsent {
			requests <- struct{}{}

			return <-consent
		},
	}

	core, logs := observer.New(zap.DebugLevel)

	handler := newVisionHintsHandler(systemMock, zap.New(core), nil)

	handler.ActivateMode(modecmd.Activation{Mode: domain.ModeHints})

	select {
	case <-requests:
	case <-time.After(2 * time.Second):
		t.Fatal("permission dialog was never requested")
	}

	consent <- ports.ScreenCaptureGranted

	deadline := time.Now().Add(2 * time.Second)
	for logs.FilterMessageSnippet("permission check still fails").Len() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("contract-violating consent was never dropped")
		}

		time.Sleep(2 * time.Millisecond)
	}

	select {
	case <-requests:
		t.Fatal("resume re-prompted after a consent whose check still fails")
	default:
	}
}

func TestResumeHintActivationAfterPermission_StaleSession(t *testing.T) {
	modal := newPermissionModal()
	shutdownCalled := make(chan struct{})

	core, logs := observer.New(zap.DebugLevel)

	handler := newVisionHintsHandler(modal.system, zap.New(core), func() { close(shutdownCalled) })

	handler.ActivateMode(modecmd.Activation{Mode: domain.ModeHints})

	modal.awaitOpen(t)

	// Move the mode session on while the dialog is open.
	handler.SetModeGrid()

	modal.consent <- ports.ScreenCaptureQuit

	deadline := time.Now().Add(2 * time.Second)
	for logs.FilterMessageSnippet("Dropping screen-capture consent").Len() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("stale consent was never dropped")
		}

		time.Sleep(2 * time.Millisecond)
	}

	select {
	case <-shutdownCalled:
		t.Fatal("stale quit consent reached shutdown")
	default:
	}
}
