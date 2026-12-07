package services_test

import (
	"context"
	"fmt"
	"image"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/y3owk1n/neru/internal/adapter/logger"
	"github.com/y3owk1n/neru/internal/app/services"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/element"
	"github.com/y3owk1n/neru/internal/domain/hint"
	"github.com/y3owk1n/neru/internal/ports"
	"github.com/y3owk1n/neru/internal/ports/mocks"
)

func TestHintService_GenerateHintsVisionCombinesSupplementaryAndWindowElements(
	t *testing.T,
) {
	supplementElement := mustNewElement("menubar", image.Rect(10, 0, 60, 20))
	windowElement := mustNewElement("window", image.Rect(10, 40, 60, 90))

	mockAcc := &mocks.MockAccessibilityPort{}
	mockAcc.ClickableElementsFunc = func(
		_ context.Context,
		filter ports.ElementFilter,
	) ([]*element.Element, error) {
		if !filter.SkipWindowElements {
			t.Error("accessibility should not collect window elements when using vision strategy")

			return nil, nil
		}

		return []*element.Element{supplementElement}, nil
	}

	mockSystem := &mocks.MockSystemPort{}
	mockSystem.FocusedWindowBoundsFunc = func(context.Context) (image.Rectangle, bool, error) {
		return image.Rect(0, 0, 200, 200), true, nil
	}

	generator, _ := hint.NewAlphabetGenerator("asdf", hint.LabelDirectionReverse)
	service := services.NewHintService(
		mockAcc,
		&mocks.MockOverlayPort{},
		mockSystem,
		generator,
		config.HintsConfig{
			ClickableRoles:                []string{string(element.SemanticButton)},
			IncludeMenubarHints:           true,
			AdditionalMenubarHintsTargets: []string{"Clock"},
			IncludeDockHints:              true,
			IncludeNCHints:                true,
			IncludeStageManagerHints:      true,
			IncludePIPHints:               true,
			IncludeScreenCaptureHints:     true,
		},
		logger.Get(),
		&mockVisionPort{
			detectedElements: []*element.Element{windowElement},
		},
	)

	hints, err := service.GenerateHints(
		context.Background(),
		nil,
		nil,
		"com.example.app",
		domain.StrategyVision, "",
		"",
		false,
	)
	if err != nil {
		t.Fatalf("GenerateHints() unexpected error: %v", err)
	}

	if len(hints) != 2 {
		t.Fatalf("GenerateHints() returned %d hints, want 2", len(hints))
	}

	seen := map[element.ID]int{}
	for _, generatedHint := range hints {
		seen[generatedHint.Element().ID()]++
	}

	if seen[supplementElement.ID()] != 1 {
		t.Errorf("supplementary element count = %d, want 1", seen[supplementElement.ID()])
	}

	if seen[windowElement.ID()] != 1 {
		t.Errorf("window element count = %d, want 1", seen[windowElement.ID()])
	}
}

func TestHintService_GenerateHintsVisionWithNilPortReturnsSupplementaryElements(
	t *testing.T,
) {
	supplementElement := mustNewElement("menubar", image.Rect(10, 0, 60, 20))

	mockAcc := &mocks.MockAccessibilityPort{}
	mockAcc.ClickableElementsFunc = func(
		_ context.Context,
		filter ports.ElementFilter,
	) ([]*element.Element, error) {
		if !filter.SkipWindowElements {
			t.Error("nil vision port should not trigger window AX collection")
		}

		return []*element.Element{supplementElement}, nil
	}

	generator, _ := hint.NewAlphabetGenerator("asdf", hint.LabelDirectionReverse)
	service := services.NewHintService(
		mockAcc,
		&mocks.MockOverlayPort{},
		&mocks.MockSystemPort{},
		generator,
		config.HintsConfig{
			IncludeMenubarHints: true,
		},
		logger.Get(),
		nil,
	)

	hints, err := service.GenerateHints(
		context.Background(),
		nil,
		nil,
		"com.example.app",
		domain.StrategyVision, "",
		"",
		false,
	)
	if err != nil {
		t.Fatalf("GenerateHints() unexpected error: %v", err)
	}

	if len(hints) != 1 {
		t.Fatalf("GenerateHints() returned %d hints, want 1", len(hints))
	}

	if hints[0].Element().ID() != supplementElement.ID() {
		t.Errorf("hint element = %q, want %q", hints[0].Element().ID(), supplementElement.ID())
	}
}

