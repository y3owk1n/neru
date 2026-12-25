// Health and capability reporting for neru doctor.

package ipcctrl

import (
	"context"
	"fmt"
	"runtime"
	"strings"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

func (c *Controller) handleHealth(ctx context.Context, _ ipc.Command) ipc.Response {
	hasErrors := false
	// Components.
	components := make(map[string]string)
	capabilities := capabilitiesMap(c.systemCapabilities())
	// The tap is only on during a mode, so off while idle is healthy.
	if c.EventTap != nil {
		status, ok := eventTapStatus(c.EventTap)
		components["event_tap"] = status
		hasErrors = hasErrors || !ok
	} else {
		components["event_tap"] = healthNotInitialized
		hasErrors = true
	}
	// The IPC server is answering, but check anyway.
	if c.IPCServer != nil {
		if c.IPCServer.IsRunning() {
			components["ipc_server"] = "ok"
		} else {
			components["ipc_server"] = "not running"
			hasErrors = true
		}
	} else {
		components["ipc_server"] = healthNotInitialized
		hasErrors = true
	}

	if c.AppState != nil {
		status, ok := hotkeysStatus(c.AppState, c.Hotkeys)
		components["hotkeys"] = status
		hasErrors = hasErrors || !ok
	}

	cfg := c.configSnapshot()
	if cfg != nil {
		validateErr := cfg.Validate()
		if validateErr != nil {
			components["config"] = validateErr.Error()
			hasErrors = true
		} else {
			components["config"] = "ok"
		}
	} else {
		components["config"] = "not loaded"
		hasErrors = true
	}

	if reporter, ok := c.EventTap.(ports.KeyboardLayoutReporter); ok {
		var requested string
		if cfg != nil {
			requested = strings.TrimSpace(cfg.General.KBLayoutToUse.ForOS(runtime.GOOS))
		}

		status, found := keyboardLayoutsStatus(reporter.KeyboardLayouts(), requested)
		components["keyboard_layouts"] = status
		hasErrors = hasErrors || !found
	}

	// Vim mode and the screen-capture hint strategies need Screen Recording.
	// A missing grant warns but does not fail the doctor.
	if runtime.GOOS == "darwin" && c.System != nil {
		components["screen_recording"] = "ok"
		if !c.System.CheckScreenCapturePermission(ctx) {
			components["screen_recording"] = "not granted (needed for vim mode and screen-capture hints, restart Neru after granting)"
		}
	}

	for key, value := range capabilities {
		// Skip prose fields. See detailSuffix.
		if strings.HasSuffix(key, detailSuffix) {
			continue
		}

		status, _ := value.(string)

		components["capability."+key] = status
		if key != "platform" && !capabilityStatusSupported(status) {
			hasErrors = true
		}
	}
	// Per service accessibility and overlay checks.
	serviceChecks := map[string]map[string]error{}
	if c.HintService != nil {
		serviceChecks["hints"] = c.HintService.Health(ctx)
	} else {
		components["hints"] = healthNotInitialized
		hasErrors = true
	}

	if c.GridService != nil {
		serviceChecks["grid"] = c.GridService.Health(ctx)
	} else {
		components["grid"] = healthNotInitialized
		hasErrors = true
	}

	if c.ActionService != nil {
		serviceChecks["action"] = c.ActionService.Health(ctx)
	} else {
		components["action"] = healthNotInitialized
		hasErrors = true
	}

	if c.ScrollService != nil {
		serviceChecks["scroll"] = c.ScrollService.Health(ctx)
	} else {
		components["scroll"] = healthNotInitialized
		hasErrors = true
	}
	// Flatten service checks into components.
	for service, checks := range serviceChecks {
		for check, err := range checks {
			key := service + "." + check

			if err != nil {
				components[key] = err.Error()
				hasErrors = true

				c.Logger.Debug("Health check failed",
					zap.String("service", service),
					zap.String("check", check),
					zap.Error(err))
			} else {
				components[key] = "ok"
			}
		}
	}

	// Metadata.
	configPath := c.ResolveConfigPath()

	mode := ""
	if c.AppState != nil {
		mode = c.AppState.ModeName()
	}

	data := map[string]any{
		"version":      ipc.BuildVersion(),
		"config":       configPath,
		"mode":         mode,
		"capabilities": capabilities,
		"profile":      profileMap(platform.CurrentProfile()),
		"components":   components,
	}

	response := ipc.Response{
		Success: !hasErrors,
		Data:    data,
		Code:    ipc.CodeOK,
	}

	if hasErrors {
		response.Code = ipc.CodeActionFailed
	}

	return response
}

// systemCapabilities is the platform preset with the overlay row taken from
// the live overlay. On Windows that says Direct2D or the GDI fallback.
func (c *Controller) systemCapabilities() ports.PlatformCapabilities {
	if c.System == nil {
		return ports.PlatformCapabilities{}
	}

	capabilities := c.System.Capabilities()

	if reporter, ok := c.Overlay.(ports.OverlayCapabilityReporter); ok {
		capabilities.Overlay = reporter.OverlayCapabilities()
	}

	return capabilities
}

func capabilitiesMap(capabilities ports.PlatformCapabilities) map[string]any {
	if capabilities.Platform == "" {
		return map[string]any{}
	}

	out := map[string]any{"platform": capabilities.Platform}

	for _, entry := range capabilities.Entries() {
		out[string(entry.Key)] = capabilityString(entry.FeatureCapability)
	}

	// Dark mode detail is a live state only on Linux. Other platforms carry
	// static text, so it's gated on platform.
	if detail := capabilities.DarkModeDetection.Detail; detail != "" &&
		strings.HasPrefix(capabilities.Platform, "linux") {
		out[string(ports.CapabilityDarkModeDetection)+detailSuffix] = detail
	}

	// The overlay detail is live wherever reported (systemCapabilities).
	if detail := capabilities.Overlay.Detail; detail != "" {
		out[string(ports.CapabilityOverlay)+detailSuffix] = detail
	}

	// The notifications, scroll, mouse buttons and process details show only
	// when unsupported, since "stub" alone doesn't say what would fix it.
	if detail := capabilities.Notifications.Detail; detail != "" &&
		!capabilities.Notifications.Supported() {
		out[string(ports.CapabilityNotifications)+detailSuffix] = detail
	}

	if detail := capabilities.Scroll.Detail; detail != "" &&
		!capabilities.Scroll.Supported() {
		out[string(ports.CapabilityScroll)+detailSuffix] = detail
	}

	if detail := capabilities.MouseButtons.Detail; detail != "" &&
		!capabilities.MouseButtons.Supported() {
		out[string(ports.CapabilityMouseButtons)+detailSuffix] = detail
	}

	if detail := capabilities.Process.Detail; detail != "" &&
		!capabilities.Process.Supported() {
		out[string(ports.CapabilityProcess)+detailSuffix] = detail
	}

	return out
}

func profileMap(profile platform.Profile) map[string]any {
	return map[string]any{
		"os":                          string(profile.OS),
		"primary_modifier":            action.PrimaryModifier().Canonical(),
		"display_server":              string(profile.DisplayServer),
		"accessibility_backend":       profile.Accessibility.Name,
		"accessibility_build_mode":    string(profile.Accessibility.BuildMode),
		"accessibility_notes":         profile.Accessibility.Notes,
		"hotkeys_backend":             profile.Hotkeys.Name,
		"hotkeys_build_mode":          string(profile.Hotkeys.BuildMode),
		"hotkeys_notes":               profile.Hotkeys.Notes,
		"keyboard_capture_backend":    profile.KeyboardCapture.Name,
		"keyboard_capture_build_mode": string(profile.KeyboardCapture.BuildMode),
		"keyboard_capture_notes":      profile.KeyboardCapture.Notes,
		"overlay_backend":             profile.Overlay.Name,
		"overlay_build_mode":          string(profile.Overlay.BuildMode),
		"overlay_notes":               profile.Overlay.Notes,
		"notifications_backend":       profile.Notifications.Name,
		"notifications_build_mode":    string(profile.Notifications.BuildMode),
		"notifications_notes":         profile.Notifications.Notes,
	}
}

func capabilityString(capability ports.FeatureCapability) string {
	if capability.Status == "" {
		return string(ports.FeatureStatusStub)
	}

	return string(capability.Status)
}

func capabilityStatusSupported(status string) bool {
	capability := ports.FeatureCapability{Status: ports.FeatureStatus(status)}

	return capability.Supported()
}

// hotkeysStatus renders the hotkeys row. Off while stopped or for an excluded
// app is healthy. A refused binding is unhealthy, and so is a backend with no
// running listener (how the Wayland backend fails).
func hotkeysStatus(appState *state.AppState, hotkeys ports.HotkeyPort) (string, bool) {
	if !appState.IsEnabled() {
		return "ok (off while neru is stopped)", true
	}

	if !appState.HotkeysRegistered() {
		return "ok (off for the focused app)", true
	}

	taken, requested := appState.HotkeyCounts()

	if reporter, ok := hotkeys.(ports.HotkeyHealthReporter); ok && taken > 0 &&
		!reporter.HealthCheck() {
		return fmt.Sprintf("%d registered, but the hotkey listener is not running", taken), false
	}

	if taken == requested {
		return fmt.Sprintf("ok (%d registered)", taken), true
	}

	return fmt.Sprintf(
		"%d of %d registered. The log names the refused ones",
		taken,
		requested,
	), false
}

// eventTapStatus renders the event_tap row. A tap macOS turned off and Neru
// turned back on is healthy. One that stayed off isn't.
func eventTapStatus(eventTap ports.EventTapPort) (string, bool) {
	activity := "idle"
	if eventTap.IsEnabled() {
		activity = "active"
	}

	if checker, ok := eventTap.(ports.EventTapLivenessChecker); ok {
		live := checker.CheckLiveness()
		if live.Stuck {
			return "off: macOS turned a tap off and it stayed off", false
		}

		if live.Reenabled > 0 {
			return fmt.Sprintf(
				"ok (%s, turned back on %d times after macOS turned it off)",
				activity,
				live.Reenabled,
			), true
		}
	}

	return "ok (" + activity + ")", true
}

// keyboardLayoutsStatus renders the keyboard_layouts row, spelled as
// general.kb_layout_to_use takes them. False when the layout that option names
// wasn't found.
func keyboardLayoutsStatus(layouts ports.KeyboardLayouts, requested string) (string, bool) {
	if len(layouts.Names) == 0 {
		// macOS can report a missing layout without listing any when its main
		// thread is busy.
		if requested != "" && layouts.Unmatched {
			return "not found: " + requested + " (layouts not read)", false
		}

		// Report unverified and pass, since the keymap may still arrive.
		if requested != "" {
			return "unverified: " + requested + " (no keyboard layouts read yet)", true
		}

		return "ok (no keyboard layouts read yet)", true
	}

	list := strings.Join(layouts.Names, ", ")

	if requested != "" && layouts.Unmatched {
		return "not found: " + requested + " (layouts: " + list + ")", false
	}

	reference := layouts.Reference
	if reference == "" {
		reference = "the active layout"
	}

	return "ok (" + list + "; keys use " + reference + ")", true
}