// Off macOS the overlay would be empty, so the user is told what to install
// (ADR 0002).
func TestHintService_VisionUnavailable(t *testing.T) {
	const missing = "install the tesseract eng language data"

	notified := make(chan string, 4)

	mockSystem := &mocks.MockSystemPort{}
	mockSystem.FocusedWindowBoundsFunc = func(context.Context) (image.Rectangle, bool, error) {
		return image.Rect(0, 0, 200, 200), true, nil
	}
	mockSystem.ShowNotificationFunc = func(_ context.Context, _, message string) error {
		notified <- message

		return nil
	}

	generator, _ := hint.NewAlphabetGenerator("asdf", hint.LabelDirectionNormal)
	service := services.NewHintService(
		&mocks.MockAccessibilityPort{},
		&mocks.MockOverlayPort{},
		mockSystem,
		generator,
		config.HintsConfig{},
		logger.Get(),
		&mockVisionPort{detectErr: derrors.New(derrors.CodeNotSupported, missing)},
	)

	for range 3 {
		_, err := service.GenerateHints(
			context.Background(), nil, nil, "com.example.app", domain.StrategyVision, "", "", false,
		)
		if err != nil {
			t.Fatalf("GenerateHints() unexpected error: %v", err)
		}
	}

	select {
	case message := <-notified:
		if !strings.Contains(message, missing) {
			t.Errorf("notification %q does not carry what the error named", message)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("vision reported CodeNotSupported and the user was never told")
	}

	// Three activations, one notification.
	select {
	case extra := <-notified:
		t.Errorf("the same failure notified twice: %q", extra)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestHintService_ProbeFailedCapture(t *testing.T) {
	for _, strategy := range []string{domain.StrategyVision, domain.StrategyContour, domain.StrategySegment} {
		t.Run(strategy, func(t *testing.T) {
			notified := make(chan string, 1)

			mockSystem := &mocks.MockSystemPort{}
			mockSystem.FocusedWindowBoundsFunc = func(context.Context) (image.Rectangle, bool, error) {
				return image.Rect(0, 0, 200, 200), true, nil
			}
			mockSystem.ShowNotificationFunc = func(_ context.Context, _, message string) error {
				notified <- message

				return nil
			}

			generator, _ := hint.NewAlphabetGenerator("asdf", hint.LabelDirectionNormal)
			service := services.NewHintService(
				&mocks.MockAccessibilityPort{},
				&mocks.MockOverlayPort{},
				mockSystem,
				generator,
				config.HintsConfig{},
				logger.Get(),
				&mockVisionPort{
					detectErr: derrors.New(derrors.CodeNotSupported, "no language data"),
				},
			)

			_, err := service.ProbeHints(
				context.Background(), nil, nil, "com.example.app", strategy, "", "", false,
			)
			if !derrors.IsNotSupported(err) {
				t.Fatalf("ProbeHints() error = %v, want the detection's CodeNotSupported", err)
			}

			select {
			case message := <-notified:
				t.Errorf("a probe notified the user: %q", message)
			case <-time.After(200 * time.Millisecond):
			}
		})
	}
}

// Linux capture backends refuse a region past the screen (#1925). The layout
// is from the report.
func TestHintService_ScansVisibleOnly(t *testing.T) {
	laptop := image.Rect(0, 0, 2880, 1920)
	monitor := image.Rect(2880, 0, 8000, 2160)
	layout := []ports.Screen{
		{Name: "eDP", Bounds: laptop},
		{Name: "DisplayPort-1", Bounds: monitor},
	}

	tests := []struct {
		name       string
		window     image.Rectangle
		screens    []ports.Screen
		screensErr error
		want       image.Rectangle
	}{
		{
			name:    "window one pixel past the desktop's right edge",
			window:  image.Rect(2881, 38, 8001, 2111),
			screens: layout,
			want:    image.Rect(2881, 38, 8000, 2111),
		},
		{
			name:    "window hanging into the strip no screen covers",
			window:  image.Rect(100, 100, 1000, 2000),
			screens: layout,
			want:    image.Rect(100, 100, 1000, 1920),
		},
		{
			name:    "window across the seam keeps both halves",
			window:  image.Rect(2000, 100, 4000, 1000),
			screens: layout,
			want:    image.Rect(2000, 100, 4000, 1000),
		},
		{
			name:    "window on no screen scans the screen",
			window:  image.Rect(9000, 0, 9500, 500),
			screens: layout,
			want:    monitor,
		},
		{
			name:       "screens that cannot be listed leave the window uncut",
			window:     image.Rect(2881, 38, 8001, 2111),
			screensErr: derrors.New(derrors.CodeNotSupported, "no screen list"),
			want:       image.Rect(2881, 38, 8001, 2111),
		},
		{
			name:   "no screens listed leaves the window uncut",
			window: image.Rect(2881, 38, 8001, 2111),
			want:   image.Rect(2881, 38, 8001, 2111),
		},
	}

	for _, strategy := range []string{domain.StrategyVision, domain.StrategyContour, domain.StrategySegment} {
		for _, test := range tests {
			t.Run(strategy+"/"+test.name, func(t *testing.T) {
				mockSystem := &mocks.MockSystemPort{}
				mockSystem.FocusedWindowBoundsFunc = func(context.Context) (image.Rectangle, bool, error) {
					return test.window, true, nil
				}
				mockSystem.ScreensFunc = func(context.Context) ([]ports.Screen, error) {
					return test.screens, test.screensErr
				}
				mockSystem.ScreenBoundsFunc = func(context.Context) (image.Rectangle, error) {
					return monitor, nil
				}

				vision := &mockVisionPort{}
				generator, _ := hint.NewAlphabetGenerator("asdf", hint.LabelDirectionNormal)
				service := services.NewHintService(
					&mocks.MockAccessibilityPort{},
					&mocks.MockOverlayPort{},
					mockSystem,
					generator,
					config.HintsConfig{},
					logger.Get(),
					vision,
				)

				_, err := service.GenerateHints(
					context.Background(), nil, nil, "com.example.app", strategy, "", "", false,
				)
				if err != nil {
					t.Fatalf("GenerateHints() unexpected error: %v", err)
				}

				if vision.region != test.want {
					t.Errorf("scanned %v, want %v", vision.region, test.want)
				}
			})
		}
	}
}

// Locked callers cancel the activation context on return, and the Linux
// notification path honors its deadline.
func TestHintService_VisionNoticeAfterCancel(t *testing.T) {
	// proceed holds the send until the activation context is canceled, so the
	// test doesn't race.
	proceed := make(chan struct{})
	sent := make(chan error, 1)

	mockSystem := &mocks.MockSystemPort{}
	mockSystem.FocusedWindowBoundsFunc = func(context.Context) (image.Rectangle, bool, error) {
		return image.Rect(0, 0, 200, 200), true, nil
	}
	mockSystem.ShowNotificationFunc = func(ctx context.Context, _, _ string) error {
		<-proceed

		sent <- ctx.Err()

		return nil
	}

	generator, _ := hint.NewAlphabetGenerator("asdf", hint.LabelDirectionNormal)
	service := services.NewHintService(
		&mocks.MockAccessibilityPort{},
		&mocks.MockOverlayPort{},
		mockSystem,
		generator,
		config.HintsConfig{},
		logger.Get(),
		&mockVisionPort{detectErr: derrors.New(derrors.CodeNotSupported, "no language data")},
	)

	ctx, cancel := context.WithCancel(context.Background())

	_, err := service.GenerateHints(
		ctx, nil, nil, "com.example.app", domain.StrategyVision, "", "", false,
	)
	if err != nil {
		t.Fatalf("GenerateHints() unexpected error: %v", err)
	}

	// What every locked caller does on return.
	cancel()
	close(proceed)

	select {
	case ctxErr := <-sent:
		if ctxErr != nil {
			t.Errorf("the notification was sent on a canceled context: %v", ctxErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the notification was never sent")
	}
}

func TestHintService_VisionNoticeRetry(t *testing.T) {
	attempts := make(chan struct{}, 4)

	mockSystem := &mocks.MockSystemPort{}
	mockSystem.FocusedWindowBoundsFunc = func(context.Context) (image.Rectangle, bool, error) {
		return image.Rect(0, 0, 200, 200), true, nil
	}
	mockSystem.ShowNotificationFunc = func(context.Context, string, string) error {
		attempts <- struct{}{}

		return derrors.New(derrors.CodeActionFailed, "no notification daemon on the bus")
	}

	generator, _ := hint.NewAlphabetGenerator("asdf", hint.LabelDirectionNormal)
	service := services.NewHintService(
		&mocks.MockAccessibilityPort{},
		&mocks.MockOverlayPort{},
		mockSystem,
		generator,
		config.HintsConfig{},
		logger.Get(),
		&mockVisionPort{detectErr: derrors.New(derrors.CodeNotSupported, "no language data")},
	)

	// A failed notice is released on the sending goroutine, so which later
	// activation retries depends on scheduling. One of them must.
	seen := 0
	deadline := time.After(5 * time.Second)

	for seen < 2 {
		_, err := service.GenerateHints(
			context.Background(), nil, nil, "com.example.app", domain.StrategyVision, "", "", false,
		)
		if err != nil {
			t.Fatalf("GenerateHints() unexpected error: %v", err)
		}

		select {
		case <-attempts:
			seen++
		case <-deadline:
			t.Fatalf("a failed notice was never retried: %d attempts", seen)
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func TestHintService_VisionOrdinaryFailure(t *testing.T) {
	notified := make(chan string, 2)

	mockSystem := &mocks.MockSystemPort{}
	mockSystem.FocusedWindowBoundsFunc = func(context.Context) (image.Rectangle, bool, error) {
		return image.Rect(0, 0, 200, 200), true, nil
	}
	mockSystem.ShowNotificationFunc = func(_ context.Context, _, message string) error {
		notified <- message

		return nil
	}

	generator, _ := hint.NewAlphabetGenerator("asdf", hint.LabelDirectionNormal)
	service := services.NewHintService(
		&mocks.MockAccessibilityPort{},
		&mocks.MockOverlayPort{},
		mockSystem,
		generator,
		config.HintsConfig{},
		logger.Get(),
		&mockVisionPort{
			detectErr: derrors.New(
				derrors.CodeActionFailed,
				"the compositor did not answer in time",
			),
		},
	)

	_, err := service.GenerateHints(
		context.Background(), nil, nil, "com.example.app", domain.StrategyVision, "", "", false,
	)
	if err != nil {
		t.Fatalf("GenerateHints() unexpected error: %v", err)
	}

	select {
	case message := <-notified:
		t.Errorf("a transient vision failure notified the user: %q", message)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestHintService_UpdateGenerator(t *testing.T) {
	mockAcc := &mocks.MockAccessibilityPort{}
	mockOverlay := &mocks.MockOverlayPort{}
	log := logger.Get()

	initialGen, err := hint.NewAlphabetGenerator("abcd", hint.LabelDirectionReverse)
	if err != nil {
		t.Fatalf("NewAlphabetGenerator() error = %v", err)
	}

	service := services.NewHintService(
		mockAcc,
		mockOverlay,
		&mocks.MockSystemPort{},
		initialGen,
		config.HintsConfig{},
		log,
		nil,
	)

	normal, err := hint.NewAlphabetGenerator("efgh", hint.LabelDirectionNormal)
	if err != nil {
		t.Fatalf("NewAlphabetGenerator() error = %v", err)
	}

	service.UpdateGenerator(context.Background(), normal)

	// The registered generator is found by its direction, as the
	// `hints --label-direction` override reads it.
	got := service.Generator(hint.LabelDirectionNormal.String())
	if got == nil {
		t.Fatal("Generator(normal) = nil after UpdateGenerator")
	}

	if got.LabelDirection() != hint.LabelDirectionNormal {
		t.Errorf(
			"Generator(normal).LabelDirection() = %v, want %v",
			got.LabelDirection(),
			hint.LabelDirectionNormal,
		)
	}

	if got == service.Generator(hint.LabelDirectionReverse.String()) {
		t.Error("reverse and normal resolved to the same generator instance")
	}

	// An empty or unknown direction falls back to the default generator.
	for _, direction := range []string{"", "made-up"} {
		fallback := service.Generator(direction)
		if fallback == nil || fallback.LabelDirection() != hint.LabelDirectionReverse {
			t.Errorf("Generator(%q) did not fall back to the reverse default", direction)
		}
	}

	// A nil generator is ignored and doesn't wipe the live one.
	service.UpdateGenerator(context.Background(), nil)

	if service.Generator(hint.LabelDirectionNormal.String()) == nil {
		t.Error("UpdateGenerator(nil) cleared the previously registered generator")
	}
}

func TestHintService_Health(t *testing.T) {
	mockAcc := &mocks.MockAccessibilityPort{}
	mockOverlay := &mocks.MockOverlayPort{}
	generator, _ := hint.NewAlphabetGenerator("abcd", hint.LabelDirectionReverse)
	logger := logger.Get()

	service := services.NewHintService(
		mockAcc,
		mockOverlay,
		&mocks.MockSystemPort{},
		generator,
		config.HintsConfig{},
		logger,
		nil,
	)

	mockAcc.HealthFunc = func(_ context.Context) error {
		return nil
	}
	mockOverlay.HealthFunc = func(_ context.Context) error {
		return derrors.New(derrors.CodeOverlayFailed, "overlay unhealthy")
	}

	ctx := context.Background()
	health := service.Health(ctx)

	if len(health) != 2 {
		t.Errorf("Health() returned %d entries, want 2", len(health))
	}

	if _, ok := health["accessibility"]; !ok {
		t.Error("Health() missing 'accessibility' key")
	}

	if _, ok := health["overlay"]; !ok {
		t.Error("Health() missing 'overlay' key")
	}

	if health["overlay"] == nil {
		t.Error("Health() overlay should have error")
	}

	if health["accessibility"] != nil {
		t.Error("Health() accessibility should not have error")
	}
}

// nativeButtonRole is the button role on the platform running the tests.
// Configured roles resolve to native names, so another platform's role
// wouldn't match "button".
var nativeButtonRole = func() element.Role {
	native := element.ResolveRolesForCurrentPlatform(
		[]string{string(element.SemanticButton)},
	).Native
	if len(native) == 0 {
		return element.RoleButton
	}

	return element.Role(native[0])
}()

func mustNewElement(id string, bounds image.Rectangle) *element.Element {
	element, elementErr := element.NewElement(element.ID(id), bounds, nativeButtonRole)
	if elementErr != nil {
		panic(elementErr)
	}

	return element
}

type mockVisionPort struct {
	detectedElements []*element.Element
	detectErr        error
	// region is the last region a detector was asked to scan.
	region image.Rectangle
}

func (m *mockVisionPort) DetectElements(
	_ context.Context,
	region image.Rectangle,
	_ config.HintsVisionConfig,
	_ bool,
) ([]*element.Element, error) {
	m.region = region

	if m.detectErr != nil {
		return nil, m.detectErr
	}

	return m.detectedElements, nil
}

func (m *mockVisionPort) DetectContours(
	_ context.Context,
	region image.Rectangle,
	_ config.HintsContourConfig,
) ([]*element.Element, error) {
	m.region = region

	if m.detectErr != nil {
		return nil, m.detectErr
	}

	return m.detectedElements, nil
}

func (m *mockVisionPort) DetectSegments(
	_ context.Context,
	region image.Rectangle,
	_ config.HintsSegmentConfig,
) ([]*element.Element, error) {
	m.region = region

	if m.detectErr != nil {
		return nil, m.detectErr
	}

	return m.detectedElements, nil
}

func (m *mockVisionPort) DetectSegmentsAsRead(
	ctx context.Context,
	region image.Rectangle,
	cfg config.HintsSegmentConfig,
) ([]*element.Element, error) {
	return m.DetectSegments(ctx, region, cfg)
}

func (m *mockVisionPort) CaptureScreen(context.Context) (*image.RGBA, error) {
	return nil, derrors.New(derrors.CodeBridgeFailed, "capture screen not implemented")
}

func (m *mockVisionPort) CaptureExcludesOwnWindows() bool { return false }

func (m *mockVisionPort) AccurateReadDiffers() bool { return true }

func (m *mockVisionPort) ForgetLastRead() {}

func (m *mockVisionPort) PrepareAccurateRead() <-chan struct{} {
	prepared := make(chan struct{})
	close(prepared)

	return prepared
}

func (m *mockVisionPort) ReadLinesOnceChanged(
	ctx context.Context, region image.Rectangle,
) ([][]ports.TextPiece, error) {
	return m.ReadLines(ctx, region, ports.TextFast)
}

func (m *mockVisionPort) ReadLines(
	context.Context, image.Rectangle, ports.TextLevel,
) ([][]ports.TextPiece, error) {
	return nil, derrors.New(derrors.CodeNotSupported, "not used by hints")
}

func (m *mockVisionPort) ReadText(context.Context, image.Rectangle) (string, error) {
	return "", derrors.New(derrors.CodeNotSupported, "not supported")
}

func (m *mockVisionPort) Health(context.Context) error {
	return nil
}

func TestHintService_ContourScreenScope(t *testing.T) {
	t.Parallel()

	var capturedRegion image.Rectangle

	mockVision := &mocks.MockVisionPort{
		DetectContoursFunc: func(_ context.Context, region image.Rectangle, _ config.HintsContourConfig) ([]*element.Element, error) {
			capturedRegion = region

			return nil, nil
		},
	}

	cfg := config.DefaultConfig().Hints
	cfg.CaptureScope = domain.CaptureScopeScreen

	generator, _ := hint.NewAlphabetGenerator("asdf", hint.LabelDirectionNormal)
	service := services.NewHintService(
		&mocks.MockAccessibilityPort{},
		&mocks.MockOverlayPort{},
		&mocks.MockSystemPort{
			ScreenBoundsFunc: func(context.Context) (image.Rectangle, error) {
				return image.Rect(0, 0, 1920, 1080), nil
			},
			FocusedWindowBoundsFunc: func(context.Context) (image.Rectangle, bool, error) {
				t.Error("screen scope must not ask for the focused window")

				return image.Rect(100, 100, 800, 600), true, nil
			},
		},
		generator,
		cfg,
		zap.NewNop(),
		mockVision,
	)

	_, err := service.GenerateHints(
		context.Background(),
		nil,
		nil,
		"com.example.app",
		domain.StrategyContour, "",
		"",
		false,
	)
	if err != nil {
		t.Fatalf("GenerateHints() failed: %v", err)
	}

	wantScreen := image.Rect(0, 0, 1920, 1080)
	if capturedRegion != wantScreen {
		t.Errorf("DetectContours captured region = %v, want screen %v", capturedRegion, wantScreen)
	}
}

func TestHintService_ContourAppScope(t *testing.T) {
	t.Parallel()

	var capturedRegion image.Rectangle

	cfg := config.DefaultConfig().Hints
	cfg.AppConfigs = []config.AppConfig{{
		BundleID:     "com.example.tiled",
		CaptureScope: domain.CaptureScopeScreen,
	}}

	generator, _ := hint.NewAlphabetGenerator("asdf", hint.LabelDirectionNormal)
	service := services.NewHintService(
		&mocks.MockAccessibilityPort{},
		&mocks.MockOverlayPort{},
		&mocks.MockSystemPort{
			ScreenBoundsFunc: func(context.Context) (image.Rectangle, error) {
				return image.Rect(0, 0, 1920, 1080), nil
			},
			FocusedWindowBoundsFunc: func(context.Context) (image.Rectangle, bool, error) {
				return image.Rect(100, 100, 800, 600), true, nil
			},
		},
		generator,
		cfg,
		zap.NewNop(),
		&mocks.MockVisionPort{
			DetectContoursFunc: func(_ context.Context, region image.Rectangle, _ config.HintsContourConfig) ([]*element.Element, error) {
				capturedRegion = region

				return nil, nil
			},
		},
	)

	_, err := service.GenerateHints(
		context.Background(),
		nil,
		nil,
		"com.example.tiled",
		domain.StrategyContour,
		"",
		"",
		false,
	)
	if err != nil {
		t.Fatalf("GenerateHints() failed: %v", err)
	}

	wantScreen := image.Rect(0, 0, 1920, 1080)
	if capturedRegion != wantScreen {
		t.Errorf("captured region = %v, want the app's screen scope %v", capturedRegion, wantScreen)
	}
}

func TestHintService_SplitWordNonVision(t *testing.T) {
	generator, _ := hint.NewAlphabetGenerator("asdf", hint.LabelDirectionNormal)
	service := services.NewHintService(
		&mocks.MockAccessibilityPort{},
		&mocks.MockOverlayPort{},
		&mocks.MockSystemPort{},
		generator,
		config.HintsConfig{
			Strategy: domain.StrategyAXTree,
		},
		logger.Get(),
		nil,
	)

	ctx := context.Background()

	_, err := service.GenerateHints(
		ctx,
		nil,
		nil,
		"",
		domain.StrategyAXTree, "",
		"",
		true, // splitWord
	)
	if err == nil {
		t.Fatal("expected error, got nil")
	}

	if !derrors.IsCode(err, derrors.CodeInvalidInput) {
		t.Errorf("expected invalid input error, got: %v", err)
	}
}

// An empty ports.ElementFilter.Roles matches every role.
func TestHintService_EmptyRoleFilter(t *testing.T) {
	testElements := []*element.Element{
		mustNewElement("elem1", image.Rect(10, 10, 50, 50)),
		mustNewElement("elem2", image.Rect(60, 10, 100, 50)),
	}

	tests := []struct {
		name        string
		roles       []string
		filterRoles []string
	}{
		{
			name:  "configured roles all belong to another platform",
			roles: foreignRolesForCurrentPlatform(),
		},
		{
			name:        "role flag entries are unresolvable",
			roles:       []string{string(element.SemanticButton)},
			filterRoles: []string{"AXButton"},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if len(testCase.roles) == 0 {
				t.Skipf("no foreign role set defined for %s", runtime.GOOS)
			}

			mockAcc := &mocks.MockAccessibilityPort{}
			mockAcc.ClickableElementsFunc = func(
				_ context.Context,
				_ ports.ElementFilter,
			) ([]*element.Element, error) {
				return testElements, nil
			}

			generator, _ := hint.NewAlphabetGenerator("asdf", hint.LabelDirectionReverse)
			service := services.NewHintService(
				mockAcc,
				&mocks.MockOverlayPort{},
				&mocks.MockSystemPort{},
				generator,
				config.HintsConfig{ClickableRoles: testCase.roles},
				logger.Get(),
				nil,
			)

			hints, err := service.GenerateHints(
				context.Background(),
				testCase.filterRoles,
				nil,
				"com.example.app",
				"", "",
				"",
				false,
			)
			if err != nil {
				t.Fatalf("GenerateHints() unexpected error: %v", err)
			}

			if len(hints) != 0 {
				t.Errorf(
					"GenerateHints() returned %d hints for an unusable role filter, want 0",
					len(hints),
				)
			}
		})
	}
}

func TestHintService_RoleFlagOverride(t *testing.T) {
	testElements := []*element.Element{
		mustNewElement("elem1", image.Rect(10, 10, 50, 50)),
	}

	var captured []element.Role

	mockAcc := &mocks.MockAccessibilityPort{}
	mockAcc.ClickableElementsFunc = func(
		_ context.Context,
		filter ports.ElementFilter,
	) ([]*element.Element, error) {
		captured = filter.Roles

		return testElements, nil
	}

	generator, _ := hint.NewAlphabetGenerator("asdf", hint.LabelDirectionReverse)
	service := services.NewHintService(
		mockAcc,
		&mocks.MockOverlayPort{},
		&mocks.MockSystemPort{},
		generator,
		config.HintsConfig{
			ClickableRoles: []string{string(element.SemanticButton)},
		},
		logger.Get(),
		nil,
	)

	_, err := service.GenerateHints(
		context.Background(),
		[]string{string(element.SemanticLink)},
		nil,
		"com.example.app",
		"", "",
		"",
		false,
	)
	if err != nil {
		t.Fatalf("GenerateHints() unexpected error: %v", err)
	}

	want := element.ResolveRolesForCurrentPlatform(
		[]string{string(element.SemanticLink)},
	).Native
	if len(want) == 0 {
		t.Skip("link has no native role on this platform")
	}

	for _, role := range want {
		if !slices.Contains(captured, element.Role(role)) {
			t.Errorf("filter.Roles = %v, missing overridden role %q", captured, role)
		}
	}

	// The configured role must not survive the override.
	for _, role := range element.ResolveRolesForCurrentPlatform(
		[]string{string(element.SemanticButton)},
	).Native {
		if slices.Contains(captured, element.Role(role)) {
			t.Errorf("filter.Roles = %v, configured role %q leaked past the override",
				captured, role)
		}
	}
}

// newVisionHintService builds a vision strategy service with the caller's
// focused window answer.
func newVisionHintService(
	log *zap.Logger,
	bounds func(context.Context) (image.Rectangle, bool, error),
) *services.HintService {
	mockSystem := &mocks.MockSystemPort{}
	mockSystem.FocusedWindowBoundsFunc = bounds
	mockSystem.ScreenBoundsFunc = func(context.Context) (image.Rectangle, error) {
		return image.Rect(0, 0, 1920, 1080), nil
	}

	generator, _ := hint.NewAlphabetGenerator("asdf", hint.LabelDirectionNormal)

	return services.NewHintService(
		&mocks.MockAccessibilityPort{},
		&mocks.MockOverlayPort{},
		mockSystem,
		generator,
		config.HintsConfig{},
		log,
		&mockVisionPort{},
	)
}

func TestHintService_VisionFallbackReason(t *testing.T) {
	tests := []struct {
		name      string
		bounds    func(context.Context) (image.Rectangle, bool, error)
		wantLevel zapcore.Level
		wantText  string
	}{
		{
			name: "a platform that cannot answer is a warning",
			bounds: func(context.Context) (image.Rectangle, bool, error) {
				return image.Rectangle{}, false, derrors.New(
					derrors.CodeNotSupported,
					"no focused-window geometry source on linux backend wayland-wlroots",
				)
			},
			wantLevel: zapcore.WarnLevel,
			wantText:  "wayland-wlroots",
		},
		{
			name: "nothing focused is routine",
			bounds: func(context.Context) (image.Rectangle, bool, error) {
				return image.Rectangle{}, false, nil
			},
			wantLevel: zapcore.DebugLevel,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			core, logs := observer.New(zap.DebugLevel)

			service := newVisionHintService(zap.New(core), testCase.bounds)

			_, err := service.GenerateHints(
				context.Background(),
				nil,
				nil,
				"com.example.app",
				domain.StrategyVision,
				"",
				"",
				false,
			)
			if err != nil {
				t.Fatalf("GenerateHints() unexpected error: %v", err)
			}

			entries := logs.FilterLevelExact(testCase.wantLevel).
				FilterMessageSnippet("focused window").
				All()
			if len(entries) == 0 {
				t.Fatalf("no %s entry about the focused window; logged %v",
					testCase.wantLevel, logs.All())
			}

			if testCase.wantText == "" {
				return
			}

			logged := fmt.Sprint(entries[0].Message, entries[0].ContextMap())
			if !strings.Contains(logged, testCase.wantText) {
				t.Errorf("entry %q does not carry %q, so the reason is unreadable",
					logged, testCase.wantText)
			}
		})
	}
}

// Fails only under -race.
func TestHintService_VisionReloadRace(t *testing.T) {
	t.Parallel()

	service := newVisionHintService(zap.NewNop(),
		func(context.Context) (image.Rectangle, bool, error) {
			return image.Rect(0, 0, 200, 200), true, nil
		})

	const iterations = 200

	var racing sync.WaitGroup

	racing.Go(func() {
		for range iterations {
			_, err := service.GenerateHints(
				context.Background(), nil, nil, "com.example.app",
				domain.StrategyVision, "", "", false,
			)
			if err != nil {
				t.Errorf("GenerateHints() unexpected error: %v", err)

				return
			}
		}
	})

	racing.Go(func() {
		for i := range iterations {
			service.UpdateConfig(config.HintsConfig{
				Vision: config.HintsVisionConfig{RequestTimeoutMS: i},
			})
		}
	})

	racing.Wait()
}

// The reload runs in the focused window lookup, between the snapshot and
// detection.
func TestHintService_VisionStartSettings(t *testing.T) {
	t.Parallel()

	starting := config.HintsVisionConfig{RequestTimeoutMS: 100}
	reloaded := config.HintsVisionConfig{RequestTimeoutMS: 999}

	var (
		service *services.HintService
		got     config.HintsVisionConfig
	)

	mockSystem := &mocks.MockSystemPort{}
	mockSystem.FocusedWindowBoundsFunc = func(context.Context) (image.Rectangle, bool, error) {
		service.UpdateConfig(config.HintsConfig{Vision: reloaded})

		return image.Rect(0, 0, 200, 200), true, nil
	}

	mockVision := &mocks.MockVisionPort{
		DetectElementsFunc: func(
			_ context.Context,
			_ image.Rectangle,
			visionConfig config.HintsVisionConfig,
			_ bool,
		) ([]*element.Element, error) {
			got = visionConfig

			return nil, nil
		},
	}

	generator, _ := hint.NewAlphabetGenerator("asdf", hint.LabelDirectionNormal)
	service = services.NewHintService(
		&mocks.MockAccessibilityPort{},
		&mocks.MockOverlayPort{},
		mockSystem,
		generator,
		config.HintsConfig{Vision: starting},
		zap.NewNop(),
		mockVision,
	)

	_, err := service.GenerateHints(
		context.Background(), nil, nil, "com.example.app",
		domain.StrategyVision, "", "", false,
	)
	if err != nil {
		t.Fatalf("GenerateHints() unexpected error: %v", err)
	}

	if got != starting {
		t.Errorf("DetectElements() got request_timeout_ms %d, want the starting %d",
			got.RequestTimeoutMS, starting.RequestTimeoutMS)
	}
}

// foreignRolesForCurrentPlatform returns native roles from other platforms,
// which resolve to nothing here. Nil on a platform with no accessibility
// backend.
func foreignRolesForCurrentPlatform() []string {
	return map[string][]string{
		"darwin":  {"atspi:push button", "uia:Button"},
		"linux":   {"ax:AXButton", "uia:Button"},
		"windows": {"ax:AXButton", "atspi:push button"},
	}[runtime.GOOS]
}

func TestHintService_ProbeElementState(t *testing.T) {
	t.Parallel()

	var asked []bool

	mockAcc := &mocks.MockAccessibilityPort{}
	mockAcc.ClickableElementsFunc = func(
		_ context.Context,
		filter ports.ElementFilter,
	) ([]*element.Element, error) {
		asked = append(asked, filter.ReadElementState)

		return []*element.Element{mustNewElement("e1", image.Rect(0, 0, 10, 10))}, nil
	}

	generator, _ := hint.NewAlphabetGenerator("asdf", hint.LabelDirectionNormal)
	service := services.NewHintService(
		mockAcc,
		&mocks.MockOverlayPort{},
		&mocks.MockSystemPort{},
		generator,
		config.HintsConfig{},
		logger.Get(),
		nil,
	)

	ctx := context.Background()

	_, err := service.GenerateHints(ctx, nil, nil, "com.example.app", "", "", "", false)
	if err != nil {
		t.Fatalf("GenerateHints() unexpected error: %v", err)
	}

	_, err = service.ProbeHints(ctx, nil, nil, "com.example.app", "", "", "", false)
	if err != nil {
		t.Fatalf("ProbeHints() unexpected error: %v", err)
	}

	if !slices.Equal(asked, []bool{false, true}) {
		t.Errorf("read element state asked %v for hints mode then the query, want [false true]",
			asked)
	}
}

func TestHintService_SegmentFocusedWindow(t *testing.T) {
	t.Parallel()

	supplementElement := mustNewElement("menubar", image.Rect(10, 0, 60, 20))

	windowElement, err := element.NewElement(
		element.ID("window-label"),
		image.Rect(200, 150, 300, 170),
		element.RoleButton,
		element.WithClickable(true),
		element.WithSource(element.SourceSegment),
	)
	if err != nil {
		t.Fatalf("NewElement failed: %v", err)
	}

	var capturedRegion image.Rectangle

	mockAcc := &mocks.MockAccessibilityPort{}
	mockAcc.ClickableElementsFunc = func(
		_ context.Context,
		filter ports.ElementFilter,
	) ([]*element.Element, error) {
		if !filter.SkipWindowElements {
			t.Error("accessibility should not collect window elements when using segment strategy")

			return nil, nil
		}

		return []*element.Element{supplementElement}, nil
	}

	generator, _ := hint.NewAlphabetGenerator("asdf", hint.LabelDirectionNormal)
	service := services.NewHintService(
		mockAcc,
		&mocks.MockOverlayPort{},
		&mocks.MockSystemPort{
			ScreenBoundsFunc: func(context.Context) (image.Rectangle, error) {
				return image.Rect(0, 0, 1920, 1080), nil
			},
			FocusedWindowBoundsFunc: func(context.Context) (image.Rectangle, bool, error) {
				return image.Rect(100, 100, 800, 600), true, nil
			},
		},
		generator,
		config.HintsConfig{
			ClickableRoles:      []string{string(element.SemanticButton)},
			IncludeMenubarHints: true,
		},
		zap.NewNop(),
		&mocks.MockVisionPort{
			DetectSegmentsFunc: func(_ context.Context, region image.Rectangle, _ config.HintsSegmentConfig) ([]*element.Element, error) {
				capturedRegion = region

				return []*element.Element{windowElement}, nil
			},
		},
	)

	hints, err := service.GenerateHints(
		context.Background(),
		nil,
		nil,
		"com.example.app",
		domain.StrategySegment, "",
		"",
		false,
	)
	if err != nil {
		t.Fatalf("GenerateHints() failed: %v", err)
	}

	seen := map[element.ID]int{}
	for _, generatedHint := range hints {
		seen[generatedHint.Element().ID()]++
	}

	if seen[supplementElement.ID()] != 1 || seen[windowElement.ID()] != 1 {
		t.Errorf("hint ids = %v, want one supplementary and one window element", seen)
	}

	if want := image.Rect(100, 100, 800, 600); capturedRegion != want {
		t.Errorf(
			"DetectSegments captured region = %v, want focused window %v",
			capturedRegion,
			want,
		)
	}
}

func TestHintService_SegmentTargets(t *testing.T) {
	t.Parallel()

	var got string

	cfg := config.DefaultConfig().Hints
	cfg.Segment.Targets = domain.SegmentTargetsControls

	generator, _ := hint.NewAlphabetGenerator("asdf", hint.LabelDirectionNormal)
	service := services.NewHintService(
		&mocks.MockAccessibilityPort{},
		&mocks.MockOverlayPort{},
		&mocks.MockSystemPort{
			FocusedWindowBoundsFunc: func(context.Context) (image.Rectangle, bool, error) {
				return image.Rect(0, 0, 800, 600), true, nil
			},
		},
		generator,
		cfg,
		zap.NewNop(),
		&mocks.MockVisionPort{
			DetectSegmentsFunc: func(_ context.Context, _ image.Rectangle, segmentCfg config.HintsSegmentConfig) ([]*element.Element, error) {
				got = segmentCfg.Targets

				return nil, nil
			},
		},
	)

	_, err := service.GenerateHints(
		context.Background(),
		nil,
		nil,
		"com.example.app",
		domain.StrategySegment,
		"",
		"",
		false,
	)
	if err != nil {
		t.Fatalf("GenerateHints() failed: %v", err)
	}

	if got != domain.SegmentTargetsControls {
		t.Errorf("detector got targets %q, want %q", got, domain.SegmentTargetsControls)
	}
}
